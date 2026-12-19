# 炼丹炉桌面功能发布基线

本表覆盖桌面产品现有功能。验收绑定发布候选的 commit 和安装包。使用隔离测试数据、专用模型凭证和本地 MCP 测试服务。示例中的名称均为测试数据。

## 发布规则

1. 从 `master` 构建候选包，记录 commit、版本、Actions 运行链接和三平台安装包校验值。保留发布草稿，直到本表所有适用项通过。
2. 先运行 Go、Python、前端测试及打包检查，再按表验收 Wails 安装包。每项记录平台、实际结果和截图、日志或测试输出。状态用「通过」「失败」「未验证」「不适用」，不适用须说明原因。
3. macOS Apple Silicon、macOS Intel、Windows x64 各验收安装、启动、退出、升级和服务恢复。跨平台共用功能在一个实际桌面环境完整验证。平台专属功能在对应系统验证。自动化覆盖可作为功能证据，桌面交互、安装和升级仍需实际安装包验收。
4. 有失败或未验证的适用项时保持草稿。修复后重测失败项及其相邻流程，记录新候选的 commit。已经公开的版本保留原标签和资产，补记实测结果。
5. 草稿资产通过远端校验后，依据验收记录在 GitHub 发布页公开草稿。流水线只构建、上传并校验候选文件。
6. 新增或改变功能必须在同一 PR 更新基线。每项写明入口、可复现的示例、成功结果、典型失败或取消路径及验证方式。适合自动化的案例写成测试，桌面交互补可操作步骤。

## 通用检查

```bash
(cd backend/go && go test ./...)
(cd backend/python && .venv/bin/pytest -q)
(cd frontend && pnpm lint && pnpm test && pnpm exec next build --webpack)
bash scripts/tests/desktop-name-contract-test.sh
bash scripts/tests/runtime-common-test.sh
bash scripts/tests/verify-macos-package-test.sh
bash scripts/tests/verify-release-assets-test.sh
bash scripts/verify-release-assets.sh <下载目录> <版本号不带v>
```

## 功能与示例

