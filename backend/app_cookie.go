package backend

import (
	"ant-chrome/backend/internal/browser"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

const (
	cdpHTTPTimeout               = 3 * time.Second
	cdpWebSocketHandshakeTimeout = 3 * time.Second
	cdpWebSocketReadTimeout      = 5 * time.Second
)

// ============================================================================
// Cookie 管理 API（通过 CDP）
// ============================================================================

// CookieInfo 表示单条浏览器 Cookie
type CookieInfo struct {
	Name     string  `json:"name"`
	Value    string  `json:"value"`
	Domain   string  `json:"domain"`
	Path     string  `json:"path"`
	Expires  float64 `json:"expires"`
	HttpOnly bool    `json:"httpOnly"`
	Secure   bool    `json:"secure"`
	SameSite string  `json:"sameSite"`
}

// cdpTarget 表示 /json 接口返回的调试目标
type cdpTarget struct {
	ID                   string `json:"id"`
	Title                string `json:"title"`
	URL                  string `json:"url"`
	WebSocketDebuggerUrl string `json:"webSocketDebuggerUrl"`
	Type                 string `json:"type"`
}

type cdpBrowserVersion struct {
	WebSocketDebuggerUrl string `json:"webSocketDebuggerUrl"`
}

// cdpMessage 是 CDP 协议消息结构
type cdpMessage struct {
	SessionID string         `json:"sessionId,omitempty"`
	Id        int            `json:"id"`
	Method    string         `json:"method,omitempty"`
	Params    map[string]any `json:"params,omitempty"`
}

// cdpResponse 是 CDP 协议响应结构
type cdpResponse struct {
	Id     int            `json:"id"`
	Result map[string]any `json:"result,omitempty"`
	Error  *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

type cdpJSONReader interface {
	ReadJSON(v interface{}) error
}

func readCDPResponseForID(reader cdpJSONReader, requestID int) (cdpResponse, error) {
	if reader == nil {
		return cdpResponse{}, fmt.Errorf("CDP reader is nil")
	}
	for {
		var response cdpResponse
		if err := reader.ReadJSON(&response); err != nil {
			return cdpResponse{}, err
		}
		if response.Id != requestID {
			continue
		}
		return response, nil
	}
}

func cdpGetEndpointBody(debugPort int, endpoint string) ([]byte, error) {
	client := &http.Client{Timeout: cdpHTTPTimeout}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d%s", debugPort, endpoint))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status: %s", resp.Status)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("读取响应失败: %w", err)
	}
	return body, nil
}

func cdpDialWebSocket(wsURL string) (*websocket.Conn, error) {
	dialer := *websocket.DefaultDialer
	dialer.HandshakeTimeout = cdpWebSocketHandshakeTimeout
	conn, _, err := dialer.Dial(wsURL, nil)
	if err != nil {
		return nil, err
	}
	return conn, nil
}

// cdpCall selects an existing tab for light startup. Never use it for self-checks or cookies.
func cdpCall(debugPort int, method string, params map[string]any) (map[string]any, error) {
	// 1. 获取 WebSocket 调试地址
	body, err := cdpGetEndpointBody(debugPort, "/json")
	if err != nil {
		return nil, fmt.Errorf("CDP /json 请求失败: %w", err)
	}

	var targets []cdpTarget
	if err := json.Unmarshal(body, &targets); err != nil || len(targets) == 0 {
		return nil, fmt.Errorf("CDP targets 解析失败或为空")
	}

	wsURL := ""
	for _, t := range targets {
		if t.Type == "page" && t.WebSocketDebuggerUrl != "" {
			wsURL = t.WebSocketDebuggerUrl
			break
		}
	}
	if wsURL == "" && targets[0].WebSocketDebuggerUrl != "" {
		wsURL = targets[0].WebSocketDebuggerUrl
	}
	if wsURL == "" {
		return nil, fmt.Errorf("未找到可用的 WebSocket 调试地址")
	}

	// 2. 建立 WebSocket 连接
	conn, err := cdpDialWebSocket(wsURL)
	if err != nil {
		return nil, fmt.Errorf("WebSocket 连接失败: %w", err)
	}
	defer conn.Close()
	conn.SetReadDeadline(time.Now().Add(cdpWebSocketReadTimeout))

	conn.SetWriteDeadline(time.Now().Add(cdpWebSocketReadTimeout))
	return browserCDPRequest(conn, cdpMessage{Id: 1, Method: method, Params: params})
}

