# 桌面内部 API

接口由桌面 Go 网关提供，供内置界面调用。桌面监听 `127.0.0.1` 的随机端口，`/api/v1` 请求须携带本次启动的 `X-Alchemy-Token`，且 Host 须匹配监听地址。完整路由以 [Go 网关注册](../backend/go/server/http/gateway/web/router.go)和[桌面入口](../backend/go/cmd/desktop/main.go)为准，字段和调用方式可参考 [TypeScript 客户端](../frontend/services)。

普通 JSON 响应包含 `code`、`message`、`data`，可带 `request_id`；错误还可能含稳定的 `error_code`。`code: 0` 表示成功。SSE、ZIP 与部分桌面端点直接处理响应。下面路径均相对于 `/api/v1`。

## 丹方、金丹与道人

| 功能 | 路径 |
| --- | --- |
| 丹方列表、新建 | `GET/POST /recipes` |
| 丹方详情、增加版本、炼制 | `GET /recipes/:id`、`POST /recipes/:id/revisions`、`POST /recipes/:id/craft` |
| 金丹库存 | `GET /pill-items`、`GET /pill-items/:id`、`POST /pill-items/:id/discard` |
| 道人、服丹和能力 | `GET/POST /agents`、`GET/PUT/DELETE /agents/:uuid`、`POST /agents/:uuid/consume`、`GET/PUT /agents/:uuid/effects` |
| 融合 | `POST /fusion/previews`、`POST /fusion/confirm` |
| 试丹、蒸馏和导出 | `POST /trial/synthesis`、`POST /trial/chat`、`POST /distillation/nuwa`、`POST /distillation/skill-export` |

库存写操作遵循 `Idempotency-Key` 契约。旧金丹写入及旧融合路由可能返回 HTTP 410，新增流程使用丹方、库存与能力接口。

## 会话与 Agent

| 功能 | 路径 |
| --- | --- |
| 会话、消息 | `GET/POST /chat/sessions`、`GET /chat/sessions/:uuid/messages` |
| 生成和续跑 | `POST /chat/sse/:uuid`、`POST /chat/runs/:run_id/resume`，均为 SSE |
| 草稿润色 | `POST /chat/sessions/:uuid/polish` |
| 技能库 | `POST /skill-library`、`GET /agents/:uuid/skill-library`、`PUT /agents/:uuid/skill-library/:name` |
| 道人独立技能与记忆 | `GET/POST /agents/:uuid/skills`、`GET/POST /agents/:uuid/memories` |
| 本地参考资料 | `GET/POST /agents/:uuid/documents`、`DELETE /agents/:uuid/documents/:document_id` |
| MCP 配置与发现 | `GET/PUT/DELETE /agents/:uuid/mcp`、`GET /agents/:uuid/mcp/tools` |
| MCP 提议与逐步执行 | `POST /chat/sessions/:uuid/mcp-proposal`、`POST /chat/sessions/:uuid/mcp-plan/advance` |
| 运行与反馈 | `GET /chat/sessions/:uuid/run-summaries`、`PUT /chat/sessions/:uuid/messages/:message_id/feedback` |
| 定时任务 | `GET/POST /scheduled-tasks`、`DELETE /scheduled-tasks/:id` |
| 定时执行审批 | `POST /scheduled-executions/:id/proposal`、`POST /scheduled-executions/:id/decision` |

发送流式消息时，向 `/chat/sse/:uuid` 提交 JSON，例如 `{"content":"请总结这份资料"}`。续跑使用服务端返回的运行 ID。草稿润色提交同样的 `content` 字段，成功后返回 `data.content`。

[调度入口](../backend/go/server/http/gateway/web/handler/chat/scheduler.go)由 Wails 装配。SSE 事件处理参见[前端分发器](../frontend/services/streamDispatcher.ts)。

## 配置、诊断与更新

- 供应商和模型主要经 `/providers`、`/providers/:uuid/models`、`/models/options` 与 `/models/:uuid` 管理。用户档案走 `GET/PUT /user/profile`。
- 查看 `GET /system/health`、`GET /system/config`、`GET /system/diagnostics` 或 `GET /version`。检查、应用、轮询更新分别使用 `GET /update/check`、`POST /update/apply`、`GET /update/progress`。
- `POST /distillation/skill-export` 成功时返回 ZIP。桌面界面通过 `POST /desktop/save-export` 保存，再用 `POST /desktop/reveal-export` 定位文件。
