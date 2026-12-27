# PanelGate

PanelGate 是一个用 Go 和 Gin 编写的 AI 模型网关学习项目。目前已实现启动配置和 `POST /v1/chat/completions` 路由。接口返回 `501 chat_not_implemented`，可以用来验证服务启动和路由是否正常。

后续会加入 API Key 鉴权、模型转发、SSE 流式响应、主备切换，并接入 RAG。

## 本地启动

需要 Go 1.26.3 或更高版本。在项目根目录创建 `config.yaml`，按本机情况填写以下字段。

```yaml
listen_addr: "127.0.0.1:8091"
upstream_url: "https://api.deepseek.com/chat/completions"
upstream_model: "deepseek-flash"
```

`config.yaml` 是本地文件，已被 Git 忽略。`listen_addr` 是网关的监听地址，`upstream_url` 是模型供应商的完整聊天接口地址，`upstream_model` 是实际模型名。

在 PowerShell 中设置两个 Key，再启动网关。当前版本只检查这两个值是否存在，用下面的占位值即可验证启动。

```powershell
$env:GATEWAY_API_KEY = "local-gateway-key"
$env:UPSTREAM_API_KEY = "unused-local-placeholder"
go run ./cmd/gateway
```

## 验证

保持网关运行，在另一个 PowerShell 窗口执行以下命令。端口要与 `listen_addr` 一致。

```powershell
curl.exe -i -X POST http://127.0.0.1:8091/v1/chat/completions
```

看到 `HTTP/1.1 501 Not Implemented` 和 `chat_not_implemented`，就说明请求已经到达聊天处理函数。在项目根目录运行以下命令可以验证配置读取与校验。

```powershell
go test ./internal/config
```

后续安排见 [学习计划](LEARNING_PLAN.md)。