func browserWebSocketURL(debugPort int) (string, error) {
	body, err := cdpGetEndpointBody(debugPort, "/json/version")
	if err != nil {
		return "", fmt.Errorf("CDP /json/version 请求失败: %w", err)
	}
	var version cdpBrowserVersion
	if err := json.Unmarshal(body, &version); err != nil {
		return "", fmt.Errorf("CDP browser target 解析失败: %w", err)
	}
	wsURL := strings.TrimSpace(version.WebSocketDebuggerUrl)
	if wsURL == "" {
		return "", fmt.Errorf("未找到浏览器级 WebSocket 调试地址")
	}
	return wsURL, nil
}

func browserCDPRequest(conn *websocket.Conn, msg cdpMessage) (map[string]any, error) {
	if err := conn.WriteJSON(msg); err != nil {
		return nil, fmt.Errorf("%s 发送失败: %w", msg.Method, err)
	}
	reply, err := readCDPResponseForID(conn, msg.Id)
	if err != nil {
		if msg.Method == "Browser.close" {
			return nil, nil // Browser.close may close the socket before replying.
		}
		return nil, fmt.Errorf("%s 响应读取失败: %w", msg.Method, err)
	}
	if reply.Error != nil {
		return nil, fmt.Errorf("%s: %s", msg.Method, reply.Error.Message)
	}
	return reply.Result, nil
}

func cdpBrowserCallResult(debugPort int, method string, params map[string]any) (map[string]any, error) {
	wsURL, err := browserWebSocketURL(debugPort)
	if err != nil {
		return nil, err
	}
	conn, err := cdpDialWebSocket(wsURL)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	deadline := time.Now().Add(cdpWebSocketReadTimeout)
	conn.SetReadDeadline(deadline)
	conn.SetWriteDeadline(deadline)
	return browserCDPRequest(conn, cdpMessage{Id: 1, Method: method, Params: params})
}

func cdpBrowserCall(debugPort int, method string, params map[string]any) error {
	_, err := cdpBrowserCallResult(debugPort, method, params)
	return err
}

// A WebSocket read timeout poisons the connection. Close on a fresh connection
// to the same browser identity, independent of the evaluation deadline.
func closeCheckTarget(wsURL, targetID string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	conn, _, err := websocket.DefaultDialer.DialContext(ctx, wsURL, nil)
	if err != nil {
		return err
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	conn.SetReadDeadline(deadline)
	conn.SetWriteDeadline(deadline)
	result, err := browserCDPRequest(conn, cdpMessage{Id: 1, Method: "Target.closeTarget", Params: map[string]any{"targetId": targetID}})
	if err == nil && result["success"] == false {
		return fmt.Errorf("Target.closeTarget 未成功")
	}
	return err
}

func evaluateInCheckTarget(debugPort int, params map[string]any, timeout time.Duration) (result map[string]any, err error) {
	wsURL, err := browserWebSocketURL(debugPort)
	if err != nil {
		return nil, err
	}
	conn, err := cdpDialWebSocket(wsURL)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	deadline := time.Now().Add(cdpWebSocketReadTimeout)
	conn.SetReadDeadline(deadline)
	conn.SetWriteDeadline(deadline)
	created, err := browserCDPRequest(conn, cdpMessage{Id: 1, Method: "Target.createTarget", Params: map[string]any{"url": "about:blank", "background": true}})
	if err != nil {
		return nil, err
	}
	targetID, _ := created["targetId"].(string)
	if targetID == "" {
		return nil, fmt.Errorf("Target.createTarget 未返回 targetId")
	}
	defer func() {
		if closeErr := closeCheckTarget(wsURL, targetID); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("关闭指纹自测页失败: %w", closeErr))
		}
	}()
	attached, err := browserCDPRequest(conn, cdpMessage{Id: 2, Method: "Target.attachToTarget", Params: map[string]any{"targetId": targetID, "flatten": true}})
	if err != nil {
		return nil, err
	}
	session, _ := attached["sessionId"].(string)
	if session == "" {
		return nil, fmt.Errorf("Target.attachToTarget 未返回 sessionId")
	}
	deadline = time.Now().Add(timeout)
	conn.SetReadDeadline(deadline)
	conn.SetWriteDeadline(deadline)
	return browserCDPRequest(conn, cdpMessage{Id: 3, Method: "Runtime.evaluate", SessionID: session, Params: params})
}

