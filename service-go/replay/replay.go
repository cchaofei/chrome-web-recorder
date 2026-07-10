// Package replay 用存的请求元数据重新发起 HTTP 请求，返回响应体。
// 主要用途：静态资源（JS/CSS/图片等）录制时不存响应体，需要时重新拉取。
package replay

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"webrecorder/store"
)

// ReplayOpts 是 replay.Do 的可选参数。
type ReplayOpts struct {
	IncludeHeaders bool
	MaxSize        int
	TimeoutSec     int
}

// ReplayResult 是 replay.Do 的返回值。
// Body 按 ContentType 决定 text 或 base64 编码。
type ReplayResult struct {
	Status       int    `json:"status"`
	ContentType  string `json:"content_type"`
	Body         string `json:"body"`
	Encoding     string `json:"encoding"`
	Truncated    bool   `json:"truncated"`
	ReplayFailed bool   `json:"replay_failed,omitempty"`
}

// autoHeaders 是 Go http.Client 自动管理的头，replay 时跳过，
// 否则会冲突或被覆盖（Host/Content-Length 由 client 算，Connection/Accept-Encoding 由 transport 管）。
var autoHeaders = map[string]bool{
	"host": true, "content-length": true, "connection": true,
	"transfer-encoding": true, "content-encoding": true, "accept-encoding": true,
}

// Do 用存的请求元数据重新发起请求，返回响应体。
// 动态资源（resource_type=dynamic）返回 error，引导调用方用 get_response_body。
// 4xx/5xx 不返回 error，而是把 ReplayFailed=true 填到 result 里返回（LLM 能拿到 status）。
// 只有 request not found、dynamic、build request 失败、网络失败才返回 error。
func Do(st *store.Store, requestID string, opts ReplayOpts) (*ReplayResult, error) {
	r, err := st.GetRequest(requestID)
	if err != nil {
		return nil, fmt.Errorf("request not found: %s", requestID)
	}
	if r.ResourceType == "dynamic" {
		return nil, fmt.Errorf("dynamic resource, use get_response_body")
	}

	timeoutSec := opts.TimeoutSec
	if timeoutSec <= 0 {
		timeoutSec = 30
	}
	maxSize := opts.MaxSize
	if maxSize <= 0 {
		maxSize = 1024 * 1024 // 1MB 默认
	}

	// headers 是 JSON string，解析失败按空 map 处理（不致命）
	var reqHeaders map[string]string
	_ = json.Unmarshal([]byte(r.RequestHeaders), &reqHeaders)

	var bodyReader io.Reader
	if len(r.RequestBody) > 0 {
		bodyReader = strings.NewReader(string(r.RequestBody))
	}

	httpReq, err := http.NewRequest(r.Method, r.URL, bodyReader)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	for k, v := range reqHeaders {
		if autoHeaders[strings.ToLower(k)] {
			continue
		}
		httpReq.Header.Set(k, v)
	}

	client := &http.Client{Timeout: time.Duration(timeoutSec) * time.Second}
	resp, err := client.Do(httpReq)
	if err != nil {
		// 网络错误：返回 error 让 handler 报错，同时塞个空 result 方便调用方判 nil
		return &ReplayResult{ReplayFailed: true}, fmt.Errorf("replay request failed: %w", err)
	}
	defer resp.Body.Close()

	// 多读 1 字节判断是否超 maxSize，避免读完整个无限大响应
	body, err := io.ReadAll(io.LimitReader(resp.Body, int64(maxSize)+1))
	if err != nil {
		return &ReplayResult{Status: resp.StatusCode, ReplayFailed: true}, err
	}
	truncated := len(body) > maxSize
	if truncated {
		body = body[:maxSize]
	}

	result := &ReplayResult{
		Status:      resp.StatusCode,
		ContentType: resp.Header.Get("Content-Type"),
		Truncated:   truncated,
	}
	if resp.StatusCode >= 400 {
		result.ReplayFailed = true
	}

	// 按内容类型决定编码：二进制 base64，文本类直接 string
	if isBinary(resp.Header.Get("Content-Type")) {
		result.Encoding = "base64"
		result.Body = base64.StdEncoding.EncodeToString(body)
	} else {
		result.Encoding = "text"
		result.Body = string(body)
	}
	return result, nil
}

