package replay

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"webrecorder/store"
)

func TestDo_StaticSuccess(t *testing.T) {
	// 起一个假 server 返回静态内容
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/javascript")
		w.Write([]byte("var x = 1;"))
	}))
	defer srv.Close()

	st, _ := store.Open(":memory:")
	defer st.Close()
	st.CreateSession(store.Session{ID: "s1", Name: "n", TabScope: "current", StartedAt: "t"})
	st.InsertRequest(store.Request{
		ID: "r1", SessionID: "s1", Method: "GET", URL: srv.URL + "/a.js",
		RequestHeaders: `{"user-agent":"test"}`, StartedAt: "t", ResourceType: "static",
	})

	result, err := Do(st, "r1", ReplayOpts{MaxSize: 1024, TimeoutSec: 5})
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	if result.Status != 200 || result.Body != "var x = 1;" || result.Encoding != "text" {
		t.Errorf("got %+v", result)
	}
}

func TestDo_DynamicReturnsError(t *testing.T) {
	st, _ := store.Open(":memory:")
	defer st.Close()
	st.CreateSession(store.Session{ID: "s1", Name: "n", TabScope: "current", StartedAt: "t"})
	st.InsertRequest(store.Request{ID: "r1", SessionID: "s1", Method: "GET", URL: "x", StartedAt: "t", ResourceType: "dynamic"})

	_, err := Do(st, "r1", ReplayOpts{})
	if err == nil {
		t.Errorf("expected error for dynamic")
	}
}

func TestDo_4xxReplayFailed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(401)
		w.Write([]byte("unauthorized"))
	}))
	defer srv.Close()

	st, _ := store.Open(":memory:")
	defer st.Close()
	st.CreateSession(store.Session{ID: "s1", Name: "n", TabScope: "current", StartedAt: "t"})
	st.InsertRequest(store.Request{ID: "r1", SessionID: "s1", Method: "GET", URL: srv.URL, RequestHeaders: `{}`, StartedAt: "t", ResourceType: "static"})

	result, err := Do(st, "r1", ReplayOpts{MaxSize: 1024, TimeoutSec: 5})
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if !result.ReplayFailed || result.Status != 401 {
		t.Errorf("expected replay_failed, got %+v", result)
	}
}

func TestDo_Truncation(t *testing.T) {
	big := make([]byte, 2048)
	for i := range big {
		big[i] = 'a'
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/javascript")
		w.Write(big)
	}))
	defer srv.Close()

	st, _ := store.Open(":memory:")
	defer st.Close()
	st.CreateSession(store.Session{ID: "s1", Name: "n", TabScope: "current", StartedAt: "t"})
	st.InsertRequest(store.Request{ID: "r1", SessionID: "s1", Method: "GET", URL: srv.URL, RequestHeaders: `{}`, StartedAt: "t", ResourceType: "static"})

	result, _ := Do(st, "r1", ReplayOpts{MaxSize: 1024, TimeoutSec: 5})
	if !result.Truncated || len(result.Body) > 1024 {
		t.Errorf("expected truncated, got len=%d truncated=%v", len(result.Body), result.Truncated)
	}
}
