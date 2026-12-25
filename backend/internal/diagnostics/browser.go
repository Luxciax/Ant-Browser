// Package diagnostics observes existing browser traffic; it never submits
// probes, collects payloads, or navigates/reloads user tabs.
package diagnostics

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"time"

	"github.com/gorilla/websocket"
)

type Mode string

const (
	ModeOff   = "off"
	ModeLight = "light"
	ModeFull  = "full"
)

func (mode Mode) observes(kind string) bool {
	return (mode != ModeOff && kind == "page") || (mode == ModeFull && (kind == "worker" || kind == "service_worker"))
}

type Event struct {
	Level  string
	Name   string
	Fields map[string]any
}

type message struct {
	receivedAt time.Time
	ID         int             `json:"id"`
	Method     string          `json:"method"`
	SessionID  string          `json:"sessionId"`
	Params     json.RawMessage `json:"params"`
	Result     json.RawMessage `json:"result"`
	Error      json.RawMessage `json:"error"`
}

type request struct {
	Domain, Kind    string
	Started         time.Time
	CDPStarted      *float64
	Reported        bool
	HeadersReceived bool
}
type session struct {
	TargetID        string
	Requests        map[string]request
	TargetType      string
	MainFrameID     string
	Lifecycle       string
	Crashed         bool
	RequestsOmitted int
}

type pendingCommand struct {
	Method, SessionID, TargetID string
	Sent                        time.Time
}

type targetTracker struct {
	sessions map[string]*session
	attached map[string]bool
	commands map[int]pendingCommand
}

// The attach command has no session yet. A detach may only carry a session ID.
func (t *targetTracker) remove(targetID, sessionID string) {
	if s := t.sessions[sessionID]; s != nil && sessionID != "" {
		targetID = s.TargetID
	}
	delete(t.attached, targetID)
	for id, cmd := range t.commands {
		if (targetID != "" && cmd.TargetID == targetID) || (sessionID != "" && cmd.SessionID == sessionID) {
			delete(t.commands, id)
		} else if s := t.sessions[cmd.SessionID]; s != nil && targetID != "" && s.TargetID == targetID {
			delete(t.commands, id)
		}
	}
	for id, s := range t.sessions {
		if (targetID != "" && s.TargetID == targetID) || (sessionID != "" && id == sessionID) {
			delete(t.sessions, id)
		}
	}
}

func (t *targetTracker) finish(id int, failed bool) (pendingCommand, bool) {
	cmd, ok := t.commands[id]
	delete(t.commands, id)
	if failed && cmd.Method == "Target.attachToTarget" {
		delete(t.attached, cmd.TargetID)
	}
	return cmd, ok
}

type debuggerStageError struct {
	Stage string
	Err   error
}

func (e *debuggerStageError) Error() string { return e.Stage + ": " + safeTransportError(e.Err) }
func (e *debuggerStageError) Unwrap() error { return e.Err }

// Observe reconnects without mutating the browser. Cancellation closes the
// websocket immediately even if the renderer/network service has hung.
func Observe(ctx context.Context, port int, emit func(Event)) {
	ObserveWithMode(ctx, port, ModeLight, emit)
}

