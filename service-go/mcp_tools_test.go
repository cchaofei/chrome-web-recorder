package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"webrecorder/store"
)

func TestListSessions_DefaultLimit(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	// 插 3 个已结束 session
	endedSessions := []struct {
		id        string
		startedAt string
		endedAt   string
	}{
		{"s1", "2026-07-10T00:00:00+08:00", "2026-07-10T00:05:00+08:00"},
		{"s2", "2026-07-10T01:00:00+08:00", "2026-07-10T01:05:00+08:00"},
		{"s3", "2026-07-10T02:00:00+08:00", "2026-07-10T02:05:00+08:00"},
	}
	for _, s := range endedSessions {
		if err := st.CreateSession(store.Session{
			ID: s.id, Name: "n", TabScope: "current",
			StartedAt: s.startedAt, EndedAt: s.endedAt,
		}); err != nil {
			t.Fatalf("CreateSession %s: %v", s.id, err)
		}
	}
	// 1 个进行中（ended_at 为空）
	if err := st.CreateSession(store.Session{
		ID: "s4", Name: "active", TabScope: "current", StartedAt: "2026-07-10T03:00:00+08:00",
	}); err != nil {
		t.Fatalf("CreateSession s4: %v", err)
	}

	// 默认 exclude active
	got, err := ListSessions(st, ListSessionsArgs{Limit: 10, IncludeActive: false})
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	if len(got) != 3 {
		t.Errorf("got %d sessions, want 3 (active excluded)", len(got))
	}

	// include active
	got, _ = ListSessions(st, ListSessionsArgs{Limit: 10, IncludeActive: true})
	if len(got) != 4 {
		t.Errorf("got %d, want 4 (active included)", len(got))
	}
}

