# Portal

Portal 是一个纯 Go 编写的 macOS / Linux / Windows 桌面工作台，把「本地项目」相关的日常操作收拢到一个窗口里：
项目收藏与概览、任务运行、Git 浏览、文档编辑预览、服务器 SSH / rsync 部署、账号库、加密保险库，
以及备份到坚果云（WebDAV）与内置自动更新。

界面基于 [mygo](https://github.com/egoist/mygo) 的原生桌面 UI，全程零 cgo，可直接交叉编译。

## 功能一览

| 模块 | 说明 |
| --- | --- |
| 项目管理 | 收藏本地目录、按所有者分组、置顶与拖拽排序、标签、备注、探测框架与分支 |
| 任务 | 在项目目录执行命令，实时输出、停止（终止整个进程树）、运行记录 |
| Git | 分支列表、提交历史、搜索、常用操作 |
| 文档 | 项目内 Markdown 文件列表与编辑 / 预览 |
| 服务器 | 服务器资产、连接测试、终端、密钥凭据、服务器面板、rsync 同步与部署记录 |
| 账号 | 账号库与项目内账号页，支持多凭据、密码写入钥匙串、引用计数 |
| 保险库 | 主密码解锁，凭据密文存储，备份文件只含密文 |
| 备份 | 手动 / 自动备份到坚果云，保留最近 7 份，支持恢复与旧版明文备份兼容 |
| 更新 | 基于 mygo updater 的检查、下载与安装，发布说明取自 CHANGELOG |

## 快速开始

```bash
make help      # 列出全部指令
make dev       # 开发模式（热重载）
make run       # 构建后立即运行
make build     # 只构建到 bin/portal
```

依赖 Go（版本见 `go.mod`）与 `go tool mygo`（已由 `go.mod` 的 `tool` 指令锁定，无需额外安装）。

Linux 运行时需要 GTK 3 与 WebKitGTK（mygo 以纯 Go 动态加载，无需 cgo）：

```bash
# Debian / Ubuntu
sudo apt install libgtk-3-0 libwebkit2gtk-4.1-0 libnotify-bin libsecret-tools xdg-utils
# Fedora
sudo dnf install gtk3 webkit2gtk4.1 libnotify libsecret xdg-utils
```

其中 `libsecret-tools` 提供密码存储所需的 `secret-tool`，`libnotify-bin` 提供任务完成通知的
`notify-send`，`xdg-utils` 提供打开目录 / 链接的 `xdg-open`；缺失时对应功能会降级或提示。

Windows 10 / 11（x64）无需额外运行时：

- 任务命令经 `cmd.exe` 执行，输出按 UTF-8 解码，停止时结束整棵进程树；
- 打开目录 / 链接使用系统默认程序，终端与编辑器自动探测 Windows Terminal、PowerShell、cmd、
  VS Code、Cursor 等；
- 密码由 DPAPI 按当前用户加密后保存在 `%AppData%\Portal\secrets`；
- 远端命令与部署使用系统自带的 OpenSSH 客户端（「设置 → 应用 → 可选功能」里的
  OpenSSH Client），上传仍需额外安装 `rsync`（Git for Windows、cwRsync 或 WSL 均可），
  缺失时部署会明确提示缺少哪个命令。

## 命令行（portalctl）

`portalctl` 不启动桌面窗口，适合在终端或脚本中查询 Portal 数据、运行任务和预检部署。
Portal CLI 本身不读取钥匙串；默认使用系统配置目录下的 Portal 数据，也可以通过全局参数
`--data-dir DIR` 指定其他数据目录。

```bash
make cli                 # 构建到 bin/portalctl
bin/portalctl --help
```

以下示例假设 `bin` 已加入 PATH；未加入时可将 `portalctl` 替换为 `bin/portalctl`。

### 只读查询

```bash
portalctl projects list
portalctl servers list
portalctl tasks list --project <项目ID>
portalctl deploy history --project <项目ID> --server <服务器ID> --limit 20

# 列表输出 JSON，空结果为 []
portalctl --json projects list
portalctl --json tasks list --project <项目ID>
```

只读查询不会修改、修复或备份数据文件，也不会创建锁文件。

### 运行任务

```bash
portalctl task run <项目> <任务>
portalctl task run <项目> <任务> --timeout 30s
portalctl --json task run <项目> <任务>
portalctl --data-dir /path/to/portal-data task run demo build
```

- `<项目>` 支持项目 ID 或唯一名称；`<任务>` 支持任务 ID 或项目内唯一名称。ID 精确匹配优先，
  名称重复时会提示改用 ID。
- 命令始终在前台等待结束。`--wait` 仅用于显式表达等待；不支持 `--wait=false` 后台运行。
- `--timeout` 使用 Go duration（如 `30s`、`5m`），默认 `0` 表示不超时，不能为负数。
- 任务工作目录、环境变量、重试和历史裁剪规则与桌面端一致；每次尝试写一条 `history.json`，
  不会无条件重写 `portal.json`。
- 实时日志写入 stderr。文本模式的最终摘要写入 stdout；JSON 模式的 stdout 只有一个结果对象，
  包含 `projectId`、`taskId`、`status`、`code`、`attempts`、`startedAt`、`endedAt`、
  `timedOut`、`canceled` 等字段。

任务运行期间会持有数据锁。**Portal App 运行时会拒绝 CLI 写操作，请先退出 Portal。**
另一个 `portalctl` 持有写锁时，默认最多等待 10 秒，可用 `--lock-timeout` 调整，例如
`--lock-timeout 30s` 或 `--lock-timeout 0`（只尝试一次）；等待可被 Ctrl-C / SIGTERM 取消。
锁由操作系统在进程退出后释放，锁文件存在本身不代表仍有进程持锁。

退出码约定：

| 退出码 | 含义 |
| --- | --- |
| `0` | 成功 |
| 任务原退出码 | 任务非零退出时原样返回；无法映射时返回 `1` |
| `124` | 任务整体超时 |
| `130` | Ctrl-C / SIGTERM 取消，包括等待锁或重试期间取消 |
| `1` | 数据、锁等待、历史保存或输出错误 |
| `2` | 参数错误，或调用尚未开放的真实部署 |

### 部署预检

```bash
portalctl deploy <服务器> --project <项目> --dry-run
portalctl --json deploy <服务器> --project <项目> --dry-run
```

`--project` 必须显式提供，项目和服务器均支持 ID 或唯一名称。预检会校验项目引用、Host、
远端目录和本地源目录，并输出与 GUI 一致的 `release` / `current` 路径及构建、准备、上传、
切换、发布、健康检查和清理阶段；高风险策略只展示项目配置中的真实值，不提供命令行覆盖。

`--dry-run` 完全只读：不执行本地构建，不连接 SSH，不创建远端目录，不上传、不切换版本、
不执行 post/health/prune，也不写部署历史，因此 Portal App 运行时也可以使用。

**真实部署尚未开放。** 不带 `--dry-run` 的 `deploy` 会以退出码 `2` 拒绝，不会产生远端副作用。

> 锁只约束新版 Portal App 与 `portalctl`。旧版 App 不识别锁文件，新旧版本同时运行仍可能
> 互相覆盖数据；CLI 写入后也不会通过 IPC 或热重载自动刷新已经运行的 App。

## 质量检查

```bash
make check          # 格式校验 + go vet + 全量测试
make test           # go test -count=1 ./...
make test-race      # 带数据竞争检测（较慢）
make deps           # 分层依赖方向（depguard，规则见 .golangci.yml）
make lint           # golangci-lint（规则见 .golangci.yml，需自行安装）
make cover-check    # 覆盖率（统计 internal 全部包）并要求总覆盖率不低于 85%
make cover-packages # 每个 internal 包的覆盖率清单
make ci             # CI 入口：格式 + vet + 依赖方向 + lint + 覆盖率阈值
make hooks          # 启用 .githooks（提交前 fmt-check + vet，推送前 test + deps）
```

`make lint` 需要本机安装 golangci-lint：

```bash
go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest
```

覆盖率统一用 `-coverpkg=./internal/...` 口径，避免「包只被其他包的测试覆盖就显示 0%」的误判。
阈值由 `Makefile` 的 `COVER_MIN` 控制，可在命令行覆盖：`make cover-check COVER_MIN=80`。

### 持续集成

GitCode 流水线配置文件是 [.gitcode/workflows/ci.yml](.gitcode/workflows/ci.yml)，触发后依次执行
`make doctor`、`fmt-check`、`vet`、`lint`、`cover-check`，与本地 `make ci` 等价。

GitCode 官方托管资源池目前只有 `ubuntu-latest` / `euler-latest`，没有 macOS，而本项目的
macOS 签名与 dmg 打包只能在 macOS 上完成，因此流水线跑在**自建 Runner** 上，标签为
`[self-hosted, macOS, arm64]`（Linux 构建可直接在 ubuntu Runner 上执行 `make check`）：

1. 在 macOS 机器上注册 GitCode 自建 Runner，标签填写 `macOS` 与对应架构（`arm64` 或 `x64`）；
2. 该机器需安装 Go（版本见 `go.mod`）、`go tool mygo` 可用的 Go 环境，以及 golangci-lint；
3. Runner 未注册前，流水线任务会一直排队，不会失败也不会执行。

`.github/workflows/ci.yml` 保留给 GitHub 侧镜像仓库使用，GitCode 不读取该目录。

## 打包与发布

```bash
make package   # 生成本机签名的各平台安装包到 release/<版本>
make bump      # 升级版本号并更新 CHANGELOG（只改文件）
make release   # 打包并上传到 GitCode 发行版
```

版本号唯一来源是 `mygo.json` 的 `version`；详细流程见 [构建与发布](docs/build-and-release.md)。

## 目录结构

```
cmd/portal/             桌面 App 入口：注册更新插件、创建窗口、装配 shell.App
cmd/portalctl/          命令行入口：信号处理、参数传递与退出码
internal/cli            portalctl 参数解析、锁内加载、输出与命令适配
internal/deploy         GUI/CLI 共享的部署目标、路径与阶段计划
internal/domain         纯数据模型（项目、任务、服务器、账号、部署、保险库）
internal/storage        portal.json 读写、跨进程锁、备份与恢复、导出、凭据引用
internal/service        跨存储的业务编排（项目、任务、部署、备份、保险库、更新）
internal/platform       与 UI 无关的系统能力（见下）
internal/ui/shell       应用外壳：App、路由、页面与交互逻辑
internal/ui/pages       纯展示结构（设置页结构、窗口条）
internal/ui/widget      自绘控件（按钮、玻璃底、表单栅格、空态等）
internal/ui/design      设计令牌与配色
scripts/                构建、打包、发布脚本
.githooks/              提交与推送前的检查钩子（make hooks 启用）
```

`internal/platform` 下按能力拆分，互不依赖业务：

```
dock/     用文件管理器 / 默认程序打开路径
docs/     文档目录扫描与 Markdown 渲染
exec/     子进程执行、输出清洗、进程组终止
gitx/     git 命令封装
keychain/ 钥匙串与保险库加解密
remote/   SSH 远端执行与 rsync 同步
text/     文本处理（对齐、截断等）
webdav/   坚果云 WebDAV 客户端
```

分层与依赖规则见 [架构说明](docs/architecture.md)。

## 约定

- 代码格式：gofmt（`make fmt`）；提交前跑 `make check`（`make hooks` 可自动执行）。
- 分层依赖：只允许自上而下，`make deps` 用 depguard 机器校验，规则见 `.golangci.yml`。
- 注释：导出标识符需有中文注释，函数注释包含参数、返回值与错误说明。
- 提交信息：`<类型>: <简短描述>`，例如 `fix: 任务停止时终止整个进程组`。
- 新增功能必须带单元测试；UI 逻辑优先用 `ui.Tester` 做无头断言。

完整开发约定见 [参与开发](CONTRIBUTING.md)。

## 相关文档

- [参与开发](CONTRIBUTING.md)
- [架构说明](docs/architecture.md)
- [架构设计文档](docs/architecture-design.md)
- [构建与发布](docs/build-and-release.md)
- [Liquid Glass 背景](docs/liquid-glass.md)
- [更新日志](CHANGELOG.md)