// ObserveWithMode only attaches to workers in full mode.
func ObserveWithMode(ctx context.Context, port int, mode string, emit func(Event)) {
	if mode == ModeOff {
		return
	}
	failures := 0
	last := map[string]time.Time{}
	repeated := map[string]int{}
	output := emit
	emit = func(e Event) {
		if strings.HasPrefix(e.Name, "network.") {
			key := fmt.Sprint(e.Name, e.Fields["target_id"], e.Fields["domain"], e.Fields["net_error"], e.Fields["http_status"])
			if time.Since(last[key]) < 5*time.Second {
				repeated[key]++
				return
			}
			e.Fields["repeated_since_previous"] = repeated[key]
			if len(last) > 512 {
				last = map[string]time.Time{}
				repeated = map[string]int{}
			}
			last[key] = time.Now()
			delete(repeated, key)
		}
		output(e)
	}
	defer func() {
		for key, count := range repeated {
			if count > 0 {
				output(Event{"INFO", "network.repeat_summary", map[string]any{"aggregation_key": key, "repeated": count, "window_seconds": 5}})
			}
		}
	}()
	for ctx.Err() == nil {
		err := observeConnection(ctx, port, Mode(mode), emit)
		if ctx.Err() != nil {
			return
		}
		failures++
		if failures == 1 || failures%5 == 0 {
			fields := map[string]any{"reason": safeTransportError(err), "attempt": failures}
			var stage *debuggerStageError
			if errors.As(err, &stage) {
				fields["stage"] = stage.Stage
			}
			emit(Event{"WARN", "diagnostics.disconnected", fields})
		}
		timer := time.NewTimer(5 * time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func safeTransportError(err error) string {
	if err == nil {
		return "connection closed"
	}
	var staged *debuggerStageError
	if errors.As(err, &staged) {
		return staged.Stage + ": " + safeTransportError(staged.Err)
	}
	var errno syscall.Errno
	if errors.As(err, &errno) {
		return fmt.Sprintf("system_error=%d", uint64(errno))
	}
	// Keep actionable transport details without URLs, credentials or page data.
	var closed *websocket.CloseError
	if errors.As(err, &closed) {
		return fmt.Sprintf("websocket closed: code=%d", closed.Code)
	}
	var network net.Error
	if errors.As(err, &network) && network.Timeout() {
		return "debugger transport timeout"
	}
	var op *net.OpError
	if errors.As(err, &op) {
		return fmt.Sprintf("%s/%s: %T", op.Op, op.Net, op.Err)
	}
	return fmt.Sprintf("%T", err)
}

func observeConnection(ctx context.Context, port int, mode Mode, emit func(Event)) error {
	req, err := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("http://127.0.0.1:%d/json/version", port), nil)
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{Proxy: nil}}
	defer client.CloseIdleConnections()
	resp, err := client.Do(req)
	if err != nil {
		return &debuggerStageError{"http_version", err}
	}
	if resp.StatusCode != 200 {
		resp.Body.Close()
		return &debuggerStageError{"http_version", fmt.Errorf("HTTP status %d", resp.StatusCode)}
	}
	var version struct {
		Browser      string `json:"Browser"`
		WebSocketURL string `json:"webSocketDebuggerUrl"`
	}
	err = json.NewDecoder(resp.Body).Decode(&version)
	resp.Body.Close()
	if err != nil {
		return &debuggerStageError{"version_decode", err}
	}
	endpoint, err := url.Parse(version.WebSocketURL)
	if err != nil || endpoint.Hostname() != "127.0.0.1" || endpoint.Port() != fmt.Sprint(port) {
		return fmt.Errorf("unexpected debugger endpoint")
	}
	dialer := websocket.Dialer{HandshakeTimeout: 3 * time.Second, Proxy: nil}
	conn, _, err := dialer.DialContext(ctx, version.WebSocketURL, nil)
	if err != nil {
		return &debuggerStageError{"websocket_handshake", err}
	}
	defer conn.Close()
	conn.SetReadLimit(1024 * 1024)
	closed := make(chan struct{})
	defer close(closed)
	go func() {
		select {
		case <-ctx.Done():
			conn.Close()
		case <-closed:
		}
	}()
	_ = conn.SetReadDeadline(time.Now().Add(45 * time.Second))
	conn.SetPongHandler(func(string) error { return conn.SetReadDeadline(time.Now().Add(45 * time.Second)) })
	go func() {
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-closed:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				if conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(time.Second)) != nil {
					conn.Close()
					return
				}
			}
		}
	}()
	targets := targetTracker{
		commands: map[int]pendingCommand{},
		sessions: map[string]*session{},
		attached: map[string]bool{},
	}
	nextID := 0
	send := func(method string, params any, sessionID, targetID string) error {
		nextID++
		targets.commands[nextID] = pendingCommand{Method: method, SessionID: sessionID, TargetID: targetID, Sent: time.Now()}
		if err := conn.SetWriteDeadline(time.Now().Add(3 * time.Second)); err != nil {
			return err
		}
		return conn.WriteJSON(map[string]any{"id": nextID, "method": method, "params": params, "sessionId": sessionID})
	}
	if err = send("Target.setDiscoverTargets", map[string]any{"discover": true}, "", ""); err != nil {
		return err
	}
	for _, method := range []string{"SystemInfo.getInfo", "SystemInfo.getProcessInfo"} {
		if err = send(method, map[string]any{}, "", ""); err != nil {
			return err
		}
	}
	emit(Event{"INFO", "diagnostics.connected", map[string]any{"browser_version": version.Browser, "debug_port": port, "mode": string(mode)}})
	incoming := make(chan message, 256)
	readErrors := make(chan error, 1)
	go func() {
		for {
			var m message
			if e := conn.ReadJSON(&m); e != nil {
				readErrors <- e
				return
			}
			m.receivedAt = time.Now()
			select {
			case incoming <- m:
			case <-closed:
				return
			case <-ctx.Done():
				return
			}
		}
	}()
	processSampleAt := time.Now()
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		var m message
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err = <-readErrors:
			return &debuggerStageError{"websocket_read", err}
		case <-ticker.C:
			if time.Since(processSampleAt) >= 30*time.Second {
				if err = send("SystemInfo.getProcessInfo", map[string]any{}, "", ""); err != nil {
					return err
				}
				processSampleAt = time.Now()
			}
			for id, cmd := range targets.commands {
				if time.Since(cmd.Sent) > 10*time.Second {
					targets.finish(id, true)
					emit(Event{"WARN", "diagnostics.command_timeout", map[string]any{"command_id": id, "method": cmd.Method, "session_id": cmd.SessionID, "duration_ms": time.Since(cmd.Sent).Milliseconds()}})
				}
			}
			for _, s := range targets.sessions {
				for id, r := range s.Requests {
					if !r.Reported && !r.HeadersReceived && time.Since(r.Started) > 30*time.Second && r.Kind != "EventSource" && r.Kind != "WebSocket" && r.Kind != "Media" {
						emit(Event{"WARN", "network.pending", map[string]any{"target_id": s.TargetID, "domain": r.Domain, "resource_type": r.Kind, "duration_ms": time.Since(r.Started).Milliseconds(), "note": "尚未收到响应头；不能据此认定断网"}})
						r.Reported = true
						s.Requests[id] = r
					}
				}
			}
			continue
		case m = <-incoming:
		}
		if m.ID != 0 {
			failed := len(m.Error) > 0 && string(m.Error) != "null"
			cmd, ok := targets.finish(m.ID, failed)
			if !ok {
				continue
			}
			if failed {
				var failure struct {
					Code *int `json:"code"`
				}
				_ = json.Unmarshal(m.Error, &failure)
				emit(Event{"WARN", "diagnostics.command_failed", map[string]any{"command_id": m.ID, "method": cmd.Method, "session_id": cmd.SessionID, "cdp_error_present": true, "cdp_error_code": failure.Code}})
			} else if cmd.Method == "SystemInfo.getInfo" || cmd.Method == "SystemInfo.getProcessInfo" {
				emitSystemEvidence(cmd.Method, m.Result, emit)
			} else if cmd.Method == "Network.enable" {
				s := targets.sessions[cmd.SessionID]
				if s != nil {
					emit(Event{"INFO", "diagnostics.network_ready", map[string]any{"target_id": s.TargetID}})
				}
			}
			continue
		}
		switch m.Method {
		case "Target.targetCreated":
			var p struct {
				Info struct {
					ID   string `json:"targetId"`
					Type string `json:"type"`
				} `json:"targetInfo"`
			}
			if json.Unmarshal(m.Params, &p) != nil {
				continue
			}
			if p.Info.ID != "" && mode.observes(p.Info.Type) && !targets.attached[p.Info.ID] {
				if len(targets.attached) >= 128 {
					emit(Event{"WARN", "diagnostics.target_limit", map[string]any{"limit": 128, "target_type": p.Info.Type}})
					continue
				}
				targets.attached[p.Info.ID] = true
				if err = send("Target.attachToTarget", map[string]any{"targetId": p.Info.ID, "flatten": true}, "", p.Info.ID); err != nil {
					return err
				}
			}
		case "Target.attachedToTarget":
			var p struct {
				SessionID string `json:"sessionId"`
				Info      struct {
					ID   string `json:"targetId"`
					Type string `json:"type"`
				} `json:"targetInfo"`
			}
			if json.Unmarshal(m.Params, &p) != nil {
				continue
			}
			if !mode.observes(p.Info.Type) || !targets.attached[p.Info.ID] || p.SessionID == "" {
				continue
			}
			targets.sessions[p.SessionID] = &session{TargetID: p.Info.ID, Requests: map[string]request{}, TargetType: p.Info.Type, Lifecycle: "attached"}
			emit(Event{"INFO", "target.attached", map[string]any{"target_id": p.Info.ID, "target_type": p.Info.Type, "session_id": p.SessionID}})
			// No request/response bodies are retained or requested.
			if err = send("Network.enable", map[string]any{"maxPostDataSize": 0, "maxResourceBufferSize": 0, "maxTotalBufferSize": 0}, p.SessionID, p.Info.ID); err != nil {
				return err
			}
			if p.Info.Type == "page" {
				if err = send("Page.enable", map[string]any{}, p.SessionID, p.Info.ID); err != nil {
					return err
				}
			}
			if err = send("Inspector.enable", map[string]any{}, p.SessionID, p.Info.ID); err != nil {
				return err
			}
		case "Target.targetDestroyed", "Target.detachedFromTarget":
			var p struct {
				TargetID  string `json:"targetId"`
				SessionID string `json:"sessionId"`
			}
			if json.Unmarshal(m.Params, &p) != nil {
				continue
			}
			tracked := targets.attached[p.TargetID]
			targets.remove(p.TargetID, p.SessionID)
			if tracked && m.Method == "Target.targetDestroyed" {
				emit(Event{"INFO", "target.destroyed", map[string]any{"target_id": p.TargetID}})
			}
		default:
			handleEvent(m, targets.sessions, emit, m.receivedAt)
		}
	}
}