func TestListSessions_LimitClamped(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	// limit=0 应被 clamp 到 50；空 store 返回 0
	got, err := ListSessions(st, ListSessionsArgs{Limit: 0})
	if err != nil {
		t.Errorf("ListSessions on empty store: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("empty store should return 0, got %+v", got)
	}
}

func TestListRequests_FiltersViaTool(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	if err := st.CreateSession(store.Session{ID: "s1", Name: "n", TabScope: "current", StartedAt: "t"}); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if err := st.InsertRequest(store.Request{ID: "r1", SessionID: "s1", Method: "GET", URL: "https://a.com/x", StartedAt: "t1", ResourceType: "static"}); err != nil {
		t.Fatalf("InsertRequest r1: %v", err)
	}
	if err := st.InsertRequest(store.Request{ID: "r2", SessionID: "s1", Method: "POST", URL: "https://a.com/api", StartedAt: "t2", ResourceType: "dynamic"}); err != nil {
		t.Fatalf("InsertRequest r2: %v", err)
	}

	got, err := ListRequests(st, ListRequestsArgs{SessionID: "s1", ResourceType: "static", Limit: 10})
	if err != nil {
		t.Fatalf("ListRequests: %v", err)
	}
	if len(got) != 1 || got[0].ID != "r1" {
		t.Errorf("filter static = %+v, want [r1]", got)
	}
}

func TestGetRequest_NotFound(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	_, err = GetRequest(st, GetRequestArgs{RequestID: "nope"})
	if err == nil {
		t.Errorf("expected error for not found, got nil")
	}
}

func TestGetResponseBody_StaticReturnsError(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	if err := st.CreateSession(store.Session{ID: "s1", Name: "n", TabScope: "current", StartedAt: "t"}); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if err := st.InsertRequest(store.Request{ID: "r1", SessionID: "s1", Method: "GET", URL: "x", StartedAt: "t", ResourceType: "static"}); err != nil {
		t.Fatalf("InsertRequest: %v", err)
	}

	_, err = GetResponseBody(st, GetResponseBodyArgs{RequestID: "r1"})
	if err != ErrStaticNoBody {
		t.Errorf("expected ErrStaticNoBody, got %v", err)
	}
}

func TestGetResponseBody_DynamicReturnsBody(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	if err := st.CreateSession(store.Session{ID: "s1", Name: "n", TabScope: "current", StartedAt: "t"}); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if err := st.InsertRequest(store.Request{ID: "r1", SessionID: "s1", Method: "GET", URL: "x", StartedAt: "t", ResourceType: "dynamic", ContentType: "application/json"}); err != nil {
		t.Fatalf("InsertRequest: %v", err)
	}
	if err := st.InsertResponseBody(store.ResponseBody{RequestID: "r1", Body: []byte(`{"k":1}`), Encoding: "utf8", Size: 7}); err != nil {
		t.Fatalf("InsertResponseBody: %v", err)
	}

	got, err := GetResponseBody(st, GetResponseBodyArgs{RequestID: "r1"})
	if err != nil {
		t.Fatalf("GetResponseBody: %v", err)
	}
	if got.Body != `{"k":1}` || got.Encoding != "text" {
		t.Errorf("got %+v, want body={\"k\":1} encoding=text", got)
	}
}

func TestSearchRequestsViaTool(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	if err := st.CreateSession(store.Session{ID: "s1", Name: "n", TabScope: "current", StartedAt: "t"}); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if err := st.InsertRequest(store.Request{ID: "r1", SessionID: "s1", Method: "GET", URL: "https://a.com/foo", StartedAt: "t1"}); err != nil {
		t.Fatalf("InsertRequest: %v", err)
	}

	got, err := SearchRequests(st, SearchRequestsArgs{SessionID: "s1", Query: "foo", Limit: 10})
	if err != nil {
		t.Fatalf("SearchRequests: %v", err)
	}
	if len(got) != 1 || got[0].ID != "r1" {
		t.Errorf("search = %+v, want [r1]", got)
	}
}

// TestReplayStatic_DynamicReturnsError 验证 dynamic 资源调 replay_static 时
// error 从 replay.Do 透传到工具层（引导 LLM 改用 get_response_body）。
func TestReplayStatic_DynamicReturnsError(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	if err := st.CreateSession(store.Session{ID: "s1", Name: "n", TabScope: "current", StartedAt: "t"}); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if err := st.InsertRequest(store.Request{ID: "r1", SessionID: "s1", Method: "GET", URL: "x", StartedAt: "t", ResourceType: "dynamic"}); err != nil {
		t.Fatalf("InsertRequest: %v", err)
	}

	_, err = ReplayStatic(st, ReplayStaticArgs{RequestID: "r1"})
	if err == nil {
		t.Errorf("expected error for dynamic resource, got nil")
	}
}

// TestReplayStatic_NotFound 验证 request 不存在时返回 error。
func TestReplayStatic_NotFound(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	_, err = ReplayStatic(st, ReplayStaticArgs{RequestID: "nope"})
	if err == nil {
		t.Errorf("expected error for not found, got nil")
	}
}

// portFromURL 从 httptest server URL（如 http://127.0.0.1:54321）提取端口。
func portFromURL(rawURL string) int {
	u, _ := url.Parse(rawURL)
	n, _ := strconv.Atoi(u.Port())
	return n
}

// TestNavigate_ReceiverDown 验证常驻进程没起时返回 OK=false + "receiver not running" 错误。
// 用端口 1（没人监听）模拟 receiver 没起。
func TestNavigate_ReceiverDown(t *testing.T) {
	result, err := Navigate(1, NavigateArgs{URL: "https://x.com"})
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if result.OK {
		t.Errorf("expected ok=false when receiver down")
	}
	if !strings.Contains(result.Error, "receiver not running") {
		t.Errorf("error = %q", result.Error)
	}
}

// TestNavigate_Success 验证常驻进程返回成功 WS 回包时，Navigate 解析出 finalUrl/title。
func TestNavigate_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 验证 body 含 url
		body, _ := io.ReadAll(r.Body)
		if !bytes.Contains(body, []byte("https://example.com")) {
			t.Errorf("navigate body missing url: %s", body)
		}
		// 模拟 WS 回包（ws_control.Response 结构）
		json.NewEncoder(w).Encode(map[string]interface{}{
			"id": "cmd_x", "ok": true,
			"result": map[string]string{"finalUrl": "https://example.com/", "title": "Example"},
		})
	}))
	defer srv.Close()

	port := portFromURL(srv.URL)
	result, err := Navigate(port, NavigateArgs{URL: "https://example.com"})
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if !result.OK || result.Title != "Example" {
		t.Errorf("got %+v", result)
	}
	if result.FinalURL != "https://example.com/" {
		t.Errorf("final_url = %q, want https://example.com/", result.FinalURL)
	}
}