| ID | 功能与入口 | 示例和预期结果 | 验证证据 |
| --- | --- | --- | --- |
| D01 | 安装、首启及旧库升级 | 安装当前候选，空目录首启可见内置金丹与导航。用上一版测试库升级，原道人、丹方、会话和模型配置仍可读取 | 各平台桌面实测，Go `dao` 迁移测试，安装包校验 |
| D02 | 窗口、托盘与单实例 | 关闭窗口后从托盘恢复，第二次启动唤回已有窗口。选择退出后应用与 Python 子进程都退出 | 各平台桌面实测，Go `cmd/desktop`、`desktoptray` |
| D03 | 服务诊断、重启与启动重试 | 在诊断页查看 Go/Python 均运行。隔离环境停止 Python 后，Go 仍显示运行，Python 显示不可用。点击一键重启，两项恢复且旧进程退出。引擎启动失败时启动页可重试 | 各平台桌面实测，Go `cmd/desktop`、`engineproc`，前端 `diagnostics-panel.test.tsx` |
| D04 | 关于、外链与更新 | 打开关于，核对版本、官网、作者及项目仓库。macOS 菜单也能到达。用上一版检查更新并完成安装，新版显示正确，校验错误时保留旧版 | 各平台真实更新，前端 `settings-tabs.test.tsx`、`update-dialog.test.tsx`，Go `updater` |
| D05 | 语言、炉火与个人资料 | 切换中英、改变炉火效果、修改名字及头像，重开后设置保留。非法头像被拒 | 桌面设置实测，前端语言、炉火、资料与头像测试 |
| M01 | 供应商、模型管理和连接 | 新建 DeepSeek，Base URL 为 `https://api.deepseek.com/v1`，模型名为 `deepseek-flash`。测试连接成功。错误凭证显示失败。停用模型或供应商后从选择列表消失 | 桌面真实调用，Go `credential`，Python `test_request_credentials.py` |
| P01 | 丹方、批次、库存与详情 | 建「短答丹」，写入“先给结论”。炼两枚、编辑丹方再炼一枚，旧丹仍关联旧版本。弃置库存减少，丹方保留 | 桌面进行操作，Go `pill_service`、`pill_inventory_service`，前端丹方与金丹页测试 |
| P02 | 女娲蒸馏与技能导出 | 输入三段简短答复，生成候选丹方。网络填充用「太上老君」验证可检索时能预览草稿。模拟 Wikipedia 断开，百度百科可用时应回退并生成草稿。恢复网络后，短暂冷却后重试可再次使用 Wikipedia。取消时库存不变。保存后可查看草稿内容；导出 `SKILL.md` 并定位到磁盘 | 桌面实测，Go `distillation_service`、导出 handler，前端女娲和导出对话框测试 |
| P03 | 金丹融合 | 反复移入、移出融合炉，检查炉窗无白闪，且火光和烟雾照常起落。选两枚不同风格的丹和已启用模型试融合，预览不扣料；确认后原材料各扣一次并新增一枚。重复确认不会二次扣料 | 桌面实测，Go `fusion_service`、`pill_inventory_service`，前端 `fusion-page.test.tsx` |
| A01 | 道人招募、编辑和状态 | 创建「守拙」并选启用模型，修改性格、头像，沉睡后阻止新会话，激活恢复。无启用模型时表单不可提交 | 桌面实测，Go `agent_service`，前端道人列表和详情测试 |
| A02 | 服丹、效果配置与追溯 | 给守拙服「短答丹」，调整两枚效果顺序与权重。库存、效果来源和历史版本同步，移除后下轮生效 | 桌面实测，Go `pill_inventory_service`，前端道人详情和服丹测试 |
| A03 | Skill 导入和使用 | 导入仅含 `SKILL.md` 的示例「问候」，启用后发送 `/skill 问候`，当前请求加载技能。无效或未启用技能有提示 | Go `agentskill`、技能 handler，桌面触发实测 |
| A04 | MCP 工具授权与分步确认 | 使用本地测试服务的只读工具。批准前无调用，取消不执行，批准后只执行确认步骤，未授权工具不可用 | Go `agentmcp`、`mcp_turn_test.go`，前端对话工具审核测试 |
| A04a | 藏经阁 | 在本机免令牌连接 /mcp 和独立 /mcp/1，分别确认检索和回读。重复证据只列一次，来源可定位，未共享库不命中。授权撤销后不可继续使用旧计划 | 藏经阁 TestFurnaceClient、Go MCP 计划测试、Python 引用测试及桌面复测 |
| A04b | 藏经阁接入说明 | 在 MCP 连接器输入未保存地址，展开「藏经阁」，检查下载、共享、授权和单聊示例。下载按钮在系统浏览器打开官方发布页，失败可复制链接。收起后输入不变，不提交表单 | agent-mcp-panel.test.tsx 和 Wails 桌面复测 |
| A04c | 全局连接与按道人选库 | 在宽窄窗口检查藏经阁标题和卡片与设置标签栏对齐、按钮不溢出。连接本机共享地址，甲勾选 A、B，乙只选 B。重启后核对单聊「查藏经阁」的检索和回读参数。改选后旧确认失效。取消换址保留原配置，确认断开清除绑定，通用 MCP 不变。旧版缺少列库或范围能力时拒绝连接 | Go TestArchiveApprovalScope、archive.test.tsx、Wails 双端验收 |
| A05 | 记忆与资料检索 | 写入“喜欢绿茶”，导入含“样例项目代号青松”的资料，询问并核对来源。禁用后新一轮不再使用相应资料 | Go `memory_service`、`orchestration`，Python 对话与检索用例 |
| C01 | 单聊、群聊、历史与删除 | 单聊发“你好”，群聊用 `@守拙` 点名。重开会话旧消息仍在。取消删除保留；确认只删除目标会话 | Go 会话、SSE、删除 handler，前端 `chat-message.test.tsx`，桌面实测 |
| C02 | 编排、角色事实与去 AI 味 | 问“你吃了什么丹”，答复与效果事实一致。问“2+2？”短答。让模型保留 URL 和金额，润色后这些内容不变 | Go `orchestration`、`chat_service`，Python 语义、导演和终稿测试，真实模型抽样 |
| C02a | 单聊首答 | 空历史发“你好！”仅调用一次人物模型，发“详细分析火星探测”保留语义分析。生成合格时免额外编辑请求，泄露人设标题时修订后才展示。后续普通对话依然独立润色 | test_conversation_graph.py，桌面记录发送到首段正文延迟 |
| C02b | 单聊中断与续写 | 首字前停止，继续回答，核对用户消息和终稿各一条。模拟流中断及长度截断，前缀只出现一次，最多续写两次。润色中止后只恢复编辑。改模型或撤销工具后拒绝旧检查点，重新回答不重复工具 | Python test_conversation_graph.py、Go orchestration_turn_test.go、前端 chatService.test.ts、Wails 单聊复测 |
| C03 | 输入框、润色、停止与续跑 | 暖白圆角输入框，润色在左，提示和发送在右。用 Shift+Enter 换行，Enter 发送，中文输入法确认不发送。润色保持语言；停止长答后按界面允许的条件重试或续跑 | 桌面实测，前端 `chat-message.test.tsx`，Go 流式与草稿润色测试 |
| C04 | 反馈与调试 | 鼠标移入消息无跳动，可提交或撤销反馈。启用 Prompt 调试后可查看该轮提示词 | 桌面实测，Go `impl_run_review_test.go`，前端对话和诊断测试 |
| C05 | 定时任务 | 添加本地时区的一次性任务并观察执行；每日任务正确计算下一次。取消后不执行，外部操作仍需批准 | Go `scheduler_test.go`，桌面实测 |
| C06 | 移除会话运行记录入口 | 打开旧版设过运行记录偏好的会话，顶部仍只有常用操作，故障诊断没有运行记录开关。续跑和反馈仍可使用 | 前端会话回归测试及桌面会话复测 |
| S01 | 数据与鉴权边界 | 使用隔离目录验证账号凭据加密落盘，未提供桌面令牌的 API 请求被拒绝，错误日志不输出密钥 | Go `crypto`、`middleware`、`engineproc` |
| R01 | 新功能记录模板 | `ID / 功能入口 / 测试数据 / 操作步骤 / 预期成功 / 失败或取消 / 自动测试或桌面证据`。例如新增导出格式，导出样例并打开核对内容，取消时不落盘 | 同一 PR 提供能复跑的测试或步骤 |
