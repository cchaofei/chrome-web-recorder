package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net/http"

	"github.com/google/uuid"

	"webrecorder/config"
	"webrecorder/store"
)

func Run(st *store.Store, cfg config.Config) error {
	mux := buildMux(st, cfg)
	addr := fmt.Sprintf("127.0.0.1:%d", cfg.HTTPPort)
	log.Printf("HTTP receiver listening on %s", addr)
	return http.ListenAndServe(addr, mux)
}

// buildMux 抽出便于测试：可直接构造 mux 跑 httptest，无需起真实端口。
func buildMux(st *store.Store, cfg config.Config) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/ping", handlePing)
	mux.HandleFunc("/config", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]int{
			"http_port": cfg.HTTPPort,
			"ws_port":   cfg.WSPort,
		})
	})
	mux.HandleFunc("/session", func(w http.ResponseWriter, r *http.Request) {
		handleSession(w, r, st)
	})
	mux.HandleFunc("/session/end", func(w http.ResponseWriter, r *http.Request) {
		handleSessionEnd(w, r, st)
	})
	mux.HandleFunc("/record", func(w http.ResponseWriter, r *http.Request) {
		handleRecord(w, r, st)
	})
	mux.HandleFunc("/internal/navigate", func(w http.ResponseWriter, r *http.Request) {
		handleInternalNavigate(w, r)
	})
	mux.HandleFunc("/internal/evaluate", func(w http.ResponseWriter, r *http.Request) {
		handleInternalEvaluate(w, r)
	})
	return mux
}

// handleInternalNavigate 接收 MCP 进程的 navigate 请求，通过 WS 转给扩展。
func handleInternalNavigate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		URL   string `json:"url"`
		TabID int    `json:"tabId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if globalCS == nil {
		http.Error(w, "control server not ready", http.StatusServiceUnavailable)
		return
	}
	resp, err := globalCS.SendCommand("navigate", req.TabID, map[string]string{"url": req.URL})
	if err != nil {
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	}
	json.NewEncoder(w).Encode(resp)
}

// handleInternalEvaluate 接收 MCP 进程的 evaluate 请求，通过 WS 转给扩展。
func handleInternalEvaluate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Script  string `json:"script"`
		TabID   int    `json:"tabId"`
		Timeout int    `json:"timeout"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if globalCS == nil {
		http.Error(w, "control server not ready", http.StatusServiceUnavailable)
		return
	}
	resp, err := globalCS.SendCommand("evaluate", req.TabID, map[string]interface{}{
		"script":  req.Script,
		"timeout": req.Timeout,
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	}
	json.NewEncoder(w).Encode(resp)
}

func handlePing(w http.ResponseWriter, r *http.Request) {
	w.Write([]byte("pong"))
}

func handleSession(w http.ResponseWriter, r *http.Request, st *store.Store) {
	var req struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		TabScope  string `json:"tab_scope"`
		StartedAt string `json:"started_at"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := st.CreateSession(store.Session{
		ID: req.ID, Name: req.Name, TabScope: req.TabScope, StartedAt: req.StartedAt,
	}); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func handleSessionEnd(w http.ResponseWriter, r *http.Request, st *store.Store) {
	var req struct {
		ID      string `json:"id"`
		EndedAt string `json:"ended_at"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := st.EndSession(req.ID, req.EndedAt); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	st.UpdateSessionRequestCount(req.ID)
	w.WriteHeader(http.StatusOK)
}

// handleRecord 接收扩展上报的单条请求记录。
// - 生成 req_id（uuid 前 8 位）
// - request body / response body 按 encoding 解码（base64 或 raw）
// - 动态资源 response body 写 response_bodies 表，超 10MB 截断
// - 静态资源不写 response_bodies 表
func handleRecord(w http.ResponseWriter, r *http.Request, st *store.Store) {
	var req struct {
		SessionID             string            `json:"session_id"`
		TabID                 int               `json:"tab_id"`
		Method                string            `json:"method"`
		URL                   string            `json:"url"`
		RequestHeaders        map[string]string `json:"request_headers"`
		RequestBody           string            `json:"request_body"`
		RequestBodyEncoding   string            `json:"request_body_encoding"`
		StatusCode            int               `json:"status_code"`
		ResponseHeaders       map[string]string `json:"response_headers"`
		ResponseBody          string            `json:"response_body"`
		ResponseBodyEncoding  string            `json:"response_body_encoding"`
		ResponseBodyTruncated bool              `json:"response_body_truncated"`
		ResourceType          string            `json:"resource_type"`
		ContentType           string            `json:"content_type"`
		StartedAt             string            `json:"started_at"`
		CompletedAt           string            `json:"completed_at"`
		DurationMs            int               `json:"duration_ms"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	// 生成 request id
	reqID := "req_" + uuid.NewString()[:8]

	// 序列化 headers 为 JSON string
	reqHeadersJSON, _ := json.Marshal(req.RequestHeaders)
	respHeadersJSON, _ := json.Marshal(req.ResponseHeaders)

	// URL 预解析
	host, path, query := store.ParseURL(req.URL)

	// 请求体解码
	var reqBody []byte
	if req.RequestBody != "" {
		if req.RequestBodyEncoding == "base64" {
			reqBody, _ = base64.StdEncoding.DecodeString(req.RequestBody)
		} else {
			reqBody = []byte(req.RequestBody)
		}
	}

	rec := store.Request{
		ID: reqID, SessionID: req.SessionID, TabID: req.TabID,
		Method: req.Method, URL: req.URL, URLHost: host, URLPath: path, URLQuery: query,
		RequestHeaders: string(reqHeadersJSON), RequestBody: reqBody,
		RequestBodyEncoding: req.RequestBodyEncoding,
		StatusCode: req.StatusCode, ResponseHeaders: string(respHeadersJSON),
		ResourceType: req.ResourceType, ContentType: req.ContentType,
		StartedAt: req.StartedAt, CompletedAt: req.CompletedAt, DurationMs: req.DurationMs,
	}

	// 动态资源有响应体
	if req.ResourceType == "dynamic" && req.ResponseBody != "" {
		rec.HasResponseBody = true
		var bodyBytes []byte
		if req.ResponseBodyEncoding == "base64" {
			bodyBytes, _ = base64.StdEncoding.DecodeString(req.ResponseBody)
		} else {
			bodyBytes = []byte(req.ResponseBody)
		}
		// 10MB 上限
		truncated := false
		const maxBodySize = 10 * 1024 * 1024
		if len(bodyBytes) > maxBodySize {
			bodyBytes = bodyBytes[:maxBodySize]
			truncated = true
		}
		if err := st.InsertRequest(rec); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if err := st.InsertResponseBody(store.ResponseBody{
			RequestID: reqID, Body: bodyBytes, Encoding: req.ResponseBodyEncoding,
			Size: len(bodyBytes), Truncated: truncated,
		}); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	} else {
		if err := st.InsertRequest(rec); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}

	w.WriteHeader(http.StatusOK)
}
