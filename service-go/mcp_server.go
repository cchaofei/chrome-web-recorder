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
	registerListRequests(s, st)
	registerGetRequest(s, st)
	registerGetResponseBody(s, st)
	registerSearchRequests(s, st)
	registerReplayStatic(s, st)
	// 其余工具在 Task 10 注册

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

// registerListRequests 注册 list_requests 工具。
func registerListRequests(s *server.MCPServer, st *store.Store) {
	tool := mcp.NewTool("list_requests",
		mcp.WithDescription("按 session 列出请求，可按 URL/方法/类型过滤"),
		mcp.WithString("session_id", mcp.Required(), mcp.Description("session ID")),
		mcp.WithString("url_contains", mcp.Description("URL 子串过滤")),
		mcp.WithString("method", mcp.Description("HTTP 方法过滤")),
		mcp.WithString("resource_type", mcp.Description("static 或 dynamic")),
		mcp.WithNumber("limit", mcp.Description("最多返回数量，默认 100")),
	)
	s.AddTool(tool, func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args ListRequestsArgs
		if err := req.BindArguments(&args); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		result, err := ListRequests(st, args)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		data, err := json.Marshal(result)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return mcp.NewToolResultText(string(data)), nil
	})
}

// registerGetRequest 注册 get_request 工具。
func registerGetRequest(s *server.MCPServer, st *store.Store) {
	tool := mcp.NewTool("get_request",
		mcp.WithDescription("拿单个请求的完整元数据 + 请求头 + 请求体（请求体 base64 编码）"),
		mcp.WithString("request_id", mcp.Required(), mcp.Description("request ID")),
		mcp.WithBoolean("include_headers", mcp.Description("是否返回请求/响应头，默认 false")),
	)
	s.AddTool(tool, func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args GetRequestArgs
		if err := req.BindArguments(&args); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		result, err := GetRequest(st, args)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		data, err := json.Marshal(result)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return mcp.NewToolResultText(string(data)), nil
	})
}

// registerGetResponseBody 注册 get_response_body 工具。
// 静态资源返回 ErrStaticNoBody 错误，引导 LLM 改用 replay_static。
func registerGetResponseBody(s *server.MCPServer, st *store.Store) {
	tool := mcp.NewTool("get_response_body",
		mcp.WithDescription("拿动态资源响应体（静态资源请用 replay_static）"),
		mcp.WithString("request_id", mcp.Required(), mcp.Description("request ID")),
		mcp.WithNumber("max_size", mcp.Description("最大返回字节数，默认 1MB")),
	)
	s.AddTool(tool, func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args GetResponseBodyArgs
		if err := req.BindArguments(&args); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		result, err := GetResponseBody(st, args)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		data, err := json.Marshal(result)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return mcp.NewToolResultText(string(data)), nil
	})
}

// registerSearchRequests 注册 search_requests 工具。
func registerSearchRequests(s *server.MCPServer, st *store.Store) {
	tool := mcp.NewTool("search_requests",
		mcp.WithDescription("全文搜索 session 内的 URL / 请求头 / 请求体"),
		mcp.WithString("session_id", mcp.Required(), mcp.Description("session ID")),
		mcp.WithString("query", mcp.Required(), mcp.Description("搜索关键词")),
		mcp.WithNumber("limit", mcp.Description("最多返回数量，默认 50")),
	)
	s.AddTool(tool, func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args SearchRequestsArgs
		if err := req.BindArguments(&args); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		result, err := SearchRequests(st, args)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		data, err := json.Marshal(result)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return mcp.NewToolResultText(string(data)), nil
	})
}

// registerReplayStatic 注册 replay_static 工具。
// 用存的请求元数据重新请求静态资源，返回响应体。
// 静态资源（录制时不存 body）必须用此工具；动态资源应改用 get_response_body。
func registerReplayStatic(s *server.MCPServer, st *store.Store) {
	tool := mcp.NewTool("replay_static",
		mcp.WithDescription("用存的元数据重新请求静态资源，返回响应体。动态资源请用 get_response_body"),
		mcp.WithString("request_id", mcp.Required(), mcp.Description("request ID")),
		mcp.WithBoolean("include_headers", mcp.Description("是否返回响应头")),
		mcp.WithNumber("max_size", mcp.Description("最大返回字节数，默认 1MB")),
		mcp.WithNumber("timeout", mcp.Description("超时秒数，默认 30")),
	)
	s.AddTool(tool, func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args ReplayStaticArgs
		if err := req.BindArguments(&args); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		result, err := ReplayStatic(st, args)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		data, err := json.Marshal(result)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return mcp.NewToolResultText(string(data)), nil
	})
}
