# 桌面安装、升级与排障

炼丹炉通过 Wails 桌面安装包交付。安装包包含 Next.js 界面、Go 网关和 Python 引擎。用户无需单独安装 Python、Node.js 或数据库。

## 安装与升级

从 [GitHub Releases](https://github.com/mindaxis-ai/alchemy-furnace/releases/latest) 下载对应资产。

| 平台 | 安装步骤 |
| --- | --- |
| macOS Apple Silicon | 打开 `AlchemyFurnace-mac-arm64.dmg`，将「炼丹炉」拖到「应用程序」 |
| macOS Intel | 打开 `AlchemyFurnace-mac-x64.dmg`，将「炼丹炉」拖到「应用程序」 |
| Windows x64 | 运行 `AlchemyFurnace-Setup.exe`，按安装器步骤完成 |

Release 同时提供 macOS 更新用 ZIP、`checksums.txt` 与 `release-manifest.json`。签名与公证状态见对应 Release 和[打包说明](deployment/desktop-release.md)。

启动后可在「设置 → 关于」检查更新。macOS 更新器校验下载包后替换应用并自动重启。Windows 由安装器接管替换和重启。若 macOS 从 DMG 直接运行导致原位更新失败，退出后从「应用程序」中的副本启动。

## 数据、备份与配置

| 系统 | 默认数据目录 |
| --- | --- |
| macOS | `~/Library/Application Support/AlchemyFurnace` |
| Windows | `%APPDATA%\AlchemyFurnace` |

SQLite 数据库、加密所需的 `secret.key`、日志和导出文件都位于数据目录。备份时先完整退出应用，再复制整个目录。恢复前也先退出应用，并保留恢复前目录的副本。升级涉及金丹库存旧数据时，参见[库存迁移手册](operations/pill-inventory-upgrade.md)。

在「设置」中管理模型供应商、Base URL、API Key 与模型。API Key 加密保存在本地。不要公开日志全文、数据库、`secret.key` 或含凭证的配置。

## 排障

- **Python 无法启动**：先确认安装包与 CPU 架构匹配。检查数据目录的 `logs/python.log` 和 `logs/app.log`。遇到 `exec format error` 时，记录软件版本和机器架构，再核对安装包来源。
- **模型请求失败**：检查当前道人选用的模型、提供商、Base URL、API Key 和网络；应用启动成功与模型连通是两项独立检查。
- **Skill 已导出但找不到文件**：桌面端保存到数据目录的 `exports/`。点击「打开文件夹」会在 Finder 或资源管理器中定位文件。
- **定时任务未运行**：检查预定时间、设备时区和任务状态，确认应用当时仍在运行。需要批准的外部工具动作会停在待确认状态。

## 开发和验收

浏览器、Go `serve` 与 Docker Compose 用于开发和诊断。交付验收使用实际 Wails 应用。隔离测试可为应用设置绝对路径 `ALCHEMY_DESKTOP_DATA_DIR`；自动重启后再次核对新进程沿用测试目录。平台打包、更新和发布验收见[发布说明](deployment/desktop-release.md)与[平台测试矩阵](deployment/desktop-platform-test-matrix.md)。
