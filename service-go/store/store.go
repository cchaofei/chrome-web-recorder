package store

import (
	"database/sql"
	"fmt"
	"net/url"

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

// ParseURL 把完整 URL 拆成 host / path / query，解析失败返回三个空串。
func ParseURL(rawURL string) (host, path, query string) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", "", ""
	}
	return u.Host, u.Path, u.RawQuery
}

func (s *Store) CreateSession(sess Session) error {
	_, err := s.db.Exec(
		`INSERT INTO sessions (id, name, tab_scope, started_at, ended_at, request_count) VALUES (?,?,?,?,?,0)`,
		sess.ID, sess.Name, sess.TabScope, sess.StartedAt, sess.EndedAt,
	)
	return err
}

func (s *Store) EndSession(id, endedAt string) error {
	_, err := s.db.Exec(`UPDATE sessions SET ended_at=? WHERE id=?`, endedAt, id)
	return err
}

func (s *Store) GetSession(id string) (*Session, error) {
	var sess Session
	var endedAt sql.NullString
	err := s.db.QueryRow(
		`SELECT id, name, tab_scope, started_at, ended_at, request_count FROM sessions WHERE id=?`, id,
	).Scan(&sess.ID, &sess.Name, &sess.TabScope, &sess.StartedAt, &endedAt, &sess.RequestCount)
	if err != nil {
		return nil, err
	}
	sess.EndedAt = endedAt.String
	return &sess, nil
}

