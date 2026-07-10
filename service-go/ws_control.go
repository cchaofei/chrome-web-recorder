package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"webrecorder/config"
	"webrecorder/store"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

type Command struct {
	ID      string          `json:"id"`
	Type    string          `json:"type"` // "navigate" | "evaluate"
	TabID   int             `json:"tabId"`
	Payload json.RawMessage `json:"payload"`
}

type Response struct {
	ID     string          `json:"id"`
	OK     bool            `json:"ok"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  string          `json:"error,omitempty"`
}

type ControlServer struct {
	mu          sync.Mutex
	conn        *websocket.Conn
	pendingCmds map[string]chan Response
}

func newControlServer() *ControlServer {
	return &ControlServer{pendingCmds: make(map[string]chan Response)}
}

// globalCS 是包级变量，http_receiver.go 的 /internal/* handler 用它发命令给扩展。
var globalCS *ControlServer

// RunWS 启动 WebSocket control server，阻塞直到出错。
func RunWS(st *store.Store, cfg config.Config) error {
	cs := newControlServer()

	mux := http.NewServeMux()
	mux.HandleFunc("/ws", cs.handleWS)
	// /internal/* 端点在 http_receiver 里注册，这里通过包级变量共享 cs
	globalCS = cs

	addr := fmt.Sprintf("127.0.0.1:%d", cfg.WSPort)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("ws listen %s: %w", addr, err)
	}
	log.Printf("WS control listening on %s", addr)
	return http.Serve(ln, mux)
}

func (cs *ControlServer) handleWS(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("ws upgrade: %v", err)
		return
	}
	cs.mu.Lock()
	cs.conn = conn
	cs.mu.Unlock()
	defer func() {
		cs.mu.Lock()
		cs.conn = nil
		cs.mu.Unlock()
		conn.Close()
	}()

	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			log.Printf("ws read: %v", err)
			return
		}
		var resp Response
		if err := json.Unmarshal(data, &resp); err != nil {
			continue
		}
		cs.mu.Lock()
		ch, ok := cs.pendingCmds[resp.ID]
		if ok {
			delete(cs.pendingCmds, resp.ID)
		}
		cs.mu.Unlock()
		if ok {
			ch <- resp
		}
	}
}

// SendCommand 同步发送命令，等回包或超时（30s）。
func (cs *ControlServer) SendCommand(cmdType string, tabID int, payload interface{}) (Response, error) {
	cs.mu.Lock()
	conn := cs.conn
	cs.mu.Unlock()

	if conn == nil {
		return Response{}, fmt.Errorf("extension not connected")
	}

	cmdID := "cmd_" + uuid.NewString()[:8]
	payloadBytes, _ := json.Marshal(payload)
	cmd := Command{ID: cmdID, Type: cmdType, TabID: tabID, Payload: payloadBytes}

	ch := make(chan Response, 1)
	cs.mu.Lock()
	cs.pendingCmds[cmdID] = ch
	cs.mu.Unlock()
	defer func() {
		cs.mu.Lock()
		delete(cs.pendingCmds, cmdID)
		cs.mu.Unlock()
	}()

	cs.mu.Lock()
	err := conn.WriteJSON(cmd)
	cs.mu.Unlock()
	if err != nil {
		return Response{}, fmt.Errorf("ws write: %w", err)
	}

	select {
	case resp := <-ch:
		return resp, nil
	case <-time.After(30 * time.Second):
		return Response{ID: cmdID, OK: false, Error: "timeout"}, nil
	}
}
