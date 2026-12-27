# PanelGate 学习计划

沿用 1Panel 的统一模型入口思路，参考 New API 的上游调用分工和 LiteLLM 的故障分类。先独立跑通模型请求，再接入 RAG，最后练习 RabbitMQ、MySQL 事务和 Kubernetes。协作权限与讲解流程见 [AGENTS.md](AGENTS.md)。

**进度快照**　1.1a 已收到预期的 `501 chat_not_implemented`。下次继续从 **1.1b 启动配置** 开始。

## 第一阶段 · 独立网关

| 小节 | 主要文件 | 学习内容和验收 |
| --- | --- | --- |
| **1.1a 启动与路由** | `cmd/gateway/main.go`、`internal/api/router.go`、`internal/api/chat.go` | 启动 Gin，向 `POST /v1/chat/completions` 请求并收到占位响应 `501`。 |
| **1.1b 启动配置** | `internal/config/config.go`、`config_test.go`、`cmd/gateway/main.go` | 读取监听地址、网关 Key 和上游配置。验证默认值及缺少必填项时的启动错误。 |
| **1.1c 鉴权与请求 ID** | `internal/api/middleware.go`、`router.go`、`chat_test.go` | 先生成请求 ID 再鉴权。测错 Key 返回 `401`、对 Key 进入 Handler，二者均有请求 ID。 |
| **1.2a 上游 HTTP 客户端** | `internal/gateway/types.go`、`client.go`、`client_test.go` | 用模拟上游验证模型名映射、请求格式、凭证隔离和 HTTP Client 复用。 |
| **1.2b 普通响应与错误** | `internal/gateway/relay.go`、`errors.go`、`relay_test.go` | 校验上游 JSON，处理 429、5xx 和坏响应，关闭响应体。 |
| **1.2c 接入聊天接口** | `internal/api/chat.go`、`router.go`、`cmd/gateway/main.go` | 把占位 Handler 换成普通请求转发，用真实 DeepSeek 和 curl 验证。 |
| **1.3a SSE 事件解析** | `internal/gateway/stream.go`、`stream_test.go` | 用空行划分事件，理解拆分读取、多行 `data`、保活和 `[DONE]`。 |
| **1.3b SSE 逐事件转发** | `internal/gateway/stream.go`、`relay.go`、`internal/api/chat.go` | 首个有效数据块后提交响应并逐块刷新。输出后的故障用流内错误表示，缺失 `[DONE]` 视为中断。 |
| **1.3c 超时与取消** | `internal/gateway/client.go`、`relay.go`、`relay_test.go` | 区分首块超时、流中空闲和总预算，验证客户端断开会取消模拟上游。 |

## 第二阶段 · 网关治理与 RAG 接入

| 小节 | 主要文件 | 学习内容和验收 |
| --- | --- | --- |
| **2.1a 请求日志** | `internal/observability/logger.go`、`internal/api/middleware.go`、`cmd/gateway/main.go` | 用 slog 输出 JSON，按请求 ID 查询状态和耗时。 |
| **2.1b 上游观测** | `internal/observability/metrics.go`、`internal/gateway/relay.go`、`stream.go` | 记录实际模型、尝试结果、失败原因。区分首块与首段可见文本，识别 HTTP 200 下的流中断。 |
| **2.2a 关键词匹配** | `internal/policy/keyword.go`、`keyword_test.go` | 匹配所有消息的内容，覆盖用户问题、历史和检索片段。 |
| **2.2b 调用前拦截** | `internal/api/chat.go`、`chat_test.go` | 命中“屏蔽关键词一”返回 `403 input_blocked`，断言模拟上游调用为零。 |
| **2.3a 主备模型配置** | `internal/gateway/route.go`、`internal/config/config.go`、`cmd/gateway/main.go` | 从静态配置读取同一逻辑模型的有序候选。另附路由配置示例。 |
| **2.3b 首块前故障切换** | `internal/gateway/route.go`、`relay.go`、`route_test.go` | 用两个模拟上游验证首块前可切换一次，两次共享时间预算，输出后备用调用为零。 |
| **2.4a RAG 调用网关** | RAG 的配置、`internal/llm/llm.go`、`llm_test.go` | 用网关完整 URL 和服务 Key 调用 `deepseek-chat`，识别流错误和缺失 `[DONE]`。 |
| **2.4b RAG 对话保存** | RAG 的 `internal/api/handler/chat.go`、`internal/database/db.go`、相应测试 | 传播客户端取消。成功后成对保存问答。验证异常流不保存半截回答、策略拦截不污染下一轮历史。 |
| **2.4c 联调与故障演示** | 本节侧重运行现有服务与更新联调说明 | 用合成文档跑通真实 DeepSeek 问答，验证检索片段触发策略时生成调用为零。真实 RAG 默认单上游。 |

