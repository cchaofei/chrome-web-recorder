package store

import (
	"testing"
)

func TestOpen_CreatesTables(t *testing.T) {
	s, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer s.Close()

	tables := []string{"sessions", "requests", "response_bodies"}
	for _, tbl := range tables {
		var name string
		err := s.db.QueryRow(
			"SELECT name FROM sqlite_master WHERE type='table' AND name=?", tbl,
		).Scan(&name)
		if err != nil {
			t.Errorf("table %s not created: %v", tbl, err)
		}
	}
}

func TestOpen_IsIdempotent(t *testing.T) {
	// 同一个内存库 Open 两次（模拟重启）不应报错
	// 注：:memory: 每次是新库，这里测的是 schema IF NOT EXISTS 幂等
	s1, _ := Open(":memory:")
	defer s1.Close()
	if _, err := s1.db.Exec(schema); err != nil {
		t.Errorf("re-run schema failed: %v", err)
	}
}

func TestParseURL(t *testing.T) {
	host, path, query := ParseURL("https://api.example.com/users?id=1&name=foo")
	if host != "api.example.com" {
		t.Errorf("host = %q, want api.example.com", host)
	}
	if path != "/users" {
		t.Errorf("path = %q, want /users", path)
	}
	if query != "id=1&name=foo" {
		t.Errorf("query = %q, want id=1&name=foo", query)
	}
}

func TestParseURL_NoQuery(t *testing.T) {
	host, path, query := ParseURL("https://api.example.com/users")
	if host != "api.example.com" || path != "/users" || query != "" {
		t.Errorf("got %q/%q/%q", host, path, query)
	}
}

func TestCreateAndEndSession(t *testing.T) {
	s, _ := Open(":memory:")
	defer s.Close()

	sess := Session{
		ID: "sess_test1", Name: "登录流程", TabScope: "current",
		StartedAt: "2026-07-10T14:30:00+08:00",
	}
	if err := s.CreateSession(sess); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	got, err := s.GetSession("sess_test1")
	if err != nil {
		t.Fatalf("GetSession: %v", err)
	}
	if got.Name != "登录流程" || got.RequestCount != 0 {
		t.Errorf("got %+v", got)
	}

	if err := s.EndSession("sess_test1", "2026-07-10T14:35:00+08:00"); err != nil {
		t.Fatalf("EndSession: %v", err)
	}
	got, _ = s.GetSession("sess_test1")
	if got.EndedAt != "2026-07-10T14:35:00+08:00" {
		t.Errorf("EndedAt = %q", got.EndedAt)
	}
}

func TestListSessions_ExcludeActiveByDefault(t *testing.T) {
	s, _ := Open(":memory:")
	defer s.Close()

	s.CreateSession(Session{ID: "s1", Name: "n1", TabScope: "current", StartedAt: "2026-07-10T10:00:00+08:00", EndedAt: "2026-07-10T10:05:00+08:00"})
	s.CreateSession(Session{ID: "s2", Name: "n2", TabScope: "current", StartedAt: "2026-07-10T11:00:00+08:00", EndedAt: ""}) // 进行中

	// 默认排除进行中
	got, _ := s.ListSessions(10, false)
	if len(got) != 1 || got[0].ID != "s1" {
		t.Errorf("ListSessions(exclude active) = %+v", got)
	}

	// include active=true 返回全部
	got, _ = s.ListSessions(10, true)
	if len(got) != 2 {
		t.Errorf("ListSessions(include active) = %+v", got)
	}
}

