package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"webrecorder/config"
	"webrecorder/store"
)

func newTestStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func TestHandlePing(t *testing.T) {
	st := newTestStore(t)
	_ = config.Config{HTTPPort: 0, WSPort: 0, DBPath: ""}

	// 直接测 handler
	req := httptest.NewRequest("GET", "/ping", nil)
	w := httptest.NewRecorder()
	// 复用 handlePing
	handlePing(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d", w.Code)
	}
	if w.Body.String() != "pong" {
		t.Errorf("body = %q", w.Body.String())
	}
	_ = st // st 在框架测试中暂未使用，后续端点测试会用
}

func TestHandleSession_Create(t *testing.T) {
	st := newTestStore(t)
	mux := buildMux(st, config.Config{})

	body := `{"id":"sess_t1","name":"test","tab_scope":"current","started_at":"2026-07-10T14:00:00+08:00"}`
	req := httptest.NewRequest("POST", "/session", strings.NewReader(body))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != 200 {
		t.Errorf("status = %d, body=%s", w.Code, w.Body.String())
	}
	sess, _ := st.GetSession("sess_t1")
	if sess == nil || sess.Name != "test" {
		t.Errorf("session not saved: %+v", sess)
	}
}

func TestHandleSessionEnd(t *testing.T) {
	st := newTestStore(t)
	st.CreateSession(store.Session{ID: "sess_t2", Name: "n", TabScope: "current", StartedAt: "t"})

	mux := buildMux(st, config.Config{})
	body := `{"id":"sess_t2","ended_at":"2026-07-10T14:05:00+08:00"}`
	req := httptest.NewRequest("POST", "/session/end", strings.NewReader(body))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != 200 {
		t.Errorf("status = %d", w.Code)
	}
	sess, _ := st.GetSession("sess_t2")
	if sess.EndedAt != "2026-07-10T14:05:00+08:00" {
		t.Errorf("ended_at = %q", sess.EndedAt)
	}
}

func TestHandleRecord_Static(t *testing.T) {
	st := newTestStore(t)
	st.CreateSession(store.Session{ID: "s1", Name: "n", TabScope: "current", StartedAt: "t"})
	mux := buildMux(st, config.Config{})

	body := `{
		"session_id":"s1","tab_id":123,"method":"GET","url":"https://a.com/x.js",
		"request_headers":{"cookie":"c"},"status_code":200,
		"response_headers":{"content-type":"application/javascript"},
		"resource_type":"static","content_type":"application/javascript",
		"started_at":"t1","completed_at":"t2","duration_ms":50
	}`
	req := httptest.NewRequest("POST", "/record", strings.NewReader(body))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != 200 {
		t.Errorf("status = %d, body=%s", w.Code, w.Body.String())
	}
	// 静态资源无响应体；id 由 service-go 生成，这里只验证 ListRequests 结果
	list, _ := st.ListRequests("s1", store.ListReqFilters{Limit: 10})
	if len(list) != 1 || list[0].ResourceType != "static" || list[0].HasResponseBody {
		t.Errorf("record not saved correctly: %+v", list)
	}
}

func TestHandleRecord_DynamicWithBody(t *testing.T) {
	st := newTestStore(t)
	st.CreateSession(store.Session{ID: "s1", Name: "n", TabScope: "current", StartedAt: "t"})
	mux := buildMux(st, config.Config{})

	body := `{
		"session_id":"s1","method":"GET","url":"https://a.com/api",
		"request_headers":{},"status_code":200,
		"response_headers":{"content-type":"application/json"},
		"response_body":"eyJkIjoxfQ==","response_body_encoding":"base64",
		"resource_type":"dynamic","content_type":"application/json",
		"started_at":"t1","completed_at":"t2","duration_ms":100
	}`
	req := httptest.NewRequest("POST", "/record", strings.NewReader(body))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != 200 {
		t.Errorf("status = %d", w.Code)
	}
	list, _ := st.ListRequests("s1", store.ListReqFilters{Limit: 10})
	if len(list) != 1 || !list[0].HasResponseBody {
		t.Errorf("dynamic record missing body flag: %+v", list)
	}
	// 响应体写入 response_bodies 表
	var reqID = list[0].ID
	rb, err := st.GetResponseBody(reqID)
	if err != nil {
		t.Errorf("GetResponseBody: %v", err)
	}
	if string(rb.Body) != `{"d":1}` {
		t.Errorf("body decoded wrong: %q", string(rb.Body))
	}
}
