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
// httpPort 是常驻进程的 HTTP 端口，navigate/evaluate 工具通过它调 /internal/* 端点。
func RunMCPServer(st *store.Store, httpPort int) error {
	s := server.NewMCPServer("web-recorder", "0.1.0",
		server.WithToolCapabilities(true),
	)

	registerListSessions(s, st)
	registerListRequests(s, st)
	registerGetRequest(s, st)
	registerGetResponseBody(s, st)
	registerSearchRequests(s, st)
	registerReplayStatic(s, st)
	registerReplayRequest(s, st)
	registerNavigate(s, st, httpPort)
	registerEvaluate(s, st, httpPort)

	log.Println("MCP server running on stdio")
	if err := server.ServeStdio(s); err != nil {
		return err
	}
	return nil
}

// registerNavigate 注册 navigate 工具。
// 通过 HTTP 调常驻进程的 /internal/navigate 端点，常驻进程再通过 WS 转给扩展。
func registerNavigate(s *server.MCPServer, st *store.Store, httpPort int) {
	tool := mcp.NewTool("navigate",
		mcp.WithDescription("控制浏览器跳转到指定 URL"),
		mcp.WithString("url", mcp.Required(), mcp.Description("目标 URL")),
		mcp.WithNumber("tabId", mcp.Description("目标 tab ID，不传用当前激活 tab")),
	)
	s.AddTool(tool, func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args NavigateArgs
		if err := req.BindArguments(&args); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		result, err := Navigate(httpPort, args)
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

// registerEvaluate 注册 evaluate 工具。
// 通过 HTTP 调常驻进程的 /internal/evaluate 端点，常驻进程再通过 WS 转给扩展。
func registerEvaluate(s *server.MCPServer, st *store.Store, httpPort int) {
	tool := mcp.NewTool("evaluate",
		mcp.WithDescription("在页面执行任意 JS 并返回结果（MAIN world，能访问页面 JS 上下文）"),
		mcp.WithString("script", mcp.Required(), mcp.Description("要执行的 JS 表达式")),
		mcp.WithNumber("tabId", mcp.Description("目标 tab ID，不传用当前激活 tab")),
		mcp.WithNumber("timeout", mcp.Description("超时秒数，默认 10")),
	)
	s.AddTool(tool, func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args EvaluateArgs
		if err := req.BindArguments(&args); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		result, err := Evaluate(httpPort, args)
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

// registerReplayRequest 注册 replay_request 工具。
// 用存的请求元数据重放（支持 static + dynamic），可覆盖 URL query 参数。
// 用录制的 headers（含 cookie/authorization）自动带认证。用于自动查分页、改参数重试。
func registerReplayRequest(s *server.MCPServer, st *store.Store) {
	tool := mcp.NewTool("replay_request",
		mcp.WithDescription("用存的请求元数据重放（static/dynamic 都行），可覆盖 URL query 参数和 headers。默认用录制的 headers（含 cookie/authorization），可用 headers_overrides 覆盖（cookie/authorization 过期时换新的）。用于自动查分页、改参数重试。对有副作用的 POST 要谨慎"),
		mcp.WithString("request_id", mcp.Required(), mcp.Description("request ID")),
		mcp.WithObject("param_overrides", mcp.Description("要覆盖的 URL query 参数 map[string]string，如 {\"page\":\"2\",\"pageSize\":\"20\"}")),
		mcp.WithObject("headers_overrides", mcp.Description("要覆盖的请求头 map[string]string，如 {\"authorization\":\"Bearer 新token\",\"cookie\":\"新的cookie\"}。默认用录制的，这里覆盖")),
		mcp.WithBoolean("include_headers", mcp.Description("是否返回响应头")),
		mcp.WithNumber("max_size", mcp.Description("最大返回字节数，默认 1MB")),
		mcp.WithNumber("timeout", mcp.Description("超时秒数，默认 30")),
	)
	s.AddTool(tool, func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args ReplayRequestArgs
		if err := req.BindArguments(&args); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		result, err := ReplayRequest(st, args)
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