// getDebugPort 获取运行中实例的调试端口
func (a *App) getDebugPort(profileId string) (int, error) {
	a.browserMgr.Mutex.Lock()
	defer a.browserMgr.Mutex.Unlock()
	profile, exists := a.browserMgr.Profiles[profileId]
	if !exists {
		return 0, fmt.Errorf("profile not found: %s", profileId)
	}
	if browser.NormalizeProfileRuntimeState(profile) != browser.RuntimeRunning || !profile.Running {
		return 0, fmt.Errorf("实例未运行")
	}
	if profile.DebugPort == 0 || !profile.DebugReady {
		return 0, fmt.Errorf("实例调试接口尚未就绪，请稍后重试")
	}
	return profile.DebugPort, nil
}

// BrowserGetCookies 通过 CDP 获取实例所有 Cookie
func (a *App) BrowserGetCookies(profileId string) ([]CookieInfo, error) {
	debugPort, err := a.getDebugPort(profileId)
	if err != nil {
		return nil, err
	}

	result, err := cdpBrowserCallResult(debugPort, "Storage.getCookies", nil)
	if err != nil {
		return nil, err
	}

	cookiesRaw, ok := result["cookies"]
	if !ok {
		return []CookieInfo{}, nil
	}

	// 通过 JSON 二次解析
	data, _ := json.Marshal(cookiesRaw)
	var cookies []CookieInfo
	if err := json.Unmarshal(data, &cookies); err != nil {
		return nil, fmt.Errorf("Cookie 解析失败: %w", err)
	}
	return cookies, nil
}

// BrowserClearCookies 通过 CDP 清除实例所有 Cookie
func (a *App) BrowserClearCookies(profileId string) error {
	debugPort, err := a.getDebugPort(profileId)
	if err != nil {
		return err
	}
	err = cdpBrowserCall(debugPort, "Storage.clearCookies", nil)
	return err
}

// BrowserExportCookies 导出 Netscape 格式 Cookie 字符串
func (a *App) BrowserExportCookies(profileId string) (string, error) {
	cookies, err := a.BrowserGetCookies(profileId)
	if err != nil {
		return "", err
	}
	return formatNetscapeCookies(cookies), nil
}

func formatNetscapeCookies(cookies []CookieInfo) string {
	var sb strings.Builder
	sb.WriteString("# Netscape HTTP Cookie File\n")
	sb.WriteString("# Generated by BrowserManager\n\n")

	for _, c := range cookies {
		domain := strings.TrimSpace(c.Domain)
		if c.HttpOnly {
			domain = "#HttpOnly_" + domain
		}
		includeSubdomains := "FALSE"
		if strings.HasPrefix(c.Domain, ".") {
			includeSubdomains = "TRUE"
		}
		secure := "FALSE"
		if c.Secure {
			secure = "TRUE"
		}
		expires := int64(c.Expires)
		if expires <= 0 {
			expires = 0
		}
		sb.WriteString(fmt.Sprintf("%s\t%s\t%s\t%s\t%d\t%s\t%s\n",
			domain, includeSubdomains, c.Path, secure, expires, c.Name, c.Value))
	}
	return sb.String()
}
