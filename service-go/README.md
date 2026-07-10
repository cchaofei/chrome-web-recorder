# WebRecorder Service

Go 二进制，两种运行模式：

- `--http`：常驻模式（HTTP receiver :9130 + WebSocket :9131），被 launchd/systemd 拉起，接收扩展上报的录制数据
- 无参数：MCP stdio 模式，被 Claude Code 拉起，向大模型暴露查询与浏览器控制工具

## 编译

```bash
bash build.sh
```

产出 4 平台二进制到 `bin/`：

- `web-recorder-service-darwin-arm64`
- `web-recorder-service-darwin-amd64`
- `web-recorder-service-linux-arm64`
- `web-recorder-service-linux-amd64`

macOS 二进制设 `MACOSX_DEPLOYMENT_TARGET=11.0` + `CGO_ENABLED=1` + `-ldflags="-linkmode=external"`，并用 `otool` 验证 `LC_BUILD_VERSION.minos` 为 11.0.0。详见根目录 README 的「macOS 11 上崩溃」故障排查。

## 安装

```bash
bash install.sh          # macOS launchd（常驻 --http 模式）
# 或
bash install-linux.sh    # Linux systemd user（常驻 --http 模式）
```

安装后：

- 二进制复制到 `~/.webrecorder/bin/web-recorder-service`
- macOS：`~/Library/LaunchAgents/com.xwx.webrecorder.plist`，开机自启 + 崩溃重启
- Linux：`~/.config/systemd/user/webrecorder.service`，`Restart=on-failure`

管理命令：

```bash
# macOS
launchctl unload ~/Library/LaunchAgents/com.xwx.webrecorder.plist   # 停止
launchctl load ~/Library/LaunchAgents/com.xwx.webrecorder.plist     # 启动
tail -f ~/Library/Logs/webrecorder-service.log                       # 日志

# Linux
systemctl --user stop webrecorder
systemctl --user start webrecorder
journalctl --user -u webrecorder -f
```

## 手动运行

```bash
# 常驻模式（前台跑，方便看日志）
./bin/web-recorder-service-darwin-arm64 --http

# MCP 模式（stdio，测试 MCP 握手）
echo '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"test","version":"1.0"}}}' | ./bin/web-recorder-service-darwin-arm64
```

## HTTP 端点（--http 模式）

| 路径 | 方法 | 用途 |
|---|---|---|
| `/ping` | GET | 健康检查，返回 `pong` |
| `/config` | GET | 返回 `{"http_port":9130,"ws_port":9131}`，扩展用于发现端口 |
| `/session` | POST | 开始新会话 |
| `/session/end` | POST | 结束会话 |
| `/record` | POST | 上报单条请求/响应 |
| `/internal/navigate` | POST | navigate 工具内部调用（转 WS） |
| `/internal/evaluate` | POST | evaluate 工具内部调用（转 WS） |

WS 端点：`ws://127.0.0.1:9131/ws`，扩展连这里收发 navigate/evaluate 命令。

## MCP 工具（无参数模式）

8 个工具：

| 工具 | 用途 |
|---|---|
| `list_sessions` | 列出会话 |
| `list_requests` | 列出某会话的请求 |
| `get_request` | 拿单个请求详情 |
| `get_response_body` | 拿动态资源响应体 |
| `search_requests` | 全文搜索请求 |
| `replay_static` | 重新请求静态资源拿响应体 |
| `navigate` | 跳转当前 tab |
| `evaluate` | 在当前 tab 执行 JS |

## 配置

- 数据目录：`~/.webrecorder/`
- 数据库：`~/.webrecorder/sessions.db`（SQLite，WAL 模式）
- 配置文件：`~/.webrecorder/config.json`（可选，覆盖端口，字段 `http_port` / `ws_port`）
- 环境变量：`WEBRECORDER_HTTP_PORT`、`WEBRECORDER_WS_PORT`

优先级：环境变量 > config.json > 默认值（9130 / 9131）。

## 依赖

- Go 1.25+（go.mod 声明 `go 1.25.5`；build.sh 检查 >= 1.22）
- `modernc.org/sqlite` —— 纯 Go SQLite，无 CGO 依赖（Linux 交叉编译零障碍）
- `github.com/mark3labs/mcp-go` —— MCP 协议框架
- `github.com/gorilla/websocket` —— WS 控制通道
- `github.com/google/uuid` —— 会话/请求 ID 生成

注意：macOS 编译需 `CGO_ENABLED=1` + clang（external linking，为了设部署目标 11.0），Linux 编译 `CGO_ENABLED=0` 纯静态。
