package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"webrecorder/replay"
	"webrecorder/store"
)

// SessionInfo 是 list_sessions 工具返回给 LLM 的会话摘要结构。
type SessionInfo struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	StartedAt    string `json:"started_at"`
	EndedAt      string `json:"ended_at"`
	RequestCount int    `json:"request_count"`
}

// ListSessionsArgs 是 list_sessions 工具的入参。
type ListSessionsArgs struct {
	Limit         int  `json:"limit"`
	IncludeActive bool `json:"include_active"`
}

// ListSessions 是 list_sessions 工具的处理函数（纯函数，不依赖 MCP 框架，可独立测）。
// limit<=0 或 >100 时 clamp 到 50（与 store 默认一致）。
func ListSessions(st *store.Store, args ListSessionsArgs) ([]SessionInfo, error) {
	limit := args.Limit
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	sessions, err := st.ListSessions(limit, args.IncludeActive)
	if err != nil {
		return nil, err
	}
	out := make([]SessionInfo, 0, len(sessions))
	for _, s := range sessions {
		out = append(out, SessionInfo{
			ID:           s.ID,
			Name:         s.Name,
			StartedAt:    s.StartedAt,
			EndedAt:      s.EndedAt,
			RequestCount: s.RequestCount,
		})
	}
	return out, nil
}

// RequestSummary 是 list_requests / search_requests 返回给 LLM 的请求摘要。
type RequestSummary struct {
	ID           string `json:"id"`
	Method       string `json:"method"`
	URL          string `json:"url"`
	StatusCode   int    `json:"status_code"`
	ResourceType string `json:"resource_type"`
	StartedAt    string `json:"started_at"`
}

// ListRequestsArgs 是 list_requests 工具的入参。
type ListRequestsArgs struct {
	SessionID    string `json:"session_id"`
	URLContains  string `json:"url_contains"`
	Method       string `json:"method"`
	ResourceType string `json:"resource_type"`
	Limit        int    `json:"limit"`
}

// ListRequests 是 list_requests 工具的处理函数。
// limit<=0 或 >500 时 clamp 到 100。
func ListRequests(st *store.Store, args ListRequestsArgs) ([]RequestSummary, error) {
	limit := args.Limit
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	reqs, err := st.ListRequests(args.SessionID, store.ListReqFilters{
		URLContains:  args.URLContains,
		Method:       args.Method,
		ResourceType: args.ResourceType,
		Limit:        limit,
	})
	if err != nil {
		return nil, err
	}
	out := make([]RequestSummary, 0, len(reqs))
	for _, r := range reqs {
		out = append(out, RequestSummary{
			ID: r.ID, Method: r.Method, URL: r.URL,
			StatusCode: r.StatusCode, ResourceType: r.ResourceType, StartedAt: r.StartedAt,
		})
	}
	return out, nil
}

// GetRequestArgs 是 get_request 工具的入参。
type GetRequestArgs struct {
	RequestID      string `json:"request_id"`
	IncludeHeaders bool   `json:"include_headers"`
}

// RequestDetail 是 get_request 工具返回的完整请求元数据。
// RequestBody 用 base64 编码返回（请求体可能二进制）。
type RequestDetail struct {
	RequestSummary
	TabID           int               `json:"tab_id,omitempty"`
	URLHost         string            `json:"url_host"`
	URLPath         string            `json:"url_path"`
	RequestHeaders  map[string]string `json:"request_headers,omitempty"`
	RequestBody     string            `json:"request_body"`
	RequestBodyEnc  string            `json:"request_body_encoding"`
	ResponseHeaders map[string]string `json:"response_headers,omitempty"`
	ContentType     string            `json:"content_type"`
	CompletedAt     string            `json:"completed_at"`
	DurationMs      int               `json:"duration_ms"`
}