func handleEvent(m message, sessions map[string]*session, emit func(Event), now time.Time) {
	s := sessions[m.SessionID]
	if m.Method == "Target.targetCrashed" || m.Method == "Inspector.targetCrashed" {
		var p struct {
			TargetID  string `json:"targetId"`
			Status    string `json:"status"`
			ErrorCode *int   `json:"errorCode"`
		}
		if len(m.Params) != 0 && json.Unmarshal(m.Params, &p) != nil {
			emit(Event{"WARN", "diagnostics.invalid_event", map[string]any{"source_event": m.Method}})
			return
		}
		if s == nil {
			for _, candidate := range sessions {
				if candidate.TargetID == p.TargetID {
					s = candidate
					break
				}
			}
		}
		if s != nil {
			p.TargetID = s.TargetID
		}
		var code any
		if p.ErrorCode != nil {
			code = *p.ErrorCode
		}
		var status any
		if p.Status != "" {
			status = p.Status
		}
		verified := m.Method == "Target.targetCrashed" || p.Status != "" || p.ErrorCode != nil
		kind := "unknown"
		if s != nil {
			if verified {
				s.Crashed = true
			}
			kind = s.TargetType
		}
		fields := map[string]any{
			"target_id": p.TargetID, "target_type": kind, "session_id": m.SessionID,
			"source_event": m.Method, "status": status, "error_code": code, "error_code_present": p.ErrorCode != nil,
			"verified_crash": verified, "cause": "unknown", "observed_at": now.Format(time.RFC3339Nano),
		}
		if verified {
			emit(Event{"ERROR", "renderer.crashed", fields})
		} else {
			emit(Event{"WARN", "renderer.inspector_crashed", fields})
		}
		return
	}
	if s == nil {
		return
	}
	if m.Method == "Page.frameNavigated" || m.Method == "Page.frameStartedLoading" || m.Method == "Page.frameStoppedLoading" {
		s.Lifecycle = m.Method
		fields := map[string]any{"target_id": s.TargetID, "source_event": m.Method}
		if m.Method == "Page.frameNavigated" {
			var v struct {
				Frame struct {
					ID       string `json:"id"`
					ParentID string `json:"parentId"`
					URL      string `json:"url"`
				} `json:"frame"`
			}
			if json.Unmarshal(m.Params, &v) == nil {
				fields["domain"] = Domain(v.Frame.URL)
				if v.Frame.ParentID == "" && v.Frame.ID != "" {
					s.MainFrameID = v.Frame.ID
				}
			}
		}
		var stopped struct {
			FrameID string `json:"frameId"`
		}
		if s.Crashed && m.Method == "Page.frameStoppedLoading" && (len(m.Params) == 0 || json.Unmarshal(m.Params, &stopped) == nil) &&
			(stopped.FrameID == "" || s.MainFrameID == "" || stopped.FrameID == s.MainFrameID) {
			s.Crashed = false
			emit(Event{"INFO", "renderer.target_resumed", fields})
		} else {
			emit(Event{"INFO", "page.lifecycle", fields})
		}
		return
	}
	var p struct {
		Timestamp     *float64 `json:"timestamp"`
		RequestID     string   `json:"requestId"`
		Type          string   `json:"type"`
		ErrorText     string   `json:"errorText"`
		Canceled      bool     `json:"canceled"`
		BlockedReason string   `json:"blockedReason"`
		Request       struct {
			URL string `json:"url"`
		} `json:"request"`
		Response struct {
			URL              string             `json:"url"`
			Status           int                `json:"status"`
			Protocol         string             `json:"protocol"`
			Timing           map[string]float64 `json:"timing"`
			FromDiskCache    bool               `json:"fromDiskCache"`
			ConnectionReused bool               `json:"connectionReused"`
			SecurityDetails  struct {
				Protocol string `json:"protocol"`
				Cipher   string `json:"cipher"`
			} `json:"securityDetails"`
		} `json:"response"`
	}
	if json.Unmarshal(m.Params, &p) != nil {
		return
	}
	key := p.RequestID
	switch m.Method {
	case "Network.requestWillBeSent":
		domain := Domain(p.Request.URL)
		_, known := s.Requests[key]
		if domain != "" && (known || len(s.Requests) < 512) {
			s.Requests[key] = request{Domain: domain, Kind: p.Type, Started: now, CDPStarted: p.Timestamp}
		} else if domain != "" {
			s.RequestsOmitted++
			if s.RequestsOmitted == 1 || s.RequestsOmitted%512 == 0 {
				emit(Event{"WARN", "diagnostics.request_limit", map[string]any{"target_id": s.TargetID, "limit": 512, "omitted_requests": s.RequestsOmitted}})
			}
		}
	case "Network.responseReceived":
		r := s.Requests[key]
		r.HeadersReceived = true
		if r.Domain == "" {
			r.Domain = Domain(p.Response.URL)
		}
		_, known := s.Requests[key]
		if known || len(s.Requests) < 512 {
			s.Requests[key] = r
		}
		timing := measureRequest(r, now, p.Timestamp)
		if p.Response.Status >= 400 || timing.local >= 3000 {
			domain := Domain(p.Response.URL)
			if domain == "" {
				domain = r.Domain
			}
			fields := map[string]any{
				"target_id": s.TargetID, "domain": domain, "resource_type": p.Type, "http_status": p.Response.Status,
				"protocol": p.Response.Protocol, "request_id": p.RequestID, "cache": p.Response.FromDiskCache,
				"connection_reused": p.Response.ConnectionReused, "timing": networkTimingEvidence(p.Response.Timing),
				"tls_protocol": p.Response.SecurityDetails.Protocol, "tls_cipher": p.Response.SecurityDetails.Cipher,
			}
			timing.addTo(fields)
			emit(Event{"WARN", "network.response", fields})
		}
	case "Network.loadingFinished":
		delete(s.Requests, key)
	case "Network.loadingFailed":
		r := s.Requests[key]
		delete(s.Requests, key)
		level := "ERROR"
		if p.Canceled {
			level = "INFO"
		}
		// Chromium net error identifiers are sufficient; arbitrary error strings
		// could contain addresses, credentials or user content.
		code := "unknown"
		if strings.HasPrefix(p.ErrorText, "net::ERR_") {
			code = strings.Fields(p.ErrorText)[0]
		}
		fields := map[string]any{
			"target_id": s.TargetID, "domain": r.Domain, "resource_type": p.Type, "net_error": code,
			"canceled": p.Canceled, "blocked_reason": p.BlockedReason, "request_id": p.RequestID,
			"source_event": m.Method, "last_page_event": s.Lifecycle,
			"request_start_observed": !r.Started.IsZero(), "failure_scope": "request",
		}
		measureRequest(r, now, p.Timestamp).addTo(fields)
		emit(Event{level, "network.failed", fields})
	}
}

func Domain(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	return u.Hostname()
}
