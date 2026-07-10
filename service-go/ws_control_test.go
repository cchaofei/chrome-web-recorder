package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestSendCommand_NotConnected(t *testing.T) {
	cs := newControlServer()
	// 没有连接时 SendCommand 应返回错误
	_, err := cs.SendCommand("navigate", 1, map[string]string{"url": "x"})
	if err == nil || !strings.Contains(err.Error(), "not connected") {
		t.Errorf("expected not connected error, got %v", err)
	}
}

func TestSendCommand_WithFakeClient(t *testing.T) {
	cs := newControlServer()

	// 起一个 WS server
	srv := httptest.NewServer(http.HandlerFunc(cs.handleWS))
	defer srv.Close()
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")

	// 模拟扩展连接并自动回包
	go func() {
		c, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err != nil {
			return
		}
		defer c.Close()
		_, msg, err := c.ReadMessage()
		if err != nil {
			return
		}
		var cmd Command
		json.Unmarshal(msg, &cmd)
		// 回包
		resp := Response{ID: cmd.ID, OK: true, Result: json.RawMessage(`{"title":"test"}`)}
		out, _ := json.Marshal(resp)
		c.WriteMessage(websocket.TextMessage, out)
	}()

	// 等扩展连上
	time.Sleep(100 * time.Millisecond)

	resp, err := cs.SendCommand("evaluate", 1, map[string]string{"script": "document.title"})
	if err != nil {
		t.Fatalf("SendCommand: %v", err)
	}
	if !resp.OK {
		t.Errorf("expected ok, got %+v", resp)
	}
}

func TestSendCommand_Timeout(t *testing.T) {
	t.Skip("timeout 测试留给集成测试，30s 等待不适合单元测试")
}
