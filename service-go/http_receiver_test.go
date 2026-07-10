package main

import (
	"net/http"
	"net/http/httptest"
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
