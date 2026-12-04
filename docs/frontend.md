# 前端开发

生产界面由 Next.js 16 静态导出，运行在 Wails WebView。前端使用 React 19、TypeScript、Tailwind CSS 4 和 next-intl。Node 和 pnpm 版本见 [CI](../.github/workflows/ci.yml) 与 [package.json](../frontend/package.json)。

| 目录 | 内容 |
| --- | --- |
| `frontend/app/(main)/` | 金丹、丹方、道人、论道、模型和设置页面 |
| `frontend/components/` | 页面组件、对话交互和文件导出等 UI |
| `frontend/services/` | API 客户端、类型、SSE 分发 |
| `frontend/messages/` | 简体中文和英文文案 |

详情使用固定路径配查询参数，例如 `/agents/detail?id=<UUID>`、`/recipes/detail?id=<UUID>` 与 `/pills/detail?id=<UUID>`。增加桌面详情入口时，需要验证静态产物中存在对应页面。修改用户可见文案时同步 `zh-CN.json` 与 `en.json`。

## 本地命令

```bash
cd frontend
pnpm install --frozen-lockfile
pnpm dev
pnpm lint
pnpm test
pnpm exec next build --webpack
```

`pnpm dev` 用于界面开发。打包脚本会把 `frontend/out` 复制到 Go 的 WebUI 嵌入目录。可在仓库根目录运行 `bash scripts/check-static-detail-routes.sh` 检查静态详情产物。

## API 与流式对话

统一从 `services/` 调用内置 Go 网关。桌面请求通过客户端附带 `X-Alchemy-Token`。对话生成和续跑采用 HTTP POST 与 SSE。流事件通过 `streamDispatcher.ts` 分发，聊天组件维护运行标识、回复状态和续跑入口。

文件导出通过桌面保存接口写入应用数据目录，显示保存位置并提供 Finder 或资源管理器入口。涉及本地文件、自动更新、窗口行为和 Python 启动的改动，应在真实 Wails 壳中验收。

参见[内部 API](api.md)和[桌面发布说明](deployment/desktop-release.md)。