// ReplayRequest 用存的请求元数据重放，支持覆盖 URL query 参数和 headers。
// 不区分 static/dynamic（dynamic 也重放，用于自动查分页、改参数重试等）。
// 默认用录制的 headers（含 cookie/authorization），可用 headersOverrides 覆盖（如换当前 authorization）。
// 注意：对有副作用的 POST 请求要谨慎。
func ReplayRequest(st *store.Store, requestID string, paramOverrides map[string]string, headersOverrides map[string]string, opts ReplayOpts) (*ReplayResult, error) {
	r, err := st.GetRequest(requestID)
	if err != nil {
		return nil, fmt.Errorf("request not found: %s", requestID)
	}

	timeoutSec := opts.TimeoutSec
	if timeoutSec <= 0 {
		timeoutSec = 30
	}
	maxSize := opts.MaxSize
	if maxSize <= 0 {
		maxSize = 1024 * 1024
	}

	// 解析 URL，应用 param overrides（覆盖 query 参数，如 page=2）
	finalURL := r.URL
	if len(paramOverrides) > 0 {
		u, err := url.Parse(r.URL)
		if err != nil {
			return nil, fmt.Errorf("parse url: %w", err)
		}
		q := u.Query()
		for k, v := range paramOverrides {
			q.Set(k, v)
		}
		u.RawQuery = q.Encode()
		finalURL = u.String()
	}

	// 合并 headers：录制的 + overrides（overrides 覆盖，用于换当前 authorization/cookie）
	var reqHeaders map[string]string
	_ = json.Unmarshal([]byte(r.RequestHeaders), &reqHeaders)
	merged := make(map[string]string)
	for k, v := range reqHeaders {
		merged[k] = v
	}
	for k, v := range headersOverrides {
		merged[k] = v
	}

	var bodyReader io.Reader
	if len(r.RequestBody) > 0 {
		bodyReader = strings.NewReader(string(r.RequestBody))
	}

	httpReq, err := http.NewRequest(r.Method, finalURL, bodyReader)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	for k, v := range merged {
		if autoHeaders[strings.ToLower(k)] {
			continue
		}
		httpReq.Header.Set(k, v)
	}

	client := &http.Client{Timeout: time.Duration(timeoutSec) * time.Second}
	resp, err := client.Do(httpReq)
	if err != nil {
		return &ReplayResult{ReplayFailed: true}, fmt.Errorf("replay request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, int64(maxSize)+1))
	if err != nil {
		return &ReplayResult{Status: resp.StatusCode, ReplayFailed: true}, err
	}
	truncated := len(body) > maxSize
	if truncated {
		body = body[:maxSize]
	}

	result := &ReplayResult{
		Status:     resp.StatusCode,
		ContentType: resp.Header.Get("Content-Type"),
		Truncated:  truncated,
	}
	if resp.StatusCode >= 400 {
		result.ReplayFailed = true
	}

	if isBinary(resp.Header.Get("Content-Type")) {
		result.Encoding = "base64"
		result.Body = base64.StdEncoding.EncodeToString(body)
	} else {
		result.Encoding = "text"
		result.Body = string(body)
	}
	return result, nil
}

// isBinary 判断 content-type 是否为二进制（响应体需 base64 编码返回）。
func isBinary(ct string) bool {
	ct = strings.ToLower(strings.SplitN(ct, ";", 2)[0])
	return strings.HasPrefix(ct, "image/") || strings.HasPrefix(ct, "font/") ||
		ct == "application/octet-stream" || strings.HasPrefix(ct, "video/")
}
