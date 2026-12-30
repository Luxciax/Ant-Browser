package backend

import (
	"ant-chrome/backend/internal/logger"
	"bufio"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	browserStderrQueueSize       = 512
	browserStderrCriticalReserve = 32
	browserStderrTailMaxLines    = 200
	browserStderrTailMaxBytes    = 64 * 1024
)

type browserProcessExitResult struct {
	Err        error
	StderrTail string
	ExitCode   *int
	exitedAt   time.Time
}

type browserProcessMonitor struct {
	cmd          *exec.Cmd
	stderr       io.ReadCloser
	stderrWriter *os.File
	stderrTail   *tailTextBuffer
	stderrInit   chan struct{}
	stderrDone   chan struct{}
	stderrGrace  sync.Once
	waitDone     chan struct{}

	mu              sync.Mutex
	result          browserProcessExitResult
	debugPort       int
	profileID       string
	runID           string
	stopIntent      string
	stopMethod      string
	stopRequestedAt time.Time
	kernelBinary    string
	ownedDebugPort  int
}

func newBrowserProcessMonitor(cmd *exec.Cmd) (*browserProcessMonitor, error) {
	if cmd == nil {
		return nil, fmt.Errorf("browser command is nil")
	}

	stderr, writer, err := os.Pipe()
	if err != nil {
		return nil, err
	}

	cmd.Stderr = writer
	return &browserProcessMonitor{
		cmd:          cmd,
		stderr:       stderr,
		stderrWriter: writer,
		stderrTail:   newTailTextBuffer(browserStderrTailMaxLines, browserStderrTailMaxBytes),
		stderrInit:   make(chan struct{}),
		stderrDone:   make(chan struct{}),
		waitDone:     make(chan struct{}),
	}, nil
}

func newDetachedBrowserProcessMonitor() *browserProcessMonitor {
	waitDone := make(chan struct{})
	close(waitDone)
	return &browserProcessMonitor{waitDone: waitDone}
}

func (m *browserProcessMonitor) Start() {
	if m.stderrWriter != nil {
		_ = m.stderrWriter.Close()
	}
	go m.captureStderr()
	<-m.stderrInit
	go m.waitForExit()
}

func (m *browserProcessMonitor) Done() <-chan struct{} {
	return m.waitDone
}

func (m *browserProcessMonitor) HasExited() bool {
	select {
	case <-m.waitDone:
		return true
	default:
		return false
	}
}

func (m *browserProcessMonitor) Result() browserProcessExitResult {
	<-m.waitDone
	// A detached browser can inherit the pipe. Its EOF must never gate launcher exit.
	m.stderrGrace.Do(func() {
		if m.stderrDone != nil {
			select {
			case <-m.stderrDone:
			case <-time.After(100 * time.Millisecond):
			}
		}
	})
	m.mu.Lock()
	defer m.mu.Unlock()
	result := m.result
	if m.stderrTail != nil {
		result.StderrTail = m.stderrTail.String()
	}
	return result
}

func (m *browserProcessMonitor) Wait() error {
	return m.Result().Err
}

func (m *browserProcessMonitor) DebugPort() (int, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.debugPort <= 0 {
		return 0, false
	}
	return m.debugPort, true
}

func (m *browserProcessMonitor) SetDebugPort(port int) {
	if port <= 0 {
		return
	}

	m.mu.Lock()
	if m.debugPort <= 0 {
		m.debugPort = port
	}
	m.mu.Unlock()
}

func (m *browserProcessMonitor) captureStderr() {
	defer close(m.stderrDone)

	if m.stderr == nil {
		close(m.stderrInit)
		return
	}
	defer m.stderr.Close()

	lines := make(chan string, browserStderrQueueSize)
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		for line := range lines {
			m.recordStderr(line)
		}
	}()

	reader := bufio.NewReaderSize(m.stderr, 64*1024)
	close(m.stderrInit)
	dropped := 0
	var readErr error
	for {
		line, err := readBrowserStderrLine(reader)
		if err == bufio.ErrTooLong {
			dropped++
			continue
		}
		if err != nil {
			readErr = err
			break
		}
		if port, ok := parseBrowserDebugPortFromStderrLine(line); ok {
			m.SetDebugPort(port)
		}
		// Reserve space for crash evidence. Even a flood of critical lines must
		// not block the pipe, so retain the newest evidence on total saturation.
		if len(lines) >= cap(lines)-browserStderrCriticalReserve && !criticalBrowserStderr(line) {
			dropped++
			continue
		}
		select {
		case lines <- line:
		default:
			select {
			case <-lines:
				dropped++
			default:
			}
			// This goroutine is the sole producer and has just freed a slot.
			lines <- line
		}
	}
	close(lines)
	<-drained
	if dropped > 0 {
		m.stderrTail.Append(fmt.Sprintf("[stderr dropped %d lines]", dropped))
		logger.New("Chromium").Warn("内核 stderr 丢弃行汇总", logger.F("event", "kernel.stderr_dropped"), logger.F("pid", m.initialPID()), logger.F("dropped", dropped))
	}
	if readErr != nil && !shouldIgnoreBrowserStderrReadError(readErr) {
		m.stderrTail.Append(logger.RedactDiagnosticText(fmt.Sprintf("[stderr read error] %v", readErr)))
	}
}

