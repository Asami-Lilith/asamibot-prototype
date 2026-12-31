# 外部工具插件（MCP stdio）

lilith-bot 的工具分两层：

1. 内置工具（`qq_*`、`memory_*`、`web_*`、`view_image`）编译在二进制内。
2. 外部插件：放在 `<plugins.dir>/*/plugin.json` 的 MCP stdio 服务。插件是**独立进程**、**按 bot 开关**、
   **热加载**、**崩溃自动重启**，不会被编进主循环。

## plugin.json

```json
{
  "name": "example-clock",
  "version": "1.0.0",
  "command": "/usr/bin/python3",
  "args": ["server.py"],
  "env": {},
  "cwd": ".",
  "inheritEnv": false,
  "enabled": false
}
```

- `name`：`[a-z0-9_-]+`，目录内唯一；工具对外名称为 `mcp.<name>.<toolName>`。
- `command`：相对插件目录的可执行文件（不允许 `..` 逃逸）或绝对路径；`exec.Command` 直传，不经 shell。
- `args`、`cwd`（默认插件目录）、`env`（额外环境变量）；`inheritEnv=false` 时子进程只有
  `PATH/HOME/LANG/TMPDIR`（缺省给默认值）+ `env`；`inheritEnv=true` 时继承但剔除键名含
  `KEY/SECRET/TOKEN/PASSWORD/COOKIE` 的变量，再应用 `env`。
- `enabled` 默认 `true`；`false` 只是不启动，但会出现在管理快照里（不可用/未启用）。
- 工具清单以 MCP 握手后的 `tools/list` 为准（分页支持）；`plugin.json` 中的 `tools` 字段被忽略。

## 生命周期

- 启动：`initialize`（protocolVersion `2025-06-18`，clientInfo `lilith-bot/1.0.0`）→
  `notifications/initialized` → `tools/list`。
- 每 `plugins.watchIntervalMs` 扫描目录：新增→启动；`plugin.json` 字节变化→杀掉旧进程并重启；
  目录删除/`enabled:false`→停止；失败/不可用条目会按间隔重试。
- 调用：同一插件串行、不同插件并发；超时 `plugins.callTimeoutMs`、ctx 取消或进程崩溃→杀掉并重启
  （调用不重放），连续失败超过 `plugins.maxRestarts` 后标记不可用，之后的 watcher 成功会重置。
- 工具返回 `isError:true` 不视为传输错误；文本截断到 256KiB；`stderr` 最后 8KiB 只写入插件的 `LastError`，
  不写进日志/返回值。
- server 主动请求（sampling/roots 等）回复 `-32601`；server 通知忽略；stdout 非 JSON 行忽略。

## 给某个 bot 开启插件工具

`tools.json`（每个 bot 独立，热加载）：

```json
{ "enabled": ["q*", "web_*", "view_image", "memory_*", "mcp.example-clock.*"] }
```

外部 `mcp.*` 工具默认**不**注册给模型；必须在 `enabled`（或配置 `bots[].tools`）中显式列出。
`disabled` 优先于 `enabled`；支持结尾 `*` 通配。

## 示例

`plugins/example-clock/` 是一个仅用 Python 标准库实现的 MCP 工具（`current_time`），默认 `enabled:false`。
在服务器启用：把 `"enabled"` 改为 `true`（确认 `command` 的解释器路径存在），等一个 watcher 周期，
再把 `"mcp.example-clock.*"` 加入该 bot 的 `tools.json` 的 `enabled` 列表即可。模型会看到
`mcp.example-clock.current_time`。

## 管理视图

`internal/external.Manager.Plugins()` 返回每个插件的 `Available/LastError/Tools` 快照；当前
没有 HTTP 管理端点，需要查看时可在 Go 调试代码或 pprof 环境下调用，或直接看 `/healthz` 的 bot 列表与日志中的
`external.*` 事件。
