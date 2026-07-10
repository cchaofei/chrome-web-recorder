package main

import (
	"context"
	"encoding/json"
	"log"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"webrecorder/store"
)

// RunMCPServer 启动 MCP stdio server，阻塞直到出错或 stdin 关闭。
func RunMCPServer(st *store.Store) error {
	s := server.NewMCPServer("web-recorder", "0.1.0",
		server.WithToolCapabilities(true),
	)

	registerListSessions(s, st)
	// 其余工具在 Task 8-10 注册

	log.Println("MCP server running on stdio")
	if err := server.ServeStdio(s); err != nil {
		return err
	}
	return nil
}

// registerListSessions 注册 list_sessions 工具。
func registerListSessions(s *server.MCPServer, st *store.Store) {
	tool := mcp.NewTool("list_sessions",
		mcp.WithDescription("列出所有录制会话"),
		mcp.WithNumber("limit", mcp.Description("最多返回数量，默认 50")),
		mcp.WithBoolean("include_active", mcp.Description("是否包含进行中的 session，默认 false")),
	)
	s.AddTool(tool, func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args ListSessionsArgs
		// BindArguments 把工具入参（map[string]any）绑定到 struct，缺省字段用零值。
		if err := req.BindArguments(&args); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		sessions, err := ListSessions(st, args)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		data, err := json.Marshal(sessions)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return mcp.NewToolResultText(string(data)), nil
	})
}