// Discard an oversized line as a unit. Scanner would stop draining the pipe,
// and redacting fragments separately could expose split credentials.
func readBrowserStderrLine(reader *bufio.Reader) (string, error) {
	const maxLine = 1024 * 1024
	line, more, err := reader.ReadLine()
	if !more {
		return string(line), err
	}
	buf := append([]byte(nil), line...)
	for more {
		line, more, err = reader.ReadLine()
		if err != nil && err != io.EOF {
			return "", err
		}
		if len(buf) <= maxLine {
			buf = append(buf, line...)
		}
	}
	if len(buf) > maxLine {
		return "", bufio.ErrTooLong
	}
	return string(buf), nil
}

func criticalBrowserStderr(line string) bool {
	return strings.Contains(line, "FATAL") || strings.Contains(line, "crash") || strings.Contains(line, "Crash") || strings.Contains(line, "CRASH")
}

func (m *browserProcessMonitor) recordStderr(line string) {
	redacted := logger.RedactDiagnosticText(line)
	m.stderrTail.Append(redacted)
	if strings.Contains(line, "ERROR:") || criticalBrowserStderr(line) {
		m.mu.Lock()
		id, run := m.profileID, m.runID
		m.mu.Unlock()
		logger.New("Chromium").Warn("内核 stderr 异常", logger.F("profile_id", id), logger.F("run_id", run), logger.F("pid", m.initialPID()), logger.F("event", "kernel.stderr"), logger.F("stderr", redacted))
	}
}

func (m *browserProcessMonitor) closeCapture() {
	if m.stderrWriter != nil {
		m.stderrWriter.Close()
	}
	if m.stderr != nil {
		m.stderr.Close()
	}
}

func shouldIgnoreBrowserStderrReadError(err error) bool {
	if err == nil {
		return false
	}
	if err == io.EOF || err == os.ErrClosed {
		return true
	}

	message := strings.ToLower(strings.TrimSpace(err.Error()))
	return strings.Contains(message, "file already closed") ||
		strings.Contains(message, "handle is invalid")
}

func (m *browserProcessMonitor) waitForExit() {
	err := m.cmd.Wait()

	m.mu.Lock()
	m.result = browserProcessExitResult{Err: err, exitedAt: time.Now()}
	if m.cmd.ProcessState != nil {
		code := m.cmd.ProcessState.ExitCode()
		m.result.ExitCode = &code
	}
	m.mu.Unlock()
	close(m.waitDone)
}

type tailTextBuffer struct {
	maxLines int
	maxBytes int

	mu         sync.Mutex
	lines      []string
	totalBytes int
}

func newTailTextBuffer(maxLines int, maxBytes int) *tailTextBuffer {
	if maxLines <= 0 {
		maxLines = 1
	}
	if maxBytes <= 0 {
		maxBytes = 1024
	}

	return &tailTextBuffer{
		maxLines: maxLines,
		maxBytes: maxBytes,
	}
}

func (b *tailTextBuffer) Append(line string) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return
	}
	if len(trimmed) > b.maxBytes {
		trimmed = trimmed[len(trimmed)-b.maxBytes:]
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	b.lines = append(b.lines, trimmed)
	b.totalBytes += len(trimmed) + 1
	for len(b.lines) > b.maxLines || b.totalBytes > b.maxBytes {
		if len(b.lines) == 0 {
			b.totalBytes = 0
			break
		}
		b.totalBytes -= len(b.lines[0]) + 1
		b.lines = b.lines[1:]
	}
}

func (b *tailTextBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return strings.Join(b.lines, "\n")
}

func parseBrowserDebugPortFromStderrLine(line string) (int, bool) {
	const marker = "DevTools listening on "

	idx := strings.Index(line, marker)
	if idx < 0 {
		return 0, false
	}

	rawURL := strings.TrimSpace(line[idx+len(marker):])
	if rawURL == "" {
		return 0, false
	}

	parsed, err := url.Parse(rawURL)
	if err != nil {
		return 0, false
	}

	port, err := strconv.Atoi(parsed.Port())
	if err != nil || port <= 0 {
		return 0, false
	}
	return port, true
}

func (m *browserProcessMonitor) initialPID() int {
	if m.cmd != nil && m.cmd.Process != nil {
		return m.cmd.Process.Pid
	}
	return 0
}
