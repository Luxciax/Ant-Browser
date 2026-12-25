package backend

import (
	"io"
	"strings"
	"testing"
	"time"
)

func TestBrowserStderrDrainsWhileTailBlocked(t *testing.T) {
	reader, writer := io.Pipe()
	defer reader.Close()
	defer writer.Close()
	m := &browserProcessMonitor{
		stderr: reader, stderrTail: newTailTextBuffer(browserStderrTailMaxLines, browserStderrTailMaxBytes),
		stderrInit: make(chan struct{}), stderrDone: make(chan struct{}), waitDone: make(chan struct{}),
	}
	// Stop the consumer at its first append. The pipe must still drain.
	m.stderrTail.mu.Lock()
	go m.captureStderr()
	<-m.stderrInit
	written := make(chan error, 1)
	go func() {
		_, err := io.WriteString(writer, strings.Repeat("ordinary\n", browserStderrQueueSize*4)+
			"DevTools listening on ws://127.0.0.1:9229/devtools/browser/test\n"+
			"FATAL: https://example.com/private?token=test-secret\nrenderer crash\n")
		writer.Close()
		written <- err
	}()
	select {
	case err := <-written:
		m.stderrTail.mu.Unlock()
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		m.stderrTail.mu.Unlock()
		t.Fatal("stderr reader blocked behind consumer")
	}
	select {
	case <-m.stderrDone:
	case <-time.After(3 * time.Second):
		t.Fatal("stderr worker did not drain")
	}
	close(m.waitDone)
	if port, ok := m.DebugPort(); !ok || port != 9229 {
		t.Fatalf("lost debug port %d", port)
	}
	tail := m.Result().StderrTail
	for _, want := range []string{"FATAL: https://example.com", "renderer crash", "[stderr dropped "} {
		if !strings.Contains(tail, want) {
			t.Fatalf("missing %q in stderr tail", want)
		}
	}
	if strings.Contains(tail, "private") || strings.Contains(tail, "test-secret") {
		t.Fatal("stderr tail contains unredacted URL")
	}
}

func TestBrowserStderrContinuesAfterOversizedLine(t *testing.T) {
	m := &browserProcessMonitor{
		stderr:     io.NopCloser(strings.NewReader(strings.Repeat("x", 1024*1024+1) + "\nDevTools listening on ws://127.0.0.1:9393/devtools/browser/id\nlast line")),
		stderrTail: newTailTextBuffer(10, 1024), stderrInit: make(chan struct{}), stderrDone: make(chan struct{}),
	}
	m.captureStderr()
	if port, ok := m.DebugPort(); !ok || port != 9393 {
		t.Fatalf("port after oversized line = %d", port)
	}
	if tail := m.stderrTail.String(); !strings.Contains(tail, "last line") || !strings.Contains(tail, "dropped 1 lines") {
		t.Fatalf("unexpected tail %q", tail)
	}
}
