package store

import (
	"database/sql"
	"fmt"

	_ "modernc.org/sqlite"
)

type Store struct {
	db *sql.DB
}

const schema = `
CREATE TABLE IF NOT EXISTS sessions (
  id            TEXT PRIMARY KEY,
  name          TEXT NOT NULL,
  tab_scope     TEXT NOT NULL,
  started_at    TEXT NOT NULL,
  ended_at      TEXT,
  request_count INTEGER DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_sessions_started ON sessions(started_at DESC);

CREATE TABLE IF NOT EXISTS requests (
  id                TEXT PRIMARY KEY,
  session_id        TEXT NOT NULL,
  tab_id            INTEGER,
  method            TEXT NOT NULL,
  url               TEXT NOT NULL,
  url_host          TEXT,
  url_path          TEXT,
  url_query         TEXT,
  request_headers   TEXT,
  request_body      BLOB,
  request_body_encoding TEXT,
  status_code       INTEGER,
  response_headers  TEXT,
  has_response_body INTEGER DEFAULT 0,
  resource_type     TEXT,
  content_type      TEXT,
  started_at        TEXT NOT NULL,
  completed_at      TEXT,
  duration_ms       INTEGER,
  FOREIGN KEY (session_id) REFERENCES sessions(id)
);
CREATE INDEX IF NOT EXISTS idx_requests_session ON requests(session_id);
CREATE INDEX IF NOT EXISTS idx_requests_session_type ON requests(session_id, resource_type);
CREATE INDEX IF NOT EXISTS idx_requests_url_host ON requests(url_host);

CREATE TABLE IF NOT EXISTS response_bodies (
  request_id TEXT PRIMARY KEY,
  body       BLOB,
  encoding   TEXT,
  size       INTEGER,
  truncated  INTEGER DEFAULT 0,
  FOREIGN KEY (request_id) REFERENCES requests(id) ON DELETE CASCADE
);
`

func Open(path string) (*Store, error) {
	// 用查询参数开启 WAL 和外键
	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)&_pragma=busy_timeout(5000)", path)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("create schema: %w", err)
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

// DB 暴露给同包其他文件用（HTTP receiver、MCP tools 等）
func (s *Store) DB() *sql.DB {
	return s.db
}