func TestInsertAndGetRequest(t *testing.T) {
	s, _ := Open(":memory:")
	defer s.Close()
	s.CreateSession(Session{ID: "s1", Name: "n", TabScope: "current", StartedAt: "t"})

	r := Request{
		ID: "r1", SessionID: "s1", TabID: 123, Method: "GET",
		URL: "https://api.example.com/users?id=1",
		URLHost: "api.example.com", URLPath: "/users", URLQuery: "id=1",
		RequestHeaders: `{"cookie":"x"}`, StatusCode: 200,
		ResponseHeaders: `{"content-type":"application/json"}`,
		HasResponseBody: true, ResourceType: "dynamic",
		ContentType: "application/json", StartedAt: "t1", CompletedAt: "t2", DurationMs: 100,
	}
	if err := s.InsertRequest(r); err != nil {
		t.Fatalf("InsertRequest: %v", err)
	}

	got, err := s.GetRequest("r1")
	if err != nil {
		t.Fatalf("GetRequest: %v", err)
	}
	if got.Method != "GET" || got.URLHost != "api.example.com" || !got.HasResponseBody {
		t.Errorf("got %+v", got)
	}
}

func TestInsertAndGetResponseBody(t *testing.T) {
	s, _ := Open(":memory:")
	defer s.Close()
	s.CreateSession(Session{ID: "s1", Name: "n", TabScope: "current", StartedAt: "t"})
	s.InsertRequest(Request{ID: "r1", SessionID: "s1", Method: "GET", URL: "x", StartedAt: "t"})

	rb := ResponseBody{
		RequestID: "r1", Body: []byte(`{"k":"v"}`), Encoding: "utf8", Size: 9, Truncated: false,
	}
	if err := s.InsertResponseBody(rb); err != nil {
		t.Fatalf("InsertResponseBody: %v", err)
	}

	got, err := s.GetResponseBody("r1")
	if err != nil {
		t.Fatalf("GetResponseBody: %v", err)
	}
	if string(got.Body) != `{"k":"v"}` || got.Encoding != "utf8" {
		t.Errorf("got %+v", got)
	}
}

func TestListRequests_Filters(t *testing.T) {
	s, _ := Open(":memory:")
	defer s.Close()
	s.CreateSession(Session{ID: "s1", Name: "n", TabScope: "current", StartedAt: "t"})
	s.InsertRequest(Request{ID: "r1", SessionID: "s1", Method: "GET", URL: "https://a.com/x", URLHost: "a.com", ResourceType: "static", StartedAt: "t1"})
	s.InsertRequest(Request{ID: "r2", SessionID: "s1", Method: "POST", URL: "https://a.com/api", URLHost: "a.com", ResourceType: "dynamic", StartedAt: "t2"})

	// 按 resource_type 过滤
	got, _ := s.ListRequests("s1", ListReqFilters{ResourceType: "static", Limit: 10})
	if len(got) != 1 || got[0].ID != "r1" {
		t.Errorf("filter static = %+v", got)
	}

	// 按 method 过滤
	got, _ = s.ListRequests("s1", ListReqFilters{Method: "POST", Limit: 10})
	if len(got) != 1 || got[0].ID != "r2" {
		t.Errorf("filter POST = %+v", got)
	}

	// 按 url_contains 过滤
	got, _ = s.ListRequests("s1", ListReqFilters{URLContains: "api", Limit: 10})
	if len(got) != 1 || got[0].ID != "r2" {
		t.Errorf("filter api = %+v", got)
	}
}

func TestSearchRequests(t *testing.T) {
	s, _ := Open(":memory:")
	defer s.Close()
	s.CreateSession(Session{ID: "s1", Name: "n", TabScope: "current", StartedAt: "t"})
	s.InsertRequest(Request{ID: "r1", SessionID: "s1", Method: "GET", URL: "https://a.com/search?q=foo", StartedAt: "t1", RequestHeaders: `{"authorization":"Bearer abc"}`})

	got, _ := s.SearchRequests("s1", "foo", 10)
	if len(got) != 1 || got[0].ID != "r1" {
		t.Errorf("search url = %+v", got)
	}

	got, _ = s.SearchRequests("s1", "Bearer", 10)
	if len(got) != 1 {
		t.Errorf("search header = %+v", got)
	}
}