// GetRequest 是 get_request 工具的处理函数。
func GetRequest(st *store.Store, args GetRequestArgs) (*RequestDetail, error) {
	r, err := st.GetRequest(args.RequestID)
	if err != nil {
		return nil, fmt.Errorf("request not found: %s", args.RequestID)
	}
	d := &RequestDetail{
		RequestSummary: RequestSummary{
			ID: r.ID, Method: r.Method, URL: r.URL,
			StatusCode: r.StatusCode, ResourceType: r.ResourceType, StartedAt: r.StartedAt,
		},
		TabID: r.TabID, URLHost: r.URLHost, URLPath: r.URLPath,
		RequestBodyEnc: r.RequestBodyEncoding, ContentType: r.ContentType,
		CompletedAt: r.CompletedAt, DurationMs: r.DurationMs,
	}
	// 请求体 base64 编码返回（请求体可能二进制）
	if len(r.RequestBody) > 0 {
		d.RequestBody = base64.StdEncoding.EncodeToString(r.RequestBody)
	}
	if args.IncludeHeaders {
		// headers 是 JSON string，解析失败则返回空 map（不致命）
		_ = json.Unmarshal([]byte(r.RequestHeaders), &d.RequestHeaders)
		_ = json.Unmarshal([]byte(r.ResponseHeaders), &d.ResponseHeaders)
	}
	return d, nil
}

// GetResponseBodyArgs 是 get_response_body 工具的入参。
type GetResponseBodyArgs struct {
	RequestID string `json:"request_id"`
	MaxSize   int    `json:"max_size"`
}

// BodyResult 是 get_response_body 工具返回的响应体。
type BodyResult struct {
	Body      string `json:"body"`
	Encoding  string `json:"encoding"`
	Size      int    `json:"size"`
	Truncated bool   `json:"truncated"`
}

// ErrStaticNoBody 静态资源调 get_response_body 时返回的错误，引导 LLM 改用 replay_static。
var ErrStaticNoBody = fmt.Errorf("static resource has no body, use replay_static")

// GetResponseBody 是 get_response_body 工具的处理函数。
// 静态资源（resource_type=static）返回 ErrStaticNoBody 引导 LLM 用 replay_static。
func GetResponseBody(st *store.Store, args GetResponseBodyArgs) (*BodyResult, error) {
	r, err := st.GetRequest(args.RequestID)
	if err != nil {
		return nil, fmt.Errorf("request not found: %s", args.RequestID)
	}
	if r.ResourceType == "static" {
		return nil, ErrStaticNoBody
	}
	rb, err := st.GetResponseBody(args.RequestID)
	if err != nil {
		return nil, fmt.Errorf("response body not found")
	}
	maxSize := args.MaxSize
	if maxSize <= 0 {
		maxSize = 1024 * 1024 // 默认 1MB
	}
	body := rb.Body
	truncated := false
	if len(body) > maxSize {
		body = body[:maxSize]
		truncated = true
	}
	// 文本类直接返回，二进制 base64
	enc := "text"
	out := string(body)
	if rb.Encoding == "base64" || isBinaryContentType(r.ContentType) {
		enc = "base64"
		out = base64.StdEncoding.EncodeToString(body)
	}
	return &BodyResult{Body: out, Encoding: enc, Size: len(rb.Body), Truncated: truncated || rb.Truncated}, nil
}

// isBinaryContentType 判断 content-type 是否为二进制类型（响应体需 base64 编码返回）。
func isBinaryContentType(ct string) bool {
	ct = strings.ToLower(strings.SplitN(ct, ";", 2)[0])
	return strings.HasPrefix(ct, "image/") || strings.HasPrefix(ct, "font/") ||
		ct == "application/octet-stream" || strings.HasPrefix(ct, "video/")
}

// SearchRequestsArgs 是 search_requests 工具的入参。
type SearchRequestsArgs struct {
	SessionID string `json:"session_id"`
	Query     string `json:"query"`
	Limit     int    `json:"limit"`
}