// TestNavigate_WSError 验证常驻进程返回 ok=false（扩展没连 / WS 超时）时透传 error。
func TestNavigate_WSError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]interface{}{
			"id": "cmd_x", "ok": false, "error": "extension not connected",
		})
	}))
	defer srv.Close()

	port := portFromURL(srv.URL)
	result, err := Navigate(port, NavigateArgs{URL: "https://example.com"})
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if result.OK {
		t.Errorf("expected ok=false")
	}
	if result.Error != "extension not connected" {
		t.Errorf("error = %q, want \"extension not connected\"", result.Error)
	}
}

// TestEvaluate_Success 验证常驻进程返回成功 WS 回包时，Evaluate 返回原始 result。
func TestEvaluate_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 验证 timeout 默认值（不传 timeout 时应填 10）
		body, _ := io.ReadAll(r.Body)
		if !bytes.Contains(body, []byte(`"timeout":10`)) {
			t.Errorf("evaluate body missing default timeout=10: %s", body)
		}
		json.NewEncoder(w).Encode(map[string]interface{}{
			"id": "cmd_x", "ok": true,
			"result": "Hello World",
		})
	}))
	defer srv.Close()

	port := portFromURL(srv.URL)
	result, err := Evaluate(port, EvaluateArgs{Script: "document.title"})
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if !result.OK {
		t.Errorf("expected ok, got %+v", result)
	}
	if string(result.Result) != `"Hello World"` {
		t.Errorf("result = %s, want \"Hello World\"", string(result.Result))
	}
}

// TestEvaluate_DefaultTimeout 验证 timeout<=0 时 clamp 到 10。
func TestEvaluate_DefaultTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if !bytes.Contains(body, []byte(`"timeout":10`)) {
			t.Errorf("evaluate body missing default timeout=10: %s", body)
		}
		json.NewEncoder(w).Encode(map[string]interface{}{
			"id": "cmd_x", "ok": true, "result": "ok",
		})
	}))
	defer srv.Close()

	port := portFromURL(srv.URL)
	// timeout=0 应被 clamp 到 10
	result, err := Evaluate(port, EvaluateArgs{Script: "1+1", Timeout: 0})
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if !result.OK {
		t.Errorf("expected ok, got %+v", result)
	}
}

// TestEvaluate_ReceiverDown 验证常驻进程没起时返回 OK=false + "receiver not running"。
func TestEvaluate_ReceiverDown(t *testing.T) {
	result, err := Evaluate(1, EvaluateArgs{Script: "1+1"})
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if result.OK {
		t.Errorf("expected ok=false when receiver down")
	}
	if !strings.Contains(result.Error, "receiver not running") {
		t.Errorf("error = %q", result.Error)
	}
}

// TestNavigate_ReceiverHTTPError 验证常驻进程用 http.Error 返回 non-200 + 纯文本时
// （如扩展没连、globalCS nil 触发 503），Navigate 把状态码和纯文本透传到 Error
// 而不是因 json.Decode 失败返回空 Error。
func TestNavigate_ReceiverHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "extension not connected", http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	port := portFromURL(srv.URL)
	result, err := Navigate(port, NavigateArgs{URL: "https://example.com"})
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if result.OK {
		t.Errorf("expected ok=false on 503")
	}
	if !strings.Contains(result.Error, "receiver error") {
		t.Errorf("error = %q, want contains \"receiver error\"", result.Error)
	}
	if !strings.Contains(result.Error, "503") {
		t.Errorf("error = %q, want contains status code 503", result.Error)
	}
	if !strings.Contains(result.Error, "extension not connected") {
		t.Errorf("error = %q, want contains receiver body text", result.Error)
	}
}

// TestEvaluate_ReceiverHTTPError 验证常驻进程用 http.Error 返回 non-200 + 纯文本时，
// Evaluate 把状态码和纯文本透传到 Error。
func TestEvaluate_ReceiverHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "extension not connected", http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	port := portFromURL(srv.URL)
	result, err := Evaluate(port, EvaluateArgs{Script: "1+1"})
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if result.OK {
		t.Errorf("expected ok=false on 503")
	}
	if !strings.Contains(result.Error, "receiver error") {
		t.Errorf("error = %q, want contains \"receiver error\"", result.Error)
	}
	if !strings.Contains(result.Error, "503") {
		t.Errorf("error = %q, want contains status code 503", result.Error)
	}
	if !strings.Contains(result.Error, "extension not connected") {
		t.Errorf("error = %q, want contains receiver body text", result.Error)
	}
}
