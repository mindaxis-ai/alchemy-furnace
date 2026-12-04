# 系统架构

炼丹炉是 Wails 桌面应用。Next.js 静态界面嵌入 Go 可执行文件。Go 在本机回环地址上提供页面和 API，并启动随安装包分发的 Python 引擎。SQLite 保存桌面业务数据。

```mermaid
flowchart LR
    UI["Wails WebView · Next.js"] -->|本机 HTTP 与 SSE| Go["Go · Gin 网关"]
    Go --> DB[("SQLite")]
    Go -->|本机 HTTP| Py["Python · FastAPI · LangGraph"]
    Py --> Model["配置的模型服务"]
    Go -->|用户确认后的工具调用| MCP["MCP 服务"]
```

## 模块职责

| 模块 | 职责 |
| --- | --- |
| [桌面入口](../backend/go/cmd/desktop/main.go) | 应用生命周期、随机回环端口、桌面请求令牌、引擎启动及关停 |
| [Go 网关](../backend/go/server/http/gateway/web/router.go) | 会话与消息、道人和金丹库存、运行快照、权限校验、Skill 和记忆、MCP 工具提议、文件桥接和更新 |
| [Python 引擎](../backend/python/app) | LangGraph 对话编排、模型调用、语言模式合成、女娲蒸馏和 Skill 生成 |
| [Next.js 界面](../frontend) | 设置、金丹阁、道人府、单聊与群聊、任务与运行结果 |

Wails 页面请求通过桌面令牌访问 Go API。Go 持久化业务记录，并通过 SSE 将生成事件发给前端。Python 对话图把语义分析、响应预算、人物起草和 Humanizer 编辑串起来。群聊根据用户指令或 Supervisor 结果选择发言者。对话续跑使用已有的运行记录与检查点。

## 丹方和库存

丹方可重复炼制，也可创建新版本。每枚库存金丹记录来源版本；服用后库存被消耗，道人获得独立能力记录。移除能力不返还库存。融合走预览和确认两阶段，确认时才扣除材料。旧数据迁移见[金丹库存迁移](operations/pill-inventory-upgrade.md)。

## Agent 上下文和执行

- 对话上下文包含人物设定、能力、近期消息、所属道人记忆，以及当前请求匹配的技能和本地参考片段。技能正文与工具结果有体积限制。
- 共享 Skill 通过安装与道人授权生效。ZIP 中的脚本不执行。Go 在 MCP 提议和执行阶段检查道人与技能的工具授权。
- 多步工具任务依次提出需要确认的调用，并将已批准的结果交给后续步骤。定时任务使用独立会话保存执行结果，外部操作进入待确认。
- 本地运行摘要记录步骤、耗时和失败原因。用户反馈绑定当前会话的助手消息。参见[回归评估](agent-evaluation.md)。

细节入口：[内部 API](api.md)、[前端开发](frontend.md)、[女娲蒸馏](architecture/nuwa-integration.md)、[桌面发布](deployment/desktop-release.md)。