func (s *Store) ListSessions(limit int, includeActive bool) ([]Session, error) {
	q := `SELECT id, name, tab_scope, started_at, ended_at, request_count FROM sessions`
	if !includeActive {
		// CreateSession 在 EndedAt 为空时存的是空串而非 NULL，两种都要排除
		q += ` WHERE ended_at IS NOT NULL AND ended_at != ''`
	}
	q += ` ORDER BY started_at DESC LIMIT ?`
	rows, err := s.db.Query(q, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Session
	for rows.Next() {
		var sess Session
		var endedAt sql.NullString
		if err := rows.Scan(&sess.ID, &sess.Name, &sess.TabScope, &sess.StartedAt, &endedAt, &sess.RequestCount); err != nil {
			return nil, err
		}
		sess.EndedAt = endedAt.String
		out = append(out, sess)
	}
	return out, nil
}

func (s *Store) UpdateSessionRequestCount(sessionID string) error {
	_, err := s.db.Exec(
		`UPDATE sessions SET request_count=(SELECT COUNT(*) FROM requests WHERE session_id=?) WHERE id=?`,
		sessionID, sessionID,
	)
	return err
}

func (s *Store) InsertRequest(r Request) error {
	var tabID interface{}
	if r.TabID != 0 {
		tabID = r.TabID
	}
	_, err := s.db.Exec(
		`INSERT INTO requests (id, session_id, tab_id, method, url, url_host, url_path, url_query,
			request_headers, request_body, request_body_encoding, status_code, response_headers,
			has_response_body, resource_type, content_type, started_at, completed_at, duration_ms)
		 VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		r.ID, r.SessionID, tabID, r.Method, r.URL, r.URLHost, r.URLPath, r.URLQuery,
		r.RequestHeaders, r.RequestBody, r.RequestBodyEncoding, r.StatusCode, r.ResponseHeaders,
		r.HasResponseBody, r.ResourceType, r.ContentType, r.StartedAt, r.CompletedAt, r.DurationMs,
	)
	return err
}

func (s *Store) GetRequest(id string) (*Request, error) {
	var r Request
	var tabID sql.NullInt64
	var reqBodyEnc, respHeaders, completedAt sql.NullString
	err := s.db.QueryRow(
		`SELECT id, session_id, tab_id, method, url, url_host, url_path, url_query,
		 request_headers, request_body, request_body_encoding, status_code, response_headers,
		 has_response_body, resource_type, content_type, started_at, completed_at, duration_ms
		 FROM requests WHERE id=?`, id,
	).Scan(&r.ID, &r.SessionID, &tabID, &r.Method, &r.URL, &r.URLHost, &r.URLPath, &r.URLQuery,
		&r.RequestHeaders, &r.RequestBody, &reqBodyEnc, &r.StatusCode, &respHeaders,
		&r.HasResponseBody, &r.ResourceType, &r.ContentType, &r.StartedAt, &completedAt, &r.DurationMs)
	if err != nil {
		return nil, err
	}
	if tabID.Valid {
		r.TabID = int(tabID.Int64)
	}
	r.RequestBodyEncoding = reqBodyEnc.String
	r.ResponseHeaders = respHeaders.String
	r.CompletedAt = completedAt.String
	return &r, nil
}

func (s *Store) ListRequests(sessionID string, f ListReqFilters) ([]Request, error) {
	q := `SELECT id, session_id, tab_id, method, url, url_host, url_path, url_query,
		request_headers, request_body, request_body_encoding, status_code, response_headers,
		has_response_body, resource_type, content_type, started_at, completed_at, duration_ms
		FROM requests WHERE session_id=?`
	args := []interface{}{sessionID}
	if f.URLContains != "" {
		q += ` AND url LIKE ?`
		args = append(args, "%"+f.URLContains+"%")
	}
	if f.Method != "" {
		q += ` AND method=?`
		args = append(args, f.Method)
	}
	if f.ResourceType != "" {
		q += ` AND resource_type=?`
		args = append(args, f.ResourceType)
	}
	q += ` ORDER BY started_at ASC LIMIT ?`
	args = append(args, f.Limit)
	return scanRequests(s.db.Query(q, args...))
}

func (s *Store) InsertResponseBody(rb ResponseBody) error {
	_, err := s.db.Exec(
		`INSERT OR REPLACE INTO response_bodies (request_id, body, encoding, size, truncated) VALUES (?,?,?,?,?)`,
		rb.RequestID, rb.Body, rb.Encoding, rb.Size, rb.Truncated,
	)
	return err
}

func (s *Store) GetResponseBody(requestID string) (*ResponseBody, error) {
	var rb ResponseBody
	err := s.db.QueryRow(
		`SELECT request_id, body, encoding, size, truncated FROM response_bodies WHERE request_id=?`, requestID,
	).Scan(&rb.RequestID, &rb.Body, &rb.Encoding, &rb.Size, &rb.Truncated)
	if err != nil {
		return nil, err
	}
	return &rb, nil
}

func (s *Store) SearchRequests(sessionID, query string, limit int) ([]Request, error) {
	q := `SELECT id, session_id, tab_id, method, url, url_host, url_path, url_query,
		request_headers, request_body, request_body_encoding, status_code, response_headers,
		has_response_body, resource_type, content_type, started_at, completed_at, duration_ms
		FROM requests WHERE session_id=? AND (url LIKE ? OR request_headers LIKE ? OR CAST(request_body AS TEXT) LIKE ?)
		ORDER BY started_at ASC LIMIT ?`
	pat := "%" + query + "%"
	return scanRequests(s.db.Query(q, sessionID, pat, pat, pat, limit))
}

// scanRequests 公共行扫描，ListRequests 和 SearchRequests 复用
func scanRequests(rows *sql.Rows, err error) ([]Request, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Request
	for rows.Next() {
		var r Request
		var tabID sql.NullInt64
		var reqBodyEnc, respHeaders, completedAt sql.NullString
		if err := rows.Scan(&r.ID, &r.SessionID, &tabID, &r.Method, &r.URL, &r.URLHost, &r.URLPath, &r.URLQuery,
			&r.RequestHeaders, &r.RequestBody, &reqBodyEnc, &r.StatusCode, &respHeaders,
			&r.HasResponseBody, &r.ResourceType, &r.ContentType, &r.StartedAt, &completedAt, &r.DurationMs); err != nil {
			return nil, err
		}
		if tabID.Valid {
			r.TabID = int(tabID.Int64)
		}
		r.RequestBodyEncoding = reqBodyEnc.String
		r.ResponseHeaders = respHeaders.String
		r.CompletedAt = completedAt.String
		out = append(out, r)
	}
	return out, nil
}
