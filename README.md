# ctx-box

[![CI](https://github.com/Zenyet/ctx-box/actions/workflows/ci.yml/badge.svg)](https://github.com/Zenyet/ctx-box/actions/workflows/ci.yml)

本地优先的 AI 编码会话浏览器：把散落在各个 agent 自己目录里的对话读出来，统一索引、搜索、阅读，并能把一段历史迁移到另一个 agent 继续。

原生桌面应用（macOS、Windows、Linux），[MyGo](https://github.com/egoist/mygo) + Go，无 Web 前端、无后端服务。会话日志不离开本机。

<img src="resources/icon.png" alt="ctx-box icon" width="96">

## 功能

- **统一归档**：自动发现 10 种 agent 的会话目录，按项目、时间、模型、工具调用统一列表。
- **完整时间线**：逐条阅读 prompt、回答、思考、工具调用与结果、系统事件；支持 Markdown 渲染、代码高亮、按类型过滤、目录跳转。
- **全文搜索**：`⌘K` 在所有会话的 prompt 中搜索，直接跳到命中的那一轮。
- **跨 agent 迁移**：把任意会话写成目标 agent 的原生会话格式（Claude Code、Codex、OMP、Gemini、Copilot、OpenCode），原会话保持不变。
- **复用 prompt**：从任意一轮继续——同 agent 直接 resume，或迁移历史后在新 agent 中打开。
- **账号概览**：只读取本机 CLI / 应用是否已登录，展示账号、套餐和密钥来源，**从不读取或显示 token 本身**。
- **终端集成**：在系统设置里选择终端（Terminal、iTerm、Warp 等），一键在会话所在项目目录打开对应 CLI。
- **安全删除**：删除前先打包备份到数据目录的 `backups/`，再移入废纸篓。
- **外观**：Obsidian / Silver / 跟随系统三套材质主题。
- **界面语言**：English / 简体中文，默认跟随系统，可在设置中切换。
- **可观测性**：Prometheus 指标、OTLP trace、JSON 日志、pprof，全部只监听 `127.0.0.1`。

## 支持的 agent

| Agent | 读取位置 |
|---|---|
| Claude Code | `~/.claude/projects` |
| Codex | `~/.codex/sessions` |
| Gemini CLI | `~/.gemini/tmp` |
| Cursor | `~/.cursor/projects` |
| Antigravity | `~/.gemini/antigravity` |
| OMP | `~/.omp/agent/sessions` |
| Copilot CLI | `~/.copilot/session-state` |
| OpenCode | `~/.local/share/opencode/storage`、`~/Library/Application Support/opencode/storage` |
| Continue | `~/.continue/sessions` |
| Cline / Roo / Kilo | VS Code、Cursor、Windsurf、VSCodium 的 `globalStorage/<extension>/tasks` |

只读取，不修改源会话；迁移和删除是仅有的写操作，且都先备份。

## 工作方式

```mermaid
flowchart LR
  A["Agent 会话日志"] --> B["扫描 + 解析"]
  B --> C["本地索引<br/>~/Library/Application Support/ctx-box"]
  C --> D["列表 / 搜索 / 时间线"]
  D --> E["在终端 resume"]
  D --> F["迁移为新会话"]
  D --> G["删除（先备份）"]
```

## 安装

从 [Releases](https://github.com/Zenyet/ctx-box/releases) 下载对应平台的安装包：

| 平台 | 安装包 |
|---|---|
| macOS 12+ | `ctx-box-<version>.dmg`，拖入 Applications |
| Windows | `ctx-box-setup-<version>-amd64.exe`、`ctx-box-setup-<version>-arm64.exe` |
| Linux | `ctx-box_<version>_amd64.deb` / `_arm64.deb`、`ctx-box-<version>-1.x86_64.rpm` / `-1.aarch64.rpm`、`ctx-box-<version>-linux-<arch>.tar.gz` |

macOS 构建使用 ad-hoc 签名，未经 Apple 公证。首次打开若被 Gatekeeper 拦截，右键选择「打开」，或执行：

```bash
xattr -dr com.apple.quarantine /Applications/ctx-box.app
```

Windows 安装包按当前用户安装到 `%LOCALAPPDATA%\Programs\ctx-box`，无需管理员权限；未签名，SmartScreen 会提示。

Linux 包只依赖 GTK 3（原生 UI，不需要 WebKitGTK）。Debian/Ubuntu 用 `sudo apt install ./ctx-box_<version>_amd64.deb`，Fedora 用 `sudo dnf install ./ctx-box-<version>-1.x86_64.rpm`；或把 `install.sh` 与 `ctx-box-<version>-linux-<arch>.tar.gz` 放在同一目录，运行 `sh install.sh`，无需 root，安装到 `~/.local`。

## 快捷键

| 快捷键 | 动作 |
|---|---|
| `⌘K` | 搜索 prompt |
| `⌘R` | 重新扫描 |
| `⌘⇧M` | 迁移当前会话历史 |
| `⌘,` | 打开设置 |
| `Esc` | 关闭搜索 |

## 开发

需要 Go 1.27+、macOS。MyGo CLI 由 `go.mod` 的 tool 指令固定，无需单独安装：

```bash
go tool mygo dev      # 开发模式，热重载
go test ./...         # 测试
go tool mygo vet .    # vet + native UI 生命周期检查
```

## 打包

```bash
go tool mygo build                          # 当前平台（默认 darwin/arm64）
go tool mygo build -platform darwin/universal
go tool mygo build -platform windows/amd64,windows/arm64,linux/amd64,linux/arm64
```

产物在 `build/<platform>/`：

- macOS：`ctx-box.app`、`ctx-box-<version>.dmg`
- Windows：`ctx-box.exe`、`ctx-box-setup-<version>-<arch>.exe`（需要 NSIS：`brew install makensis` 或 `apt install nsis`）
- Linux：`ctx-box`、`ctx-box-<version>-linux-<arch>.tar.gz`、`install.sh`、`.deb`、`.rpm`、`PKGBUILD`

MyGo 无需 cgo，可从任意平台交叉编译所有目标。体积上：`mygo.json` 的 `resourcesExclude` 不重复打包已内嵌/生成的 `icon.png` 与 `brand/`；`linux.webview: false` 让 Linux 包只依赖 GTK 3，不再拉入 WebKitGTK。Go 二进制已由 `mygo build` 用 `-s -w -trimpath` 剥离符号与调试信息。

版本号在 `mygo.json` 的 `version`，同时与 `view_settings.go` 的 `appVersion`、`obs.go` 的 `obsVersion` 保持一致。

## 发布

`.github/workflows/ci.yml` 在 push 到 `main` 和 PR 时跑测试与 vet；`.github/workflows/release.yml` 在推送 `v*` 标签时并行构建 macOS（universal DMG）、Windows（amd64/arm64 安装包）和 Linux（amd64/arm64 的 tar.gz、deb、rpm 及 `install.sh`），并创建 GitHub Release 附带全部产物。

```bash
git tag v0.1.2
git push origin v0.1.2
```

工作流会校验标签与 `mygo.json` 的版本一致。需要签名的正式发布，配置 Developer ID 与公证凭据后见 [MyGo 发布文档](https://github.com/egoist/mygo/blob/main/docs/github-actions.md)。

## 可观测性

```bash
go run .                                  # metrics/pprof: 127.0.0.1:9464
CTX_BOX_TRACES=1 go run .                 # 同时导出 OTLP trace
docker compose -f deploy/observability/docker-compose.yml up -d
open http://localhost:3000                # Grafana, admin/admin
```

指标目录、trace span 与排障见 [docs/observability.md](docs/observability.md)。

## 项目结构

| 文件 | 职责 |
|---|---|
| `main.go` | 应用入口、窗口 |
| `app.go` | 视图状态与动作 |
| `view*.go` | 侧栏、会话列表、详情时间线、设置、浮层 |
| `scan.go` | 扫描、索引、搜索、删除、备份 |
| `registry.go` | agent 注册表与路径发现 |
| `parse_*.go` | 各 agent 的会话解析器 |
| `migrate.go` | 写出目标 agent 的原生会话 |
| `auth.go` | 本机登录状态检测（不读取密钥值） |
| `obs*.go` | 指标、trace、日志 |
| `theme.go` / `icons.go` | 材质主题与图标 |
| `locales/` | 界面文案翻译（English / 简体中文） |