// SearchRequests 是 search_requests 工具的处理函数。
// limit<=0 或 >500 时 clamp 到 50。
func SearchRequests(st *store.Store, args SearchRequestsArgs) ([]RequestSummary, error) {
	limit := args.Limit
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	if args.Query == "" {
		return nil, fmt.Errorf("query is required")
	}
	reqs, err := st.SearchRequests(args.SessionID, args.Query, limit)
	if err != nil {
		return nil, err
	}
	out := make([]RequestSummary, 0, len(reqs))
	for _, r := range reqs {
		out = append(out, RequestSummary{
			ID: r.ID, Method: r.Method, URL: r.URL,
			StatusCode: r.StatusCode, ResourceType: r.ResourceType, StartedAt: r.StartedAt,
		})
	}
	return out, nil
}

// ReplayStaticArgs 是 replay_static 工具的入参。
type ReplayStaticArgs struct {
	RequestID      string `json:"request_id"`
	IncludeHeaders bool   `json:"include_headers"`
	MaxSize        int    `json:"max_size"`
	Timeout        int    `json:"timeout"`
}

// ReplayStatic 是 replay_static 工具的处理函数。
// 用存的请求元数据重新请求静态资源，返回响应体。
// 动态资源（resource_type=dynamic）在 replay.Do 内部返回 error 引导用 get_response_body。
// 4xx/5xx 不返回 error，而是 ReplayFailed=true 填到 result 里返回。
func ReplayStatic(st *store.Store, args ReplayStaticArgs) (*replay.ReplayResult, error) {
	return replay.Do(st, args.RequestID, replay.ReplayOpts{
		IncludeHeaders: args.IncludeHeaders,
		MaxSize:        args.MaxSize,
		TimeoutSec:     args.Timeout,
	})
}

// ReplayRequestArgs 是 replay_request 工具的入参。
type ReplayRequestArgs struct {
	RequestID       string            `json:"request_id"`
	ParamOverrides  map[string]string `json:"param_overrides"`
	HeadersOverrides map[string]string `json:"headers_overrides"`
	IncludeHeaders  bool              `json:"include_headers"`
	MaxSize         int               `json:"max_size"`
	Timeout         int               `json:"timeout"`
}

// ReplayRequest 用存的请求元数据重放（支持 static + dynamic），可覆盖 URL query 参数和 headers。
// 默认用录制的 headers（含 cookie/authorization），可用 headers_overrides 覆盖（如换当前 authorization）。
// 用于自动查分页、改参数重试。注意：对有副作用的 POST 请求要谨慎。
func ReplayRequest(st *store.Store, args ReplayRequestArgs) (*replay.ReplayResult, error) {
	return replay.ReplayRequest(st, args.RequestID, args.ParamOverrides, args.HeadersOverrides, replay.ReplayOpts{
		IncludeHeaders: args.IncludeHeaders,
		MaxSize:        args.MaxSize,
		TimeoutSec:     args.Timeout,
	})
}

// NavigateArgs 是 navigate 工具的入参。
type NavigateArgs struct {
	URL   string `json:"url"`
	TabID int    `json:"tabId"`
}

// NavigateResult 是 navigate 工具返回的结果。
// receiver 没起 / 扩展没连 / WS 超时都不返回 error，而是 OK=false + Error 字符串（让 LLM 能读到原因）。
type NavigateResult struct {
	OK       bool   `json:"ok"`
	FinalURL string `json:"final_url,omitempty"`
	Title    string `json:"title,omitempty"`
	Error    string `json:"error,omitempty"`
}