## 第三阶段 · 异步调用记录、MySQL 事务与 Kubernetes

在线聊天保留 HTTP 和 SSE。请求结束后，后台发布器把调用事件送入 RabbitMQ，Worker 消费后写入 MySQL。事件只包含请求 ID、模型、结果、耗时和时间等元数据。该链路用于用量观测，发布失败时记日志，在线响应可以继续结束。

| 小节 | 主要文件 | 学习内容和验收 |
| --- | --- | --- |
| **3.1a 定义结束事件** | `internal/usage/event.go`、`event_test.go` | 用一次网关请求生成一条最终事件，验证字段和请求 ID，区分请求事件与上游尝试日志。 |
| **3.1b 发布到 RabbitMQ** | `internal/usage/publisher.go`、`internal/api/middleware.go`、`cmd/gateway/main.go` | 用有界缓冲把事件交给后台发布器。验证消息进入队列、发布故障可诊断，在线响应能结束。 |
| **3.2a 消费与确认** | `cmd/usage-worker/main.go`、`internal/usage/consumer.go`、`consumer_test.go` | 启动独立 Worker，先用测试处理器练习手动 ACK。停 Worker 后发请求，恢复后观察消费和积压变化。 |
| **3.2b 本地依赖和建表** | 开发用 `compose.yaml`、`migrations/001_usage.sql` | 启动 RabbitMQ 和网关独立的 MySQL，建立调用明细表与每日统计表。明细按请求 ID 唯一，日统计按 UTC 日期和逻辑模型唯一。 |
| **3.3a MySQL 事务与回滚** | `internal/usage/store.go`、`store_test.go` | 同一事务插入调用明细并更新日统计。注入第二步失败，验证明细和统计都回滚。 |
| **3.3b 持久化后确认与去重** | `cmd/usage-worker/main.go`、`internal/usage/store.go`、`consumer_test.go` | 接上 MySQL，提交后才 ACK。重复请求 ID 按已处理确认，验证同一事件投递两次只写一条明细、日统计只增加一次。 |
| **3.4a 网关容器化** | `Dockerfile`、`.dockerignore`、`README.md` | 构建网关镜像，在本地使用配置启动并验证聊天入口。 |
| **3.4b Kubernetes 基础部署** | `deploy/k8s/deployment.yaml`、`service.yaml` | 在本地 Kubernetes 部署两个网关副本并经 Service 访问，使用日志确认两个副本处理过请求。 |
| **3.4c 配置与就绪检查** | `deploy/k8s/deployment.yaml`、`configmap.yaml`、`internal/api/router.go` | 用 ConfigMap 和 Secret 注入配置，给 SSE 服务加就绪检查。Secret 实值通过运行环境注入，不提交仓库。 |
| **3.4d 滚动更新演练** | 本节侧重部署验证与更新部署说明 | 更新网关版本或替换 Pod，观察新请求的行为，复现已建立的 SSE 连接中断如何被客户端识别。 |

阶段收尾保存可复现的证据。对比直连和经网关的首段文字延迟，保留主备、策略、取消、Worker 积压、事务回滚、重复投递和滚动更新的实验记录。简历只写实际验证过的能力与结果。
