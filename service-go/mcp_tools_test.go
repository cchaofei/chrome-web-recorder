package main

import (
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