// Navigate 是 navigate 工具的处理函数。
// 通过 HTTP 调常驻进程的 /internal/navigate 端点，常驻进程再通过 WS 转给扩展。
// httpPort 是常驻进程的 HTTP 端口（MCP 进程和常驻进程不在一起）。
func Navigate(httpPort int, args NavigateArgs) (*NavigateResult, error) {
	body, _ := json.Marshal(map[string]interface{}{
		"url": args.URL, "tabId": args.TabID,
	})
	resp, err := http.Post(
		fmt.Sprintf("http://127.0.0.1:%d/internal/navigate", httpPort),
		"application/json", bytes.NewReader(body),
	)
	if err != nil {
		return &NavigateResult{OK: false, Error: "receiver not running: " + err.Error()}, nil
	}
	defer resp.Body.Close()

	// 常驻进程在内部错误时（扩展没连、globalCS nil）用 http.Error 返回纯文本 + non-200。
	// 此时 body 不是 JSON，json.Decode 会失败且 wsResp 保持零值（Error=""），LLM 读不到原因。
	// 这里在 Decode 前拦截 non-200，把状态码和纯文本 body 透传到 Error。
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return &NavigateResult{
			OK: false,
			Error: fmt.Sprintf("receiver error (%d): %s", resp.StatusCode, strings.TrimSpace(string(body))),
		}, nil
	}

	var wsResp struct {
		ID     string          `json:"id"`
		OK     bool            `json:"ok"`
		Result json.RawMessage `json:"result"`
		Error  string          `json:"error"`
	}
	json.NewDecoder(resp.Body).Decode(&wsResp)

	if !wsResp.OK {
		return &NavigateResult{OK: false, Error: wsResp.Error}, nil
	}
	var r struct {
		FinalURL string `json:"finalUrl"`
		Title    string `json:"title"`
	}
	json.Unmarshal(wsResp.Result, &r)
	return &NavigateResult{OK: true, FinalURL: r.FinalURL, Title: r.Title}, nil
}

// EvaluateArgs 是 evaluate 工具的入参。
type EvaluateArgs struct {
	Script  string `json:"script"`
	TabID   int    `json:"tabId"`
	Timeout int    `json:"timeout"`
}

// EvaluateResult 是 evaluate 工具返回的结果。
// Result 是扩展执行 JS 后返回的原始 JSON（可能是字符串/数字/对象等）。
type EvaluateResult struct {
	OK        bool            `json:"ok"`
	Result    json.RawMessage `json:"result,omitempty"`
	Exception string          `json:"exception,omitempty"`
	Error     string          `json:"error,omitempty"`
}

// Evaluate 是 evaluate 工具的处理函数。
// 通过 HTTP 调常驻进程的 /internal/evaluate 端点，常驻进程再通过 WS 转给扩展。
// timeout<=0 时默认 10 秒。
func Evaluate(httpPort int, args EvaluateArgs) (*EvaluateResult, error) {
	timeout := args.Timeout
	if timeout <= 0 {
		timeout = 10
	}
	body, _ := json.Marshal(map[string]interface{}{
		"script": args.Script, "tabId": args.TabID, "timeout": timeout,
	})
	resp, err := http.Post(
		fmt.Sprintf("http://127.0.0.1:%d/internal/evaluate", httpPort),
		"application/json", bytes.NewReader(body),
	)
	if err != nil {
		return &EvaluateResult{OK: false, Error: "receiver not running: " + err.Error()}, nil
	}
	defer resp.Body.Close()

	// 常驻进程在内部错误时（扩展没连、globalCS nil）用 http.Error 返回纯文本 + non-200。
	// 此时 body 不是 JSON，json.Decode 会失败且 wsResp 保持零值（Error=""），LLM 读不到原因。
	// 这里在 Decode 前拦截 non-200，把状态码和纯文本 body 透传到 Error。
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return &EvaluateResult{
			OK: false,
			Error: fmt.Sprintf("receiver error (%d): %s", resp.StatusCode, strings.TrimSpace(string(body))),
		}, nil
	}

	var wsResp struct {
		ID     string          `json:"id"`
		OK     bool            `json:"ok"`
		Result json.RawMessage `json:"result"`
		Error  string          `json:"error"`
	}
	json.NewDecoder(resp.Body).Decode(&wsResp)

	if !wsResp.OK {
		return &EvaluateResult{OK: false, Error: wsResp.Error}, nil
	}
	return &EvaluateResult{OK: true, Result: wsResp.Result}, nil
}

