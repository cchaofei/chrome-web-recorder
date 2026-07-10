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
