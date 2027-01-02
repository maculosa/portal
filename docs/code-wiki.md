# Portal Code Wiki

> 适用代码版本：`mygo.json` → `1.7.3`（数据结构 `Version = 2`，备份格式 `BackupVersion = 4`）
> 文档生成日期：2026-11-17
> 面向读者：新加入的开发者、维护者、需要理解模块边界的二次开发者

本文是 Portal 仓库的完整代码导读：从项目定位、目录结构、分层规则，到领域模型、持久化、平台能力、
界面组织与核心业务流程，最后给出关键类型/函数速查、扩展指南与测试策略。

---

## 目录

1. [项目概览](#1-项目概览)
2. [运行方式与工程命令](#2-运行方式与工程命令)
3. [仓库结构](#3-仓库结构)
4. [整体架构与依赖规则](#4-整体架构与依赖规则)
5. [领域模型（internal/domain）](#5-领域模型internaldomain)
6. [持久化层（internal/storage）](#6-持久化层internalstorage)
7. [服务层（internal/service）](#7-服务层internalservice)
8. [平台能力层（internal/platform）](#8-平台能力层internalplatform)
9. [界面层（internal/ui）](#9-界面层internalui)
10. [核心业务流程](#10-核心业务流程)
11. [关键类型与函数速查](#11-关键类型与函数速查)
12. [依赖关系汇总](#12-依赖关系汇总)
13. [扩展指南](#13-扩展指南)
14. [测试策略与质量门禁](#14-测试策略与质量门禁)
15. [已知约束与排障提示](#15-已知约束与排障提示)

---

## 1. 项目概览

### 1.1 定位

Portal 是一个**纯 Go 编写的本地优先桌面工作台**，把「本地项目」相关的日常操作收敛到一个窗口里：

- 项目收藏与概览、标签、归属、备注
- 在项目目录执行命令（实时输出、停止、定时、重试、分组、批量运行）
- Git 分支与提交浏览
- 项目内 Markdown 文档编辑与预览、全局正文搜索
- 服务器资产库、SSH 远端命令、rsync 部署与部署历史
- 账号库、应用内网页窗口、密码自动填充
- 本地加密密码库（保险库）
- 坚果云（WebDAV）备份与恢复
- 基于 mygo updater 的自动更新

它不是截图工具，也不与 `kacha` 项目混淆；核心差异化是**本地文件夹锚点 + 命令运行 + SSH/部署 + 凭据管理**。

### 1.2 功能矩阵

| 模块 | 主要能力 | 关键入口 |
| --- | --- | --- |
| 项目 | 收藏本地目录、按归属分组、置顶、拖拽排序、标签、备注、探测框架与分支 | `internal/ui/shell/sidebarproject.go`、`probe` |
| 任务 | 执行命令、输出流、停止进程树、分组、排序、定时、重试、批量运行、历史 | `internal/ui/taskstate/controller.go` |
| Git | 分支列表、提交历史、搜索、增量加载、提交详情 | `internal/ui/gitstate/controller.go` |
| 文档 | Markdown 文件列表、编辑/预览、冲突检测、全局搜索 | `internal/ui/docstate/controller.go` |
| 服务器 | 资产信息、面板、连接测试、终端、远端命令、部署、批量部署、回滚 | `internal/ui/remotestate/controller.go`、`serverstate` |
| 账号 | 全局账号库、多凭据、项目引用、钥匙串密码、自动填充 | `internal/ui/accountstate/controller.go` |
| 密码库 | 主密码解锁、Argon2id + AES-GCM 密文、自动锁定、钥匙串托管 | `internal/platform/keychain/vault.go` |
| 备份 | 坚果云 WebDAV 上传/恢复、保留 7 份、密文凭据、旧格式兼容 | `internal/ui/shell/backup/controller.go` |
| 更新 | 检查、下载、安装、重启（mygo updater） | `internal/service/update.go`、`cmd/portal/main.go` |

### 1.3 技术栈与平台

| 项 | 值 |
| --- | --- |
| 语言 | Go（`go.mod` 声明 `go 1.27.3`） |
| 模块路径 | `cc.banmao.portal/portal` |
| 桌面框架 | `github.com/egoist/mygo v0.8.0`（`go tool mygo` 已锁定） |
| 直接依赖 | `golang.org/x/crypto`（Argon2id）、`golang.org/x/image`、`golang.org/x/sys` |
| cgo | 全项目零 cgo（`CGO_ENABLED=0`），可交叉编译 |
| 目标平台 | macOS、Linux、Windows 10/11 |
| 数据目录 | `mygo.App.Path(mygo.PathUserData)` |
| 打包 | `go tool mygo build` + `scripts/package.sh` + `scripts/release.sh` |

### 1.4 代码规模（不含测试）

| 层/目录 | 文件数 | 行数 |
| --- | ---: | ---: |
| `cmd/portal` | 3 | 130 |
| `internal/domain` | 6 | 1,012 |
| `internal/storage` | 8 | 2,122 |
| `internal/service` | 6 | 484 |
| `internal/platform` | 29 | 5,031 |
| `internal/ui/shell` | 84 | 12,108 |
| `internal/ui/pages` | 57 | 8,948 |
| `internal/ui/*state`（10 个状态包） | 20 | 6,789 |
| `internal/ui/design` | 6 | 985 |
| `internal/ui/widget` | 9 | 1,147 |
| `internal/ui/exec` | 2 | 219 |
| `internal/ui/icon` | 1 | 32 |

测试文件共 114 个，覆盖核心业务、进程执行、持久化与界面无头渲染。

---

## 2. 运行方式与工程命令

### 2.1 环境依赖

**通用**

- Go（版本见 `go.mod`）
- `go tool mygo`：由 `go.mod` 的 `tool` 指令提供，无需单独安装

**macOS**

- 无额外运行时；打包签名使用钥匙串里的自签名证书 `Portal Dev`，缺失时依次降级到
  Apple Development 或 ad-hoc

**Linux**

```bash
# Debian / Ubuntu
sudo apt install libgtk-3-0 libwebkit2gtk-4.1-0 libnotify-bin libsecret-tools xdg-utils

# Fedora
sudo dnf install gtk3 webkit2gtk4.1 libnotify libsecret xdg-utils
```

- `libsecret-tools` 提供 `secret-tool`（密码存储）
- `libnotify-bin` 提供 `notify-send`（任务通知）
- `xdg-utils` 提供 `xdg-open`（打开目录/链接）

**Windows 10/11 (x64)**

- 无额外运行时
- 任务经 `cmd.exe` 执行，输出按 UTF-8 解码，停止时结束整棵进程树
- 密码使用 DPAPI 加密后保存在 `%AppData%\Portal\secrets`
- 远端命令使用系统 OpenSSH Client；上传需要额外安装 `rsync`（Git for Windows、cwRsync 或 WSL），
  缺失时给出明确中文提示

### 2.2 常用命令

| 命令 | 作用 |
| --- | --- |
| `make help` | 列出全部指令 |
| `make dev` | mygo 开发模式（热重载） |
| `make run` | 构建并运行 |
| `make build` | 构建到 `bin/portal`（macOS 自动签名） |
| `make test` | `go test -count=1 ./...` |
| `make test-race` | 数据竞争检测（较慢） |
| `make check` | 格式校验 + `go vet` + 全量测试 |
| `make deps` | 用 depguard 校验分层依赖方向 |
| `make lint` | golangci-lint v2（需自行安装） |
| `make cover-check` | 跨包覆盖率统计并要求总覆盖率 ≥ 85% |
| `make ci` | 格式 + vet + 依赖方向 + lint + 覆盖率阈值 |
| `make hooks` | 启用 `.githooks`（提交前 fmt + vet，推送前 test + deps） |
| `make package` | 打包各平台安装包到 `release/<版本>` |
| `make bump` | 升级版本号并更新 `CHANGELOG.md`（只改文件） |
| `make release` | 打包并发布到 GitCode（安装包）与 GitHub Releases（应用内自动更新源） |
| `make notes` | 输出上次 tag 以来的变更草稿 |
| `make cross` | 纯 Go 交叉编译验证多平台可编译性 |
| `make clean` | 清理构建产物与覆盖率报告 |

版本号唯一来源是 `mygo.json` 的 `version`；`Makefile` 中的 `VERSION` 从该文件读取。

### 2.3 启动流程

入口文件：[cmd/portal/main.go](../cmd/portal/main.go)

```text
main()
 ├─ mygo.Use(native.New(... zh-Hans))     注册内置更新插件（原生 UI，简体中文）
 └─ mygo.App.WhenReady(func())
     ├─ mygo.App.Path(PathUserData)       取用户数据目录
     ├─ shell.New(dir)                    加载 storage.Store 并装配 App
     ├─ app.SetUpdateCheck(updater.CheckForUpdates)
     ├─ app.ApplyStoredTheme()            创建窗口前应用上次外观
     ├─ app.NeedsOnboarding()             是否首次启动
     ├─ mygo.NewWindow(...)               1200×800 / 最小 960×640 / 隐藏标题栏 / 透明
     │    └─ Content: ui.View(app.View)
     ├─ app.SetWindow(win)
     ├─ win.OnClosed(app.MainWindowClosed)
     ├─ app.StartAutoBackup()             坚果云自动备份检查循环
     ├─ app.StartVaultAutoLock()          密码库闲置自动锁定循环
     ├─ app.StartTaskScheduler()          任务定时运行检查循环
     ├─ win.OnFileDrop(app.OnFileDrop)    拖入文件夹即添加项目
     ├─ mygo.App.SetMenu(app.Menu())      原生菜单
     ├─ mygo.App.OnQuit(app.Flush)        退出前落盘
     └─ 首次启动 ? app.ShowOnboardWindow() : win.OnReadyToShow(win.Show)
```

窗口材质选择：`liquidGlassVibrancy()` 在 macOS 26+ 使用 `VibrancyGlass`，更早系统使用
`VibrancySidebar`（避免 mygo 将玻璃降级成近乎不透明的 popover 材质）。

### 2.4 运行期后台循环

| 循环 | 启动方法 | 行为 |
| --- | --- | --- |
| 自动备份 | `StartAutoBackup()` | 开启「每天自动备份」且当天未成功备份时上传；未配置时跳过 |
| 密码库自动锁定 | `StartVaultAutoLock()` | 超过闲置分钟数（默认 5）后锁定；未创建密码库时跳过 |
| 任务定时运行 | `StartTaskScheduler()` | 到点运行任务；仅在应用运行期间生效，应用退出后停止 |

三者都是「每次检查不满足条件就跳过」，不会常驻后台进程。

### 2.5 质量门禁与 CI

- 本地：`make check` / `make ci`
- 覆盖率口径：`-coverpkg=./internal/...`，阈值 `COVER_MIN ?= 85`
- 分层依赖：`.golangci.yml` 的 depguard，`make deps` 失败即阻断
- CI：
  - GitCode：`.gitcode/workflows/ci.yml`，依次 `make doctor`、`fmt-check`、`vet`、`lint`、`cover-check`
  - GitHub 镜像：`.github/workflows/ci.yml`
  - macOS 签名与 dmg 打包需要 macOS，CI 使用标签 `[self-hosted, macOS, arm64]` 的自建 Runner

### 2.6 打包与发布

```bash
make bump                    # 改 mygo.json 版本 + 写 CHANGELOG
make package                 # 产物到 release/<版本>
make release                 # 打包并发布：GitHub 更新草稿 → GitCode 安装包 → GitHub 发布 latest
```

脚本职责：

| 脚本 | 职责 |
| --- | --- |
| `scripts/build.sh` | 构建并签名本机可执行文件，产物放 `bin/` |
| `scripts/package.sh` | 调 `go tool mygo build` 生成各平台安装包，macOS 校验签名并在 dmg 内附首次打开说明 |
| `scripts/release.sh` | 组织发布流程、校验 tag 与凭据 |
| `scripts/publish-gitcode.sh` | 上传安装包到 GitCode 发行版（排除 macOS 更新归档与脚本，同名只传一份） |

注意：

- 自签名安装包首次打开会被 Gatekeeper 拦截，dmg 内附带 `resources/首次打开说明.txt`
- macOS 打包签名必须在交互前台终端执行（后台会丢失钥匙串会话上下文）
- 未安装 `makensis` 时 Windows 产物退化为免安装 `Portal.exe`，不阻断发版

### 2.7 首次启动与日常运行（详细）

#### A. 环境自检

在仓库根目录执行：

```bash
go version                 # 应满足 go.mod 中的 go 1.27.3
go tool mygo version       # 应输出 mygo v0.8.0（由 go.mod 的 tool 指令提供）
make doctor                # 检查 Go、mygo、GitCode 令牌与签名身份
```

`make doctor` 是只读检查，不会修改任何文件。签名身份缺失不影响开发运行，只影响分发包。

#### B. 首次启动

```bash
make run
```

执行过程：

1. `scripts/build.sh` 编译 `./cmd/portal`，产物为 `bin/portal`
2. macOS 上按 `SIGN_IDENTITY`（默认 `Portal Dev`）签名；证书缺失时降级到 Apple Development 或 ad-hoc
3. 启动进程，`shell.New(dir)` 从用户数据目录加载 `portal.json`、历史文件与密码库
4. 首次启动 `NeedsOnboarding()` 为真：主窗口先隐藏，弹出引导窗口
5. 引导流程：欢迎 → 选择终端/编辑器 → 添加项目（可跳过）→ 完成
6. 完成或跳过后写入 `Settings.Onboarded = true`，主窗口显示
7. 后台循环开始工作：自动备份、密码库自动锁定、任务定时运行

首次启动会在用户数据目录使用以下文件（后三项在首次产生对应数据时创建）：

```text
portal.json           主数据（不存在时按默认值创建）
history.json          任务运行历史（首次运行任务后创建）
deploy-history.json   部署历史（首次部署后创建）
vault.portalvault     密码库（仅创建密码库后出现）
background*           背景图片（仅设置图片背景后出现）
```

数据目录由 `mygo.App.Path(mygo.PathUserData)` 决定，应用不把数据写进仓库目录。

#### C. 日常开发（热重载）

```bash
make dev
```

- mygo 开发模式监听 Go 源码，修改后自动重新编译并重启窗口
- 数据仍然写入用户数据目录，重启不会丢失项目与设置
- 布局、令牌、页面结构的改动会直接反映到窗口
- 涉及进程执行、钥匙串、签名或平台分支的改动，建议用 `make run` 完整重启后再验证

#### D. 构建后运行

```bash
make build          # 产物：bin/portal
./bin/portal        # 直接运行
```

macOS 上建议始终使用同一签名身份（默认 `Portal Dev`）。系统授权（文件夹访问、钥匙串、
自动化）与签名身份绑定，换身份会导致重复弹窗或旧授权失效。

#### E. 从 IDE 运行

推荐两种方式：

1. 在 IDE 的内置终端执行 `make dev`（开发期首选）
2. 执行 `make build` 后运行 `./bin/portal`

不建议直接 `go run ./cmd/portal`：这种方式没有应用 bundle 与固定签名身份，macOS 的钥匙串、
系统授权与窗口行为可能与正式运行不一致。

#### F. 退出与数据落盘

- 关闭主窗口触发 `win.OnClosed(app.MainWindowClosed)`，设置窗口随之关闭
- 正常退出（⌘Q / 菜单退出）触发 `mygo.App.OnQuit(app.Flush)`：把内存中的变更写回磁盘
- **不要用 `kill -9` 强制结束进程**：未落盘的草稿、备注与设置会丢失
- 应用退出后，任务定时运行、自动备份、密码库自动锁定循环都会停止

#### G. 重置本地状态

需要从零开始时，**移动**用户数据目录而不是直接删除：

```bash
# 先退出应用，再把数据目录改名留档
mv "<用户数据目录>" "<用户数据目录>.bak"
```

- `portal.json` 丢失会以空库启动
- `vault.portalvault` 丢失会无法读取已加密的密码，且无法恢复
- 建议重置前先用「备份与导出」做一次坚果云备份

#### H. 运行检查清单

启动后可依次验证：

1. 左侧项目列表能显示并切换项目
2. 打开「任务」页，运行一个命令，输出实时滚动，停止按钮可用
3. 打开「服务器」页，连接测试返回成功
4. 打开「设置 → 关于 Portal」，版本号与 `mygo.json` 一致
5. 退出应用后重新启动，项目、设置与历史仍然存在

### 2.8 环境变量与构建参数

| 变量 | 默认值 | 作用 |
| --- | --- | --- |
| `CGO_ENABLED` | `0`（Makefile 强制导出） | 保持纯 Go、可交叉编译 |
| `SIGN_IDENTITY` | `Portal Dev` | macOS 签名身份 |
| `VERSION_FILE` | `mygo.json` | 版本号来源 |
| `BUMP` | `patch` | `make bump` 的升级类型 |
| `NEW_VERSION` | 空 | 指定版本号，优先于 `BUMP` |
| `COVER_PKG` | `./internal/...` | 覆盖率统计范围 |
| `COVER_MIN` | `85` | 覆盖率阈值 |
| `CROSS_TARGETS` | `darwin/arm64 darwin/amd64 linux/amd64 linux/arm64 windows/amd64` | `make cross` 目标 |
| `PLATFORMS` | `darwin/amd64,darwin/arm64,windows/amd64,linux/amd64,linux/arm64` | `make package` 目标 |
| `RELEASE_ARGS` | 空 | 透传给发布脚本的参数 |
| `GITCODE_TOKEN` | 空 | GitCode 发行版上传令牌 |
| `GITCODE_TOKEN_FILE` | `~/.config/gitcode/token` | 令牌文件回退位置 |
| `OPEN_CMD` | `open` / `xdg-open` | 本地打开文件/报告的命令 |

### 2.9 启动排障

| 现象 | 可能原因 | 处理 |
| --- | --- | --- |
| `go tool mygo: not found` | Go 版本过低或未读取 `tool` 指令 | 升级 Go，确认 `go.mod` 的 `tool` 行存在，执行 `go mod download` |
| 启动即退出、终端打印错误 | 数据目录不可写、端口/权限异常 | 从终端运行 `./bin/portal` 查看 stderr |
| Linux 窗口空白或 GTK 报错 | 缺少 GTK3 / WebKitGTK | 按 2.1 安装运行库 |
| 密码保存失败 | 缺少 `secret-tool`（Linux） | 安装 `libsecret-tools` |
| 任务结束没有通知 | `notify-send` 缺失或设置里关闭了通知 | 安装 `libnotify-bin`，检查「设置 → 通用 → 任务通知」 |
| Windows 部署提示缺少命令 | 未安装 `rsync` | 安装 Git for Windows、cwRsync 或 WSL |
| macOS 反复请求文件夹权限 | 签名身份变化 | 固定使用 `Portal Dev`，重新构建后重新授权一次 |
| 下载的 dmg 被 Gatekeeper 拦截 | 自签名、未公证 | 按 dmg 内「首次打开说明」放行，或右键打开 |
| 启动提示数据已损坏 | `portal.json` 解析失败 | 应用已备份为 `portal.json.bak`，用坚果云备份恢复 |
| 强制结束后数据丢失 | 未触发退出落盘 | 使用正常退出；重新添加或从备份恢复 |
| 页面显示异常但数据正常 | 背景图片缺失/损坏 | 应用回退默认背景；重新选择图片 |

---

## 3. 仓库结构

### 3.1 顶层目录

```text
cmd/portal/              进程入口：注册更新插件、创建窗口、装配 shell.App
internal/domain/         纯数据模型与纯业务规则（零 IO / 零 UI / 零文件系统）
internal/storage/        portal.json、历史文件、备份、导出、背景图片的读写
internal/service/        跨存储的业务编排（项目、备份、保险库、更新、部署记录）
internal/platform/       与 UI 无关的系统能力
internal/ui/shell/       应用外壳：App、路由、侧栏、页面宿主适配、窗口生命周期
internal/ui/pages/       纯展示结构（每页一个子包，通过 Host 接口回调外壳）
internal/ui/*state/      页面状态与控制器（每个功能域一个子包）
internal/ui/widget/      自绘控件（玻璃底、按钮、表单栅格、空态、焦点环）
internal/ui/design/      设计令牌、配色、背景预设、渐变与裁剪几何
internal/ui/exec/        运行状态与输出缓冲（任务页与服务器页共用）
internal/ui/icon/        内嵌图标资源解析
docs/                    架构、构建发布、Liquid Glass、规格文档
scripts/                 构建、打包、发布脚本
.githooks/               提交与推送前检查钩子
.gitcode/ .github/       CI 流水线
assets/ resources/       图标、引导插画、首次打开说明
release/  build/  bin/   产物目录（不参与开发）
```

### 3.2 平台子包职责

```text
internal/platform/dock/      文件管理器打开、外部程序探测与启动、SSH 终端
internal/platform/docs/      项目 Markdown 扫描、读取、原子写入与冲突检测
internal/platform/exec/      子进程执行、输出清洗、进程组终止
internal/platform/gitx/      git 只读命令封装（日志、分支、详情）
internal/platform/keychain/  系统钥匙串、密码库、凭据路由
internal/platform/remote/    SSH 远端执行与 rsync 同步
internal/platform/text/      链接识别、Markdown 解析、搜索与命令建议
internal/platform/webdav/    坚果云 WebDAV 客户端
```

平台子包互不依赖业务层，也不引用 `storage` / `service` / `ui`。

---

## 4. 整体架构与依赖规则

### 4.1 分层图

```text
┌──────────────────────────────────────────────────────────────────┐
│ cmd/portal/main.go                                               │
│   注册 updater 插件 → 创建窗口 → 装配 shell.App → 启动后台循环     │
└───────────────────────────────┬──────────────────────────────────┘
                                │
┌───────────────────────────────▼──────────────────────────────────┐
│ internal/ui/shell（App）                                          │
│   路由、侧栏、窗口生命周期、宿主适配、提示、快捷键、背景、网页窗口   │
│   ┌──────────────────────────────────────────────────────────┐   │
│   │ ui/pages/*（纯视图）  ←Host 接口←  ui/*state（状态控制器） │   │
│   └──────────────────────────────────────────────────────────┘   │
│   ui/widget（控件） → ui/design（令牌）                            │
└───────┬───────────────────────┬───────────────────────┬──────────┘
        │                       │                       │
┌───────▼────────┐   ┌──────────▼─────────┐   ┌─────────▼─────────┐
│ internal/      │   │ internal/storage   │   │ internal/platform │
│ service        │──▶│ portal.json        │   │ exec / remote /   │
│ 用例编排        │   │ history.json       │   │ keychain / webdav │
│                │   │ deploy-history.json│   │ gitx / docs / dock│
└───────┬────────┘   └──────────┬─────────┘   │ text              │
        │                       │             └─────────┬─────────┘
        └───────────┬───────────┴───────────────────────┘
                    ▼
          ┌──────────────────┐
          │ internal/domain  │  纯模型与纯规则，谁都可以引用
          └──────────────────┘
```

### 4.2 依赖方向规则

| 包 | 允许依赖 | 说明 |
| --- | --- | --- |
| `internal/domain` | 标准库 | 纯结构体、常量与纯函数，零 IO |
| `internal/platform/*` | 标准库、少量第三方 | 每个子包只做一件事，不引用 storage/service/ui |
| `internal/storage` | `domain` | 一致性、迁移、落盘，不做界面判断 |
| `internal/service` | `storage`、`domain`、`platform/keychain` | 跨对象、多步副作用的用例 |
| `internal/ui/pages/*` | `domain`、`platform/*`、`ui/exec`、各 `*state` | 只描述「长什么样」，不引用 `shell` |
| `internal/ui/*state` | `domain`、`platform/*`、`ui/exec` | 页面状态与流程，不引用 `shell` |
| `internal/ui/exec` | `domain`、`platform/*`、`ui` | 任务页与服务器页共用运行状态 |
| `internal/ui/shell` | 以上全部 | 只在本层做界面与交互 |
| `internal/ui/widget` | `design`、`domain` | 通用自绘控件 |
| `internal/ui/design` | 标准库、mygo `ui` | 设计令牌与纯几何/配色计算 |

该表由 `.golangci.yml` 的 depguard 规则机器校验，禁止反向依赖。

### 4.3 装配与依赖注入

`shell.App` 通过 `config` 接收可替换实现，生产环境用系统实现，测试注入内存假实现：

```go
// internal/ui/shell/shell.go
type config struct {
    picker      dock.Picker
    opener      dock.Opener
    prober      dock.Prober
    gitReader   gitx.GitReader
    runner      execpkg.Runner
    docs        docs.DocReader
    remote      remote.RemoteRunner
    sshTerminal remote.SSHTerminal
    secrets     keychain.SecretStore
    sync        remote.SyncEngine
    confirm     confirmFunc
    fileSaver   fileSaver
    imagePicker imagePicker
    appPicker   appPicker
    nutstore    webdav.NutstoreBackend
    settingsWin windowOpener
    terms       []dock.AppChoice
    editors     []dock.AppChoice
    clipboard   clipboardAPI
    notify      notifyFunc
    vaultParams domain.KDFParams
}
```

装配顺序（`newApp`）：

1. 缺省依赖填充系统实现（`dialogPicker`、`gitx.NewGit()`、`execpkg.NewRunner()` 等）
2. 探测终端/编辑器候选（`dock.DetectApps()`）
3. 构造 `service.Core` 与各页面控制器（`gitCtl`、`taskCtl`、`docCtl`、`serverCtl`、`remoteCtl`、
   `accountCtl`、`paletteCtl`、`backupCtl`、`notesCtl`、`shortcutCtl`、`navCtl`、`layoutCtl`、`probeCtl`、`appsCtl`）
4. 初始化剪贴板守卫、通知实现、密码库参数
5. `openVaultAtStartup()`：存在密码库时切到密码库路由（锁定态启动）

测试中通过 `newApp(store, config{...})` 注入假实现，因此绝大多数 UI 逻辑可无头运行。

### 4.4 状态分类

| 类型 | 载体 | 生命周期 | 示例 |
| --- | --- | --- | --- |
| 持久化数据 | `App.store`（`*storage.Store`） | 跨启动 | 项目、服务器、账号、设置、历史记录 |
| 页面会话状态 | 各功能域 `Controller` | 关闭页面即丢弃 | 草稿、页签、搜索词、进行中标记 |
| 一次性提示 | `pending*` / `settingsPending*` | 下一帧消费 | toast、带按钮的操作反馈 |

主窗口与设置窗口各自维护一套 pending 字段，避免两个窗口同时渲染时互相抢提示。

### 4.5 路由即状态

`ui.Router` 的路径决定当前页面：

| 路径 | 页面 | 说明 |
| --- | --- | --- |
| `/` | 欢迎页 | 没有选中项目时显示 |
| `/p/{id}/{tab}` | 项目页 | `tab` ∈ `overview`、`tasks`、`git`、`docs`、`servers`、`accounts` |
| `/p/{id}` | 项目概览 | 缺省页签回落 |
| `/s/{id}` | 全局服务器模块 | `id == "new"` 表示新建 |
| `/accounts/{id}` | 全局账号管理 | `id == "new"` 表示新建 |

页签定义在 `internal/ui/shell/shell.go`：

```go
var (
    tabNames  = []string{"overview", "tasks", "git", "docs", "servers", "accounts"}
    tabLabels = []string{"概览", "任务", "Git", "文档", "服务器", "账号"}
)
```

启动路由 `startPath(store)`：有项目时进入最近打开的项目概览，否则进入欢迎页。

### 4.6 六组宿主契约

`internal/ui/shell/contracts.go` 把页面模块对 `App` 的访问收敛为六组能力，模块只面向接口编写：

| 接口 | 能力 |
| --- | --- |
| `storeHost` | `data() *storage.Store`、`persist() bool` |
| `notifierHost` | 主窗口/设置窗口的成功、警告、错误、带动作提示 |
| `navigatorHost` | `nav() *ui.Router`、`setPageTitle()` |
| `shortcutsHost` | `binding()`、`withKey()`、`buttonTip()` |
| `controlsHost` | `iconButton()`、`iconOnlyButton()`、`primaryIconOnlyButton()`、`askConfirm()`、`asyncRun()` |
| `servicesHost` | `services()` 返回平台服务只读句柄集合 |

```go
type moduleHost interface {
    storeHost
    notifierHost
    navigatorHost
    shortcutsHost
    controlsHost
    servicesHost
}
```

编译期断言保证 `*App` 实现全部契约；任何方法签名改动都会先在这里报错。

---

## 5. 领域模型（internal/domain）

`internal/domain` 是纯数据结构与纯业务规则：零 IO、零 UI、零文件系统，任何层都可以引用。

### 5.1 根文档

```go
// internal/domain/model.go
const Version = 2

type Document struct {
    Version  int       `json:"version"`
    Settings Settings  `json:"settings"`
    Projects []Project `json:"projects"`
    Servers  []Server  `json:"servers,omitempty"`
    Accounts []Account `json:"accounts,omitempty"`
}
```

| 类型 | 文件 | 职责 |
| --- | --- | --- |
| `Document` | `model.go` | `portal.json` 根结构 |
| `Settings` | `model.go` | 应用级设置（外部应用、主题、面板宽度、备份、快捷键、密码库、背景等） |
| `Background` | `model.go` | 窗口背景（预设/纯色/渐变/图片、透明度、暗化、填充方式） |
| `Project` | `project.go` | 本地项目 |
| `ProjectServer` | `project.go` | 项目对服务器的引用与部署参数 |
| `ProjectAccount` | `project.go` | 项目对账号的引用 |
| `Task` / `RunRecord` | `task.go` | 任务定义与运行记录 |
| `Server` / `Panel` / `ServerSpec` | `server.go` | 服务器资产、面板、规格 |
| `Account` / `Credential` | `model.go` | 全局账号与凭据 |
| `DeployConfig` / `DeployRecord` / `DeployStageRecord` | `deploy.go` | 部署参数快照与历史 |
| `KDFParams` | `vault.go` | 密码库 Argon2id 参数 |

### 5.2 实体关系

```text
Document
 ├── Settings
 ├── Project ──┬── Task（内嵌，按用户顺序）
 │             ├── ProjectServer ──▶ Server.ID（全局库）
 │             └── ProjectAccount ─▶ Account.ID（全局库）
 ├── Server ──── Panel（内嵌，密码在钥匙串）
 └── Account ─── Credential（内嵌，密码在钥匙串/密码库）
```

**引用完整性**

- 项目通过 `ProjectServer.ServerID` 引用全局服务器；服务器删除前用 `ServerRefCount` 检查引用数
- 项目通过 `ProjectAccount.AccountID` 引用全局账号；账号删除前用 `AccountRefCount` 检查
- 删除服务器时同步清理：全部项目引用、部署历史、该服务器的 SSH 与面板密码
  （账号上指向该服务器的 `ServerID` 会保留，界面按「服务器缺失」降级展示）
- 删除项目时同步清理：任务历史、部署历史
- 移除引用时同步清理对应部署历史，避免孤儿数据

**ID 规则**

- 所有实体 ID 由 `storage.NewID()` 生成（随机十六进制串）
- ID 一旦生成不随名称、路径变化
- 凭据的钥匙串引用名与 `Credential.ID` 绑定，保存后不再变化

### 5.3 Project / ProjectServer / ProjectAccount

`Project` 关键字段：

| 字段 | 说明 |
| --- | --- |
| `ID` / `Name` / `Path` | 稳定标识、显示名、本地绝对路径（`filepath.Clean` 归一化） |
| `Description` | 一句话描述 |
| `Owner` | 归属，取值来自 `Settings.Owners` |
| `Tags` / `Notes` | 标签与 Markdown 备注 |
| `CreatedAt` / `UpdatedAt` / `LastOpenedAt` / `PinnedAt` | 时间与置顶 |
| `Tasks` | 项目内任务，按用户维护顺序 |
| `Servers` | 项目引用的服务器与部署参数 |
| `Accounts` | 项目引用的账号 |

`ProjectServer` 同时承载**远端目录与部署参数**：

| 字段 | 说明 |
| --- | --- |
| `ServerID` | 指向全局服务器 |
| `Dir` | 本项目在该服务器上的远端目录（覆盖 `Server.Dir`），也是部署目标 |
| `Build` | 本地构建命令，空则跳过 |
| `Source` | 上传内容相对项目根的目录，空表示项目根 |
| `Excludes` | rsync `--exclude` 规则 |
| `DeleteExtraneous` | rsync `--delete`，默认关闭 |
| `Post` | 远端发布后命令 |
| `Health` | 健康检查命令，非 0 退出视为失败 |
| `AutoRollback` | 健康检查失败时自动回滚 |
| `KeepReleases` | 远端保留版本目录数，0 表示不清理 |

`ProjectAccount` 只有 `AccountID` 与 `Dir`（monorepo 子目录）。

### 5.4 Task 与纯业务规则

```go
type Task struct {
    ID              string
    Name            string
    Command         string   // 经 shell 执行，可用管道、&&、内联环境变量
    Dir             string   // 相对项目根，空表示项目根
    Group           string   // 分组名，空表示未分组
    Env             []string // KEY=VALUE
    ScheduleMode    string   // "" / "interval" / "daily"
    ScheduleEvery   int      // 1–10080 分钟
    ScheduleDailyAt string   // "HH:MM"
    RetryCount      int      // 0–10
    RetryDelay      int      // 0–3600 秒
}
```

纯规则函数：

| 函数 | 作用 |
| --- | --- |
| `NormalizeSchedule(draft *Task, everyDraft string) error` | 校验并清理定时配置 |
| `NormalizeRetry(draft *Task, retryDraft, delayDraft string) error` | 校验重试次数与间隔 |
| `ParseDailyAt(at string) (hour, minute int, ok bool)` | 解析 `HH:MM` |
| `ParseEnvLines(text string) []string` | 解析环境变量输入 |
| `GroupEntries(tasks []Task, collapsed map[string]bool) []Entry` | 按分组名升序分段，未分组置末 |
| `MoveInGroup(p *Project, taskID string, delta int) bool` | 组内上移/下移 |
| `Neighbors(tasks []Task, taskID string) (hasPrev, hasNext bool)` | 相邻项判断 |
| `ScheduleDue(task Task, last, now time.Time) (bool, time.Time)` | 是否到点与下次时间 |
| `ScheduleSummary(task Task) string` | 定时摘要文案 |

常量：`MaxRetry = 10`、`MaxRetryDelay = 3600`、`UngroupedTitle = "未分组"`。

`RunRecord` 记录一次运行：项目/任务 ID、任务名与命令快照、开始/结束、状态、退出码、尝试次数、
保留输出行与省略行数。运行状态常量 `RunStatusExited` / `RunStatusStopped`。

### 5.5 Server / Panel / ServerSpec

`Server` 关键字段：

| 字段 | 说明 |
| --- | --- |
| `ID` / `Name` | 稳定标识与显示名 |
| `Host` / `Port` / `User` | SSH 目标（`~/.ssh/config` 别名或 `user@host`） |
| `Dir` | 默认远端工作目录 |
| `Notes` | Markdown 备注 |
| `Panels` | 管理面板（宝塔 / 1Panel / 其他） |
| `Vendor` / `Region` / `Company` / `Tags` | 资产信息 |
| `Spec` | CPU/内存/磁盘/带宽/系统/到期时间，宽松文本 |
| `Status` | `running` / `maintenance` / `stopped` / `retired` |
| `PinnedAt` | 置顶时间 |

`Panel`：`ID`、`Kind`（`bt` / `1panel` / `other`）、`Label`、`URL`、`Account`；
密码不落盘，存系统钥匙串或密码库，引用名见 `PanelSecretRef`。

### 5.6 Account / Credential

```go
type Account struct {
    ID          string
    Name        string       // 服务名，如「前台」「宝塔」
    URL         string       // 域名或地址，可空
    Credentials []Credential
    ServerID    string       // 可关联全局服务器
    PinnedAt    time.Time
}

type Credential struct {
    ID        string
    Account   string
    Notes     string
    SecretRef string // 仅为兼容 v1 迁移数据保留
}
```

密码不落盘：`Credential.SecretRefName()` 返回 `account:<凭据ID>`（v1 旧数据保留原始
`project:<项目ID>:account:<凭据ID>`）。

### 5.7 部署记录

| 类型 | 说明 |
| --- | --- |
| `DeployConfig` | 一次部署的参数快照，供「重试本次部署」原样复现 |
| `DeployStageRecord` | 阶段标识、耗时毫秒、退出码 |
| `DeployRecord` | 状态、失败阶段/退出码/原因、阶段耗时、版本号、git 提交、批次信息、参数快照、输出行 |

状态：`succeeded` / `failed` / `stopped`。
阶段标识：`build` / `prepare` / `sync` / `switch` / `post` / `health` / `prune` / `rollback`。

### 5.8 密码库参数与凭据引用

```go
type KDFParams struct {
    Time      uint32 // 迭代次数
    MemoryKiB uint32 // 内存
    Threads   uint8  // 并行度
}

var DefaultKDFParams = KDFParams{Time: 3, MemoryKiB: 64 * 1024, Threads: 4}
```

`ValidKDFParams` 校验范围。凭据引用名规则：

| 函数/常量 | 结果 |
| --- | --- |
| `SSHSecretRef(serverID)` | `server:<id>:ssh` |
| `PanelSecretRef(serverID, panelID)` | `panel:<serverID>:<panelID>` |
| `Credential.SecretRefName()` | `account:<credentialID>` |
| `NutstoreSecretRef` | `nutstore:password` |
| `keychain.VaultMasterRef` | `vault:master` |

---

## 6. 持久化层（internal/storage）

### 6.1 数据文件布局

数据目录由 `mygo.App.Path(PathUserData)` 决定：

| 文件 | 内容 | 损坏处理 |
| --- | --- | --- |
| `portal.json` | 设置、项目、服务器、账号 | 备份为 `portal.json.bak`，以空库启动并提示 |
| `history.json` | 任务运行历史 | 备份为 `history.json.bak`，空历史继续 |
| `deploy-history.json` | 部署历史 | 备份为 `deploy-history.json.bak`，空历史继续 |
| `portal.json.pre-restore.bak` | 恢复前的本地兜底副本 | 只保留最近一次 |
| `vault.portalvault` | 本地加密密码库 | 只报错，不覆盖 |
| `background` / `background-*` | 窗口背景图片与历史版本 | 缺失时回退默认背景 |

历史文件独立存储，避免长期运行输出把主数据文件撑大。

### 6.2 Store 结构与加载

```go
type Store struct {
    dir           string
    doc           domain.Document
    history       historyDocument
    deployHistory deployHistoryDocument
    warning       string // Load 时的非致命问题，供界面提示
}
```

`Load(dir)` 的顺序：

1. 初始化空文档
2. `loadHistory(dir)`：读取任务历史（失败不阻断）
3. `loadDeployHistory(dir)`：读取部署历史（失败不阻断）
4. 读取 `portal.json`
   - 不存在：首次启动，返回默认空库
   - 读取失败（权限等）：返回 error
   - 解析失败：`recoverCorrupt` 备份损坏文件，以空库启动并写 `warning`
5. `migrateV1(data)`：v1 账号迁移到全局账号库
6. `migrateLinkSettings(data)`：兼容旧版链接打开设置
7. `applyDefaults()`：补默认值

变更方法**只改内存**，调用方在合适时机调用 `Save` / `SaveHistory` / `SaveDeployHistory` 落盘。
`writeFileAtomic` 负责「临时文件 + 重命名」的原子写入。

### 6.3 数据迁移

| 迁移 | 说明 |
| --- | --- |
| v1 → v2 | 账号从项目内提升为全局账号库，项目只保留 `ProjectAccount` 引用 |
| 链接设置 | 旧版只有一个链接开关，新版本拆成「打开域名」与「打开面板」两个独立开关 |

`Version` 写入 `portal.json`，读取时按版本判断。未知更高版本的数据不会被静默覆盖。

### 6.4 Store 主要 API

| 分组 | 方法 |
| --- | --- |
| 设置 | `Settings()`、`SetTheme`、`SetAccentColor`、`SetBackground`、`SetBackgroundHistory`、`SetShortcut`、`SetSidebarWidth`、各面板宽度、`SetVaultAutoLockMinutes`、`SetVaultKeychainCustody`、`SetTaskNotify`、`SetLinksInBrowser`、`SetAutoFillPassword`、`MarkBackupAttempt` |
| 归属 | `Owners`、`AddOwner`、`RemoveOwner`、`OwnerUsage` |
| 项目 | `Projects`、`ByID`、`ByPath`、`Add`、`Remove`、`Update`、`PinProject`、`UnpinProject`、`SetProjectOrder`、`Bump`、`Touch` |
| 服务器 | `Servers`、`ServerByID`、`AddServer`、`UpdateServer`、`RemoveServer`、`ServerRefCount`、`PinServer`、`UnpinServer`、`SetServerOrder` |
| 账号 | `Accounts`、`AccountByID`、`AddAccount`、`UpdateAccount`、`RemoveAccount`、`AccountRefCount`、`PinAccount`、`UnpinAccount`、`SetAccountOrder`、`AddAccountRef`、`RemoveAccountRef`、`AccountRef` |
| 落盘 | `Save`、`SaveHistory`、`SaveDeployHistory`、`Warning`、`Path`、`Dir` |
| ID | `NewID()` |

`Add(path, name)` 会对路径做归一化去重，重复时返回 `ErrDuplicatePath`。

### 6.5 任务历史

| 常量 | 值 | 含义 |
| --- | --- | --- |
| `HistoryVersion` | 1 | 历史结构版本 |
| `TaskHistoryLimit` | 20 | 每个任务保留记录数 |
| `HistoryMaxRuns` | 500 | 全库保留记录数 |
| `HistoryLineLimit` | 2000 | 每条记录保留输出行数 |

关键方法：

- `AppendRun(rec domain.RunRecord) domain.RunRecord`：追加、裁剪输出尾部、生成 ID、补齐结束时间
- `trimRuns()`：按「每任务 20 条 + 全库 500 条」裁剪，保持时间顺序
- `TaskRuns(projectID, taskID)`：返回倒序副本
- `RunByID`、`DeleteRun`、`RemoveTaskRuns`、`RemoveProjectRuns`
- `ExportHistory()`：单独导出为 JSON
- `HistoryRunCount()`

### 6.6 部署历史

| 常量 | 值 | 含义 |
| --- | --- | --- |
| `DeployHistoryVersion` | 1 | 结构版本 |
| `DeployHistoryLimit` | 20 | 每个「项目 × 服务器」保留记录数 |
| `DeployHistoryMaxRuns` | 500 | 全库保留记录数 |
| `DeployHistoryLineLimit` | 2000 | 每条记录保留输出行数 |

关键方法：`AppendDeploy`、`trimDeploys`、`DeployRuns`、`DeployRunByID`、`DeleteDeployRun`、
`RemoveRefDeploys`、`RemoveServerDeploys`、`RemoveProjectDeploys`、`DeployHistoryCount`。

### 6.7 备份格式与恢复

```go
const (
    BackupFormat  = "portal-backup"
    BackupVersion = 4
)
```

- v4 备份**只含配置**（项目、服务器、账号、项目配置参数），不含任务/部署运行历史
- 读取 v1/v2/v3 备份仍可兼容；旧备份里的 `history` 字段直接忽略
- v1 备份可能含明文密码，由 `IncludeSecrets` / `Secrets` 字段承载；恢复时写入钥匙串或密码库
- 备份文件结构与 `portal.json` 解耦：`Document` 以 `json.RawMessage` 内嵌，恢复时按当前结构解析并迁移

关键函数：

| 函数 | 作用 |
| --- | --- |
| `(s *Store) Backup() (BackupResult, error)` | 生成备份 JSON（两空格缩进 + 末尾换行） |
| `InspectBackup(data []byte) (BackupInfo, error)` | 恢复前预检：版本、时间、条目数、是否含明文密码 |
| `CompareBackup(info, projects, servers, accounts) BackupDiff` | 比较本地与云端条目差异，恢复前展示 |
| `(s *Store) Restore(data []byte, write SecretWriter) (RestoreResult, error)` | 校验 → 备份本地 → 覆盖主数据 → 重建凭据引用 |
| `checkRefIDs` / `validRefID` | 校验恢复数据中的引用 ID |

错误：`ErrNotBackupFile`、`ErrBackupTooNew`。

### 6.8 导出

`internal/storage/export.go`：

- `ExportServers(includeSecrets bool, lookup SecretLookup)`：服务器清单 JSON
- `ExportAccounts(includeSecrets bool, lookup SecretLookup)`：账号清单 JSON
- 勾选「包含密码」时以明文写入文件，导出前二次确认
- `SecretLookup` 由界面注入，从钥匙串/密码库取密码
- 导出文件不能导回 Portal，只用于查阅或迁移到其他工具

### 6.9 背景图片

`internal/storage/background.go`：

- `BackgroundImagePath()` / `SaveBackgroundImage` / `ReadBackgroundImage` / `HasBackgroundImage` / `RemoveBackgroundImage`
- `SaveBackgroundImageVersion` / `ReadBackgroundImageFile`：带版本文件名的历史背景
- 空图片返回 `ErrEmptyBackgroundImage`
- 背景图片只保存在本机，不随坚果云备份同步

---

## 7. 服务层（internal/service）

`service` 是**用例编排层**：组合 `storage` 与 `platform`，只返回 error，不触碰 UI 状态。
所有方法挂在单核心结构体 `Core` 上，按域拆文件。

```go
type Core struct {
    store       *storage.Store
    updateCheck func()
}

func New(store *storage.Store) *Core
func (c *Core) Store() *storage.Store
```

| 文件 | 用例 |
| --- | --- |
| `project.go` | `AddProject`（校验目录、去重）、`RemoveProject`、`RemoveProjectRuns`、`RemoveProjectDeploys`、`TouchProject` |
| `task.go` | `Persist`、`SaveHistory`、`SaveDeployHistory`、`RemoveTaskRuns`、`DeleteRun` |
| `deploy.go` | `AppendDeploy`、`DeployRunByID`、`DeleteDeployRun`、`RemoveRefDeploys` |
| `backup.go` | `MarkBackupAttempt`、`BackupData`、`RestoreStorage`、`VaultBackupBytes`、`InstallVaultFile` |
| `vault.go` | `VaultPath`、`OpenVault`、`AutoLockMinutes`、`CreateVaultWithMigration`、`RekeyVault`、`DeleteVaultFile` |
| `update.go` | `SetUpdateCheck`、`UpdateCheckable`、`CheckForUpdate` |

要点：

- `AddProject` 路径不存在/不是目录返回 `ErrNotDirectory`；重复返回 `storage.ErrDuplicatePath`
- `CreateVaultWithMigration` 把钥匙串里的密码迁移进密码库（密文），并处理托管主密码
- `VaultBackupBytes` / `InstallVaultFile` 负责备份与恢复时的密码库密文
- 服务层不弹确认、不发提示，这些由 UI 层拿到结果后处理

---

## 8. 平台能力层（internal/platform）

### 8.1 进程执行 `platform/exec`

```go
type Session interface {
    Stop() // 先 SIGTERM，2 秒后 SIGKILL；可重复调用
}

type Runner interface {
    Start(dir, command string, env []string,
        onLine func(line string), onExit func(code int, stopped bool)) (Session, error)
}
```

- `NewRunner()`：系统 shell 执行任务
- `Start(name, args...)`：只启动不等待（打开外部程序）
- `Command(ctx, name, args...)`：等待并返回 stdout
- `Tool(argv []string, onLine, onExit)`：按 argv 启动并流式回调（ssh / rsync 使用）
- 输出清洗：剥离 ANSI CSI/OSC 转义；`\r` 只保留最后一次覆盖内容（进度条）
- 停止：向**整个进程组**发信号，避免 `cmd &` 子进程变孤儿
- macOS 下用交互式登录 shell（`-ilc`）解析 PATH，保证能识别 `pnpm` 等用户本地工具
- Windows 使用 `cmd.exe /d /s /c` + `chcp 65001`，停止用 `taskkill /T /F` 结束进程树
- 不支持的平台返回 `ErrUnsupported`

### 8.2 远端执行与同步 `platform/remote`

```go
type RemoteTarget struct {
    Host string
    Port int
    User string
    Dir  string // 非空时先 cd 再执行
}

type RemoteRunner interface {
    Start(target RemoteTarget, command string,
        onLine func(string), onExit func(int, bool)) (execpkg.Session, error)
}

type SyncEngine interface {
    Start(target RemoteTarget, local string, opts SyncOptions,
        onLine func(string), onExit func(int, bool)) (execpkg.Session, error)
}

type SyncOptions struct {
    Excludes         []string
    DeleteExtraneous bool
}
```

- `RemoteRunner`：`ssh -o BatchMode=yes ...` 非交互执行，凭据完全交给系统 ssh
  （密钥、agent、config）
- `SyncEngine`：`rsync -avz --human-readable`，支持端口、用户、排除项、`--delete`
- 两者都以进程组方式停止；停止 rsync 不回滚已上传文件
- 缺少 `ssh` / `rsync` 时返回可操作的中文安装提示
- `SSHTerminal`：在终端新窗口打开可交互 ssh 会话（分离启动，不等待窗口结束）
- `QuoteRemotePath` / `QuoteShell`：远端路径与参数的安全引用

### 8.3 凭据与密码库 `platform/keychain`

```go
type SecretStore interface {
    Available() bool
    Set(ref, password string) error
    Get(ref string) (string, error)
    Has(ref string) bool
    Delete(ref string) error
}
```

平台实现：

| 平台 | 实现 |
| --- | --- |
| macOS | `security` 命令行，service 名 `portal` |
| Linux | `secret-tool`，service 名 `portal` |
| Windows | DPAPI（当前用户范围），文件放 `%AppData%\Portal\secrets`，文件名用引用名 SHA-256 |
| 其他 | `ErrUnsupported` |

`SecretRouter`：创建密码库后把读写切到本地加密文件，钥匙串只保留托管的解锁材料
（`vault:master`）。

`Vault`（`vault.go`）：

- 文件头 48 字节，魔数 `PRTLVLT` + `0x01`
- KDF：Argon2id（默认 64 MiB / 3 次 / 4 线程）
- 加密：AES-GCM；salt 16 / nonce 12 / key 32 / tag 16
- 文件版本 `vaultFileVersion = 1`，条目结构版本 `vaultEntryVersion = 1`
- 密文上限 8 MiB
- `OpenVault` / `CreateVault` / `VerifyVault` / `ReplaceVaultFile`
- `Unlock` / `Lock` / `Locked` / `LastUse` / `Get` / `Set` / `Delete` / `Has` / `Rekey`
- 主密码错误、文件损坏返回固定文案错误，不覆盖原文件

### 8.4 坚果云 WebDAV `platform/webdav`

```go
const NutstoreBaseURL = "https://dav.jianguoyun.com/dav/"

type NutstoreBackend interface {
    Upload(auth NutstoreAuth, dir, name string, data []byte) error
    List(auth NutstoreAuth, dir string) ([]RemoteFile, error)
    Download(auth NutstoreAuth, dir, name string) ([]byte, error)
    Delete(auth NutstoreAuth, dir, name string) error
}
```

- `NutstoreAuth` 为账号 + 应用密码
- 上传前自动 `MKCOL` 建目录
- PROPFIND 解析文件列表
- 超时 30 秒；错误响应只保留前 512 字节
- 路径逐段转义；仅识别备份文件名

### 8.5 Git 只读 `platform/gitx`

```go
type GitReader interface {
    Log(path, branch string, skip, limit int) ([]Commit, error)
    Branches(path string) ([]Branch, error)
    Detail(path, hash string) (CommitDetail, error)
}
```

- `NewGit()` 注入 `execpkg.Command`
- 非仓库返回 `ErrNotRepository`
- 空仓库（尚无提交）返回空列表而非错误
- 解析 `--decorate` 引用、ahead/behind、numstat/name-status 文件变更

### 8.6 文档 `platform/docs`

```go
type DocReader interface {
    List(root string) ([]Doc, error)
    Read(root, rel string) (DocFile, error)
    Write(root, rel, text string, base DocStamp) (DocStamp, error)
    WriteForce(root, rel, text string) (DocStamp, error)
}
```

- 只扫描 Markdown；跳过忽略目录与符号链接
- 大小上限：超过返回 `ErrDocTooLarge`
- 写入带 `DocStamp`（修改时间 + 大小）冲突检测，外部修改返回 `ErrDocChanged`
- 原子写入（临时文件 + rename）

### 8.7 外部程序 `platform/dock`

| 能力 | 主要 API |
| --- | --- |
| 选择文件夹 | `Picker` |
| 打开路径/链接 | `Opener` |
| 项目探测 | `Prober`（git 状态、技术栈、路径有效性） |
| 终端/编辑器候选 | `DetectApps()`、`ResolveApp()`、`ValidateCustomApp()` |
| SSH 终端 | `NewSSHTerminal(chooser)` |
| 文件管理器 | `FileManagerName()`、`RevealInFileManagerLabel()` |

平台差异：

- macOS：通过 `open -a`、AppleScript、bundle 探测
- Windows：`rundll32 url.dll,FileProtocolHandler` 打开链接，避免 `&` 被 cmd 截断；
  编辑器分离启动，避免被 5 秒超时误杀
- Linux：`xdg-open`

### 8.8 文本处理 `platform/text`

| 函数 | 作用 |
| --- | --- |
| `SplitLinks(line string) []TextSegment` | 识别 http/https 链接，供界面单独渲染 |
| `ParseMarkdown(src string) []Block` | 轻量 Markdown 解析（标题、段落、列表、引用、代码块、表格） |
| `NormalizeQuery` / 搜索辅助 | 检索用归一化与命中片段截取 |
| `Suggest` | 命令建议 |

服务端不引入渲染库，预览由自绘控件按 `Block` 结构绘制。

---

## 9. 界面层（internal/ui）

### 9.1 App 结构（按职责分组）

`internal/ui/shell/shell.go` 的 `App` 字段可分为：

**数据与服务**

| 字段 | 说明 |
| --- | --- |
| `store` | `*storage.Store`，业务数据与持久化 |
| `svc` | `*service.Core`，用例编排 |
| `router` | `*ui.Router`，路径即状态 |
| `picker` / `opener` / `prober` | 文件夹选择、打开程序、项目探测 |
| `git` / `runner` / `docs` | Git、任务进程、文档 |
| `remote` / `sshTerminal` / `sync` | 远端执行、SSH 终端、rsync |
| `secrets` / `keychain` / `secretRouter` / `vault` | 生效密码存储、系统钥匙串、路由、密码库 |
| `nutstore` | 坚果云后端 |

**页面控制器**

`navCtl`、`layoutCtl`、`probeCtl`、`appsCtl`、`gitCtl`、`taskCtl`、`docCtl`、`serverCtl`、
`remoteCtl`、`accountCtl`、`paletteCtl`、`backupCtl`、`formsCtl`、`shortcutCtl`、`notesCtl`。

**窗口与生命周期**

`win`、`settingsWin`、`onboardWin`、`webviews`、`settingsOpen`、`onboardStep`、`windowTitle`。

**提示与系统集成**

`pending*` / `settingsPending*`、`notifySystem`、`confirm`、`fileSaver`、`imagePicker`、`appPicker`、
`clipboard` / `clip`。

**背景与外观**

`bgImage*`、`bgMissing*`、`crop*`、`mainSize`、`bgHistoryImages`、`winOpacity`、`bgPersistTimer`、
`bgColorStreak`、`nutstorePersistTimer`。

### 9.2 根视图组成

```text
View(c)
 ├─ applyAppearanceTheme(c)          应用主题与主色
 ├─ flushPending(c)                 消费一次性提示
 ├─ rememberModulePath()            记住当前模块，供下次进入
 ├─ appShortcuts(c)                 注册全局快捷键
 ├─ GlassBackdropWith(backdrop)     极光/图片背景
 │   └─ Row
 │       ├─ moduleRail(c)           模块图标栏（项目/服务器/账号/设置）
 │       └─ shellCard(c)            侧栏 + 内容区同一张卡片
 │           └─ sideSplit(sidebar, contentPage)
 ├─ GlassToastViewport(c)           顶部提示
 ├─ commandPalette(c)               ⌘K 命令面板
 └─ vaultUnlockModal(c)             锁定态解锁弹层
```

页面切换带淡入动效；系统开启「减弱动态效果」时自动关闭。

> 以上为当前实现。设计规范 v2 计划移除顶部标题栏、将红绿灯并入图标栏，并新增 30px
> 底部状态栏；多页面原型已覆盖概览、任务、Git、文档、服务器、账号、全局服务器管理、
> 全局账号管理、使用帮助与命令面板，另有覆盖全部 7 个分类与解锁弹层的
> [设置窗口原型](prototypes/portal-settings-graphite.html)，以及 5 步
> [首次引导原型](prototypes/portal-onboard-graphite.html)，详见
> [UI 设计规范 v2](ui-design-system.md) 与
> [主窗口原型](prototypes/portal-main-graphite.html)。

### 9.3 侧栏与导航

| 文件 | 职责 |
| --- | --- |
| `sidebar.go` | 侧栏骨架、宽度、搜索聚焦、当前选中项 |
| `sidebarproject.go` | 项目卡片、分组列表、右键菜单、拖拽入口 |
| `sidebarservers.go` | 服务器置顶/分组、卡片、右键菜单 |
| `sidebaraccounts.go` | 账号卡片、过滤、拖拽入口 |
| `sidebarsort.go` | 项目/账号上下移动、跨分组移动的纯逻辑 |
| `rail.go` | 模块图标栏 |
| `nav/controller.go` | 过滤词、折叠、模块记忆、⌘F |

约定：

- 侧栏与表格行高使用 `RowCompact` / `RowDefault` / `RowComfortable`
- 面板圆角与内部选中行圆角一致
- 可点击整行有 hover 反馈与手型光标
- 高风险持久化删除统一收进行尾或页头溢出菜单（`overflowMenu`）

### 9.4 页面与状态包矩阵

| 功能域 | 状态包（会话状态 + 控制器） | 视图包 | 宿主适配 |
| --- | --- | --- | --- |
| 项目概览 | `shell/notes`、`shell/probe`、`shell/forms` | `pages/overview` | `overviewviewhost.go` |
| 任务 | `ui/taskstate` | `pages/tasks` | `taskhost.go`、`taskviewhost.go` |
| Git | `ui/gitstate` | `pages/git` | `githost.go`、`gitviewhost.go` |
| 文档 | `ui/docstate` | `pages/doc` | `dochost.go`、`docviewhost.go` |
| 项目服务器页 | `ui/remotestate` | `pages/server` | `remotehost.go`、`serverviewhost.go` |
| 服务器库 | `ui/serverstate` | `pages/servers` | `serverhost.go`、`serversviewhost.go` |
| 账号 | `ui/accountstate` | `pages/accounts` | `acchost.go`、`accountviewhost.go` |
| 密码库 | `ui/vaultstate` | `pages/vault` | `vaultviewhost.go` |
| 设置 | `ui/settingsstate` | `pages/settings` | `settingsviewhost.go` |
| 引导 | `ui/onboardstate` | `pages/onboard` | `onboardviewhost.go` |
| 命令面板 | `ui/palettestate` | `pages/palette` | `palettehost.go`、`paletteviewhost.go` |
| 备份 | `shell/backup` | `pages/settings`（备份分类） | `backuphost.go` |
| 快捷键 | `shell/shortcut` | `pages/settings`（快捷键分类） | `shortcuthost.go` |
| 运行输出 | `ui/exec` | `pages/runview` | — |

依赖方向固定：`shell → pages → *state → domain/platform`，视图不引用 `shell`。

### 9.5 纯视图包（pages）

每个页面包只描述「长什么样」，通过 `Host` 接口把动作回调给外壳：

```go
// 以任务页为例
func Page(c *ui.Context, h Host, p *domain.Project)
```

| 页面包 | 主要导出 |
| --- | --- |
| `pages/overview` | `Page`、`Host`、`OpenAction`、`NotesAreaHeight` |
| `pages/tasks` | `Page`、`Host`、`Button` |
| `pages/git` | `Page`、`Notice`、`Host` |
| `pages/doc` | `Page`、`Host` |
| `pages/server` | `Page`、`DeployStatusText`、`DeployCommitText`、`DeployBatchText` |
| `pages/servers` | `Page`、`Missing`、`ConnectionBadge` |
| `pages/accounts` | `ProjectPage`、`LibraryPage`、`Missing` |
| `pages/vault` | `UnlockModal`、`StatusBody`、`MasterBody`、`AutoLockBody`、`DangerBody` |
| `pages/settings` | `Nav`、`SectionBody`、`UpdateRows`、`TitleBarStrip` |
| `pages/onboard` | `View`、`TitleBarStrip` |
| `pages/palette` | `View` |
| `pages/runview` | `OutputPanel`、`StatusText`、`ElapsedText` |

设置页分类：`prefs`（通用）、`appearance`（外观）、`keys`（快捷键）、`owners`（资产归属）、
`vault`（密码库）、`backup`（备份与导出）、`about`（关于 Portal）。

「外观」分类用同构卡片排版（其余分类按原路径渲染，几何不变）：

- `types.go`：`Section.ContentMax`（外观 800）、`Section.HeaderAction`（页头「恢复默认外观」）、
  `Sub.Card`（小节收进卡片）、`sectionCard`（卡片骨架）、`sectionTitle`（标题行）
- `layout.go`：`appearanceInnerWidth`（卡片内宽换算）、`fieldBlock` / `fieldRow`（字段块与成对断点）、
  `cardAction`（24 高行内文字动作）、`sliderWithValue`（滑杆 + 定宽读数）
- `appearance.go`：`themeSettingBody`、`appearanceCustom` / `bgCustom`（是否偏离默认）、`resetAppearanceAction`
- `background.go` / `background_preview.go`：效果预览带（`PaintBackdropPreview` + 内容面板）、
  `backgroundModeHint`（每种模式一句说明）、模式面板分发
- `background_image.go` / `background_history.go` / `background_preset.go`：图片三态、最近使用（清空需确认）、缩略图
- `markdown.go`：`markdownSettingBody`，链接色入口与 `markdownPreviewBlock`（`widget.MarkdownSamplePreview`）

### 9.6 自绘控件（widget）

| API | 作用 |
| --- | --- |
| `GlassBackdropWith(c, Backdrop)` | 窗口根背景：极光/渐变/图片/纯色 |
| `PaintBackdropPreview` | 背景预览绘制 |
| `ContentPaneWithOpacity` | 内容面板不透明度 |
| `GlassPane` / `GlassPaneTinted` | 玻璃面板（浮层、图标栏、侧栏） |
| `Card` / `Tile` | 近实底卡片与磁贴 |
| `GlassToastViewport` | 顶部提示层 |
| `FormGrid(c, fields...)` | 12 列自适应表单栅格 |
| `MarkdownSamplePreview(c, style)` | 设置页 Markdown 效果预览：固定示例 + 当前显示设置 |
| `FocusRing(e, radius)` | 键盘焦点环（鼠标点击不显示） |
| `EmptyState` / `ErrorState` / `LoadingState` | 空态、错误态、加载态 |
| `SectionHead` / `FieldHint` | 区块标题与字段提示 |

玻璃/磨砂只用于窗口根背景、图标栏、侧栏与浮层；内容区使用近实底，禁止玻璃叠玻璃。

### 9.7 设计令牌（design）

`internal/ui/design/tokens.go` 是视觉唯一来源，禁止页面硬编码字面量：

| 分组 | 令牌 |
| --- | --- |
| 字号（9 档） | `FontMicro 9`、`FontCaption 11`、`FontSmall 12`、`FontBody 13`、`FontTitle 15`、`FontHeading 17`、`FontDisplay 20`、`FontHero 24`、`FontBanner 32` |
| 行高（5 档） | `LineTight 1.20`、`LineSnug 1.35`、`LineNormal 1.45`、`LineRelaxed 1.60`、`LineLoose 1.80` |
| 间距（4 基准） | `SpaceXXS 2` … `Space3XL 32` |
| 圆角（5 档 + 胶囊） | `RadiusSM 4`、`RadiusMD 6`、`RadiusLG 8`、`RadiusXL 12`、`Radius2XL 20`、`RadiusFull 999` |
| 阴影（3 档） | `ShadowLift*`、`ShadowFloat*`、`ShadowModal*` |
| 动效 | `DurFast 120ms`、`DurBase 160ms`、`DurSlow 200ms`、`DurToast 2400ms` |
| 行高/区块 | `RowCompact 28`、`RowDefault 32`、`RowComfortable 36`、`RowLoose 40`、`RowToolbar 44` |
| 其他 | `IconInline 14`、`FocusRingWidth 2` |

其他文件：

- `colors.go`：与主题无关的纯色彩计算（内容面、卡片、禁用态、遮罩、轨道）
- `background.go`：内置预设、渐变、插画、十六进制解析、命名色、HSV 转换
- `gradient.go`：渐变方向线、投影、端点命中测试
- `crop.go`：图片剪裁的等比显示区、取景框命中与拖拽几何
- `color.go`：颜色字符串解析与格式化

### 9.8 快捷键与命令面板

快捷键动作表在 `internal/ui/shell/keymap.go`：

- 动作 ID 是持久化键（`Settings.Shortcuts`），**只增不改**
- 默认键位可为空（表示未绑定）
- 冲突检测按分组进行，不同页可复用同一键位（如 ⌘R）
- 分组：`全局`、`导航`、`项目`、`任务页`、`Git 页`、`文档页`、`服务器页`、`账号`
- 设置页支持录制、重置、冲突提示

主要默认键位：

| 动作 | 默认键位 |
| --- | --- |
| 打开设置 | ⌘, |
| 打开账号管理 | ⌘⇧A |
| 命令面板 | ⌘K |
| 搜索当前列表 | ⌘F |
| 切换页签 | ⌘1–⌘7 |
| 项目置顶 / 复制路径 / 访达 / 终端 / 编辑器 | ⌘P / ⌘⇧C / ⌘⇧F / ⌘⇧T / ⌘⇧E |
| 任务新建 / 编辑 / 运行 / 清空 | ⌘N / ⌘E / ⌘R / ⌘⇧K |
| 部署 | ⌘D |

命令面板（`palettestate`）：

- 结果按「动作 → 项目 → 服务器 → 账号」固定分组
- 每类最多 5 条，超出显示「查看全部（N）」
- 无结果时提供对应创建入口
- 敏感操作（复制服务器密码、删除、部署等）不进入模糊搜索结果
- 内容搜索优先级：标题完全匹配 > 标题前缀 > 标题包含 > 说明命中 > 正文命中
- `⌘K` 是跨类型全局跳转/执行，`⌘F` 是当前列表过滤，两者不合并

### 9.9 提示、通知与剪贴板

| 能力 | 实现 |
| --- | --- |
| Toast | `notifySuccess` / `notifyWarn` / `notifyError` / `notifySettings*`；主窗口与设置窗口各一套 |
| 带动作提示 | `pendingAction` + `pendingRun`，停留 8 秒 |
| 任务结束通知 | macOS `osascript`、Linux `notify-send`、Windows 平台实现；开关 `TaskNotifyOff`（默认开启） |
| 剪贴板 | 系统剪贴板 + 复制密码后 30 秒自动清除守卫 |
| 二次确认 | `askConfirm`，测试注入以避免真实对话框 |

### 9.10 应用内网页窗口

`internal/ui/shell/webview.go`：

- 按业务键复用窗口：同一账号/同一服务器面板重复打开复用已有窗口
- 不同服务器、不同面板各自独立窗口
- 遵循「在应用内打开链接」全局开关；关闭后交给系统浏览器
- 自动填充只在用户显式点击「登录」、开关开启、域名校验通过时执行
- 只填充账号与密码，不自动提交，不点击登录
- 未保存的新建面板只填充账号，不查询钥匙串

### 9.11 窗口背景

`internal/ui/shell/background.go`：

- 背景模式：内置极光、预设、渐变、插画、纯色、本地图片
- 图片缓存、缺失提示、历史记录（缩略图缓存）
- 剪裁会话（`cropData` / `cropImage` / `cropID`）
- 落盘防抖（`bgPersistTimer`）
- 背景不透明度同步到窗口（`syncWindowOpacity`）
- 设置页外观快照的图片（`backgroundPreviewImage`，只在图片模式解码，供预览带与图片字段）
- 清空背景历史走 `askConfirm` 二次确认（`SettingsClearBackgroundHistory`）
- 背景图片不参与坚果云备份

---

## 10. 核心业务流程

### 10.1 启动与首次引导

```text
Process start
 → mygo.App.WhenReady
 → shell.New(dir) ── storage.Load(dir)
                    ├─ 损坏 portal.json → 备份 .bak + warning
                    ├─ history.json / deploy-history.json 独立加载
                    └─ 迁移 v1 账号、链接设置
 → ApplyStoredTheme
 → NewWindow(Hidden: needOnboard)
 → SetWindow / OnClosed / 后台循环 / OnFileDrop / Menu / OnQuit
 → needOnboard ? ShowOnboardWindow : win.Show
```

引导步骤由 `onboardstate` 管理（步骤数、推进、完成标记）；完成或跳过后写入
`Settings.Onboarded = true`，后续启动不再显示。引导支持拖入文件夹、选择终端/编辑器等。

### 10.2 添加项目与探测

1. 用户点击「添加项目」或把文件夹拖进窗口（`OnFileDrop`）
2. `dialogPicker` 返回路径 → `service.AddProject(path)`
   - 校验存在且为目录（`ErrNotDirectory`）
   - 归一化路径去重（`ErrDuplicatePath`）
3. 写入 Store，`persist()` 落盘
4. `probe.Controller` 后台探测：git 仓库状态、分支、技术栈、路径有效性
5. 结果经 `win.Update` 回到主线程写状态，侧栏与概览页刷新

### 10.3 任务运行

```text
taskstate.Controller.Start(projectID, taskID)
 ├─ 找到 Task，组装 env（系统环境 + Task.Env）
 ├─ host.Runner().Start(dir, command, env, onLine, onExit)
 │    ├─ 输出 → Run.Out（容量上限） + HistoryCapture（末尾 2000 行）
 │    └─ 输出区跟随末尾
 └─ onExit(code, stopped)
      ├─ 更新 Run.Status / Code / Ended
      ├─ 任务结束通知（窗口前台且正看该任务时免打扰）
      ├─ AppendRun 写历史 + SaveHistory
      ├─ RetryCount > 0 且失败 → ScheduleRetry（延迟后可重跑）
      └─ 批量运行 → AdvanceBatch 启动下一个
```

- 停止：`Stop(projectID, taskID)` → `Session.Stop()`，状态记 `stopped`，退出码 -1
- 清空输出：`ClearOutput` 只清缓冲，不删除任务
- 批量：`StartBatch` → `RunBatchNext` → `AdvanceBatch`，按分组展示顺序执行
- 定时：`ScheduleDue` 判断到点；应用退出后不再触发
- 重试：`RunAttempt` 记录第几次尝试；等待重试期间状态说明写在 `RetryNote`

### 10.4 部署流水线

**执行计划**由 `deployPlan` 校验并组装：

```text
Project 存在?
ProjectServer 引用存在?
Server 存在且 Host 非空?
远端目录非空?
→ Plan{projectDir, local, target, build, excludes, delete, post, health, autoRoll, keep}
→ SetReleaseAt(now) 生成 releaseID = 20060102-150405
```

**阶段流转**（`advanceDeploy`）：

```text
Build（本地构建，空则跳过）
  ↓
Prepare（远端建 <base>/releases/<id>，顺便验证连接与权限）
  ↓
Sync（检查本地内容目录 → rsync 上传）
  ↓
Switch（ln -sfn releases/<id> current）
  ↓
Post（远端发布后命令，空则跳过）
  ↓
Health（健康检查，空则跳过）
  ↓
Prune（清理旧版本，keep ≤ 0 则跳过）
  ↓
Done
```

**失败与回滚**

- 任一阶段非 0 退出：记录阶段、退出码、输出，写部署历史，提示失败
- 健康检查失败且 `AutoRollback = true`：调用 `RollbackScript` 把 `current` 切回上一个版本
- 手动回滚：`AskRollback` → `StartRollback` → 从 `StepRollback` 开始，成功后执行 `Post`
- 回滚脚本取「严格早于 current 的最新版本」；没有可回滚版本时退出码 3
- 清理脚本按版本号倒序保留最近 `keep` 个，**永不删除 current 与它的上一个版本**
- 上传失败或切换失败时线上保持旧版本不变（版本目录机制保证）

**批量部署**

- `StartDeployBatch` 为每个目标组装 Plan，批次号 = 开始时间戳
- 串行执行：一台完成完整流水线后再开始下一台
- 失败策略：失败即停 / 继续下一台
- 同批次记录共享 `Batch` / `BatchIndex` / `BatchTotal`
- 批量与单台部署/回滚互斥
- `BatchStatusText` 生成进度与汇总文案

**历史记录**

- 成功/失败/停止都写 `deploy-history.json`
- 记录参数快照、各阶段耗时、输出尾部 2000 行、git 短哈希与提交标题
- 非 git 仓库不记录提交信息

### 10.5 远端命令

```text
remotestate.Controller.RunRemote(projectID, serverID)
 ├─ RemoteTargetFor：合并服务器 Host/Port/User 与项目 Dir
 ├─ host.Remote().Start(target, command, onLine, onExit)
 └─ 输出进入 State.RunFor(serverID)，与任务页共用 exec.Run
```

- 远端命令不写任务历史（`TaskID` 为空）
- 停止：`Session.Stop()` 终止 ssh 进程组
- 项目服务器页可在「命令 / 部署」输出视图之间切换（`OutView`）

### 10.6 服务器连接测试与面板

**连接测试**（`serverstate.Controller.TestConnection`）：

1. 读取草稿或已保存服务器配置
2. 通过 `RemoteRunner` 执行轻量命令（如 `true`）
3. 结果写入 `Test{状态, 输出, 时间}`
4. 侧栏徽标 `ConnectionBadge` 展示

**面板打开**：

1. 读取 `Panel.URL`，按「应用内打开链接」开关决定窗口类型
2. `openWebWindow(key, title, url, fill)` 复用同面板窗口
3. 用户显式点击「登录」且开启自动填充 → `fillPage` 填账号密码
4. 域名不一致或未保存凭据时不填充

### 10.7 账号与自动填充

- 账号库（`/accounts/{id}`）与项目账号页共用 `accountstate` 控制器
- 凭据保存：账号 + 备注写 `portal.json`，密码写钥匙串/密码库（`account:<credID>`）
- 引用计数：`AccountRefCount` 决定删除前是否提示
- 删除账号：清理项目引用与凭据密码
- 置顶：`PinnedAt`，列表置顶优先
- 自动填充开关 `Settings.AutoFillPassword` 默认关闭

### 10.8 密码库

**创建**：

1. 设置页「密码库」→ 输入主密码
2. `service.CreateVaultWithMigration(master, params, ...)`
3. 迁移钥匙串中的密码到密码库密文
4. 写 `vault.portalvault`
5. 可选把主密码托管到钥匙串（`VaultKeychainCustody`），启动自动解锁

**解锁**：

- `Vault.Unlock(master)`：Argon2id 派生 → AES-GCM 解密
- 失败返回固定文案错误，不泄露细节
- 解锁成功后可读写凭据；锁定后敏感操作触发解锁弹层

**自动锁定**：

- `StartVaultAutoLock()` 周期检查 `LastUse()`
- 超过 `VaultAutoLockMinutes`（0 表示默认 5）后 `Lock()`
- 锁定时清空内存中的主密码

**轮换与删除**：

- `RekeyVault`：旧密码校验 → 新密钥重加密 → 原子替换
- `DeleteVaultFile`：删除密码库文件，可选把密码迁回钥匙串

### 10.9 备份与恢复

**备份**（`shell/backup.Controller`）：

```text
BackupNow()
 → nutstoreAuth()（账号 + 应用密码）
 → service.BackupData()            生成 portal-backup v4 JSON（仅配置）
 → service.VaultBackupBytes()      取密码库密文（如有）
 → 上传备份 JSON + vault.portalvault
 → pruneBackups()                  保留最近 7 份
 → MarkBackupAttempt(now, ok)
```

**自动备份**：

- `StartAutoBackup()` 启动检查循环
- 开关 `NutstoreAutoBackup`；每天最多成功一次
- `LastBackupAt` / `LastBackupOK` 记录最近一次尝试

**恢复**：

```text
LoadList() 拉取云端备份
 → 选择文件 → Download
 → InspectBackup 校验格式与版本
 → CompareBackup 展示本地与云端差异（项目/服务器/账号增删）
 → 用户确认
 → 生成本机 portal.json.pre-restore.bak
 → RestoreStorage 覆盖主数据并重建凭据引用
 → 可选 InstallVaultFile 恢复密码库
```

原则：

- 无历史或空历史不覆盖本机现有历史
- 旧版 v1 明文密码备份走单独提示文案
- 更高版本备份返回 `ErrBackupTooNew`，拒绝恢复
- 多机同时自动备份可能静默覆盖，因此恢复前必须展示差异并由用户显式选择

### 10.10 自动更新

1. `main` 注册 `mygo.Use(native.New(updater.Options{Language: "zh-Hans"}))`（原生窗口固定简体中文）
2. `app.SetUpdateCheck(updater.CheckForUpdates)` 注入设置页「检查更新」
3. `service.CheckForUpdate()` 委托 mygo updater
4. 更新源走 GitHub Releases `maculosa/portal`（`mygo.json` 的 `updates.github` + `updates.publicKey`），
   构建时用 Ed25519 私钥（`MYGO_UPDATER_PRIVATE_KEY` 或 `updates.privateKey`）签出更新归档
5. 安装包手动下载仍发 GitCode `maculosa/portal-mygo` 发行版；`make release` 先把更新产物传到 GitHub
   草稿 release，再传 GitCode 安装包，最后 `gh release edit ... --draft=false --latest` 发布
6. 发布说明取自 `CHANGELOG.md` 中与 `mygo.json` 版本对应的小节，发版时必须同时更新 `mygo.json` 与 `CHANGELOG.md`

---

## 11. 关键类型与函数速查

### 11.1 入口与外壳

| 符号 | 位置 | 说明 |
| --- | --- | --- |
| `main()` | `cmd/portal/main.go` | 注册插件、装配 App、创建窗口、启动循环 |
| `liquidGlassVibrancy()` | `cmd/portal/main.go` | 按 macOS 版本选择窗口材质 |
| `shell.New(dir) (*App, error)` | `internal/ui/shell/shell.go` | 生产入口：加载数据并组装 |
| `newApp(s *storage.Store, cfg config) *App` | 同上 | 注入依赖、构造控制器 |
| `(*App) SetWindow` | 同上 | 回填窗口、应用背景不透明度 |
| `(*App) View(c *ui.Context)` | `internal/ui/shell/pages.go` | 根视图 |
| `(*App) contentPage` | 同上 | 按路由渲染页面 |
| `(*App) Flush()` | `internal/ui/shell/shelllife.go` | 退出前落盘 |
| `(*App) asyncRun` / `postMain` | 同上 | 后台执行与主线程投递 |
| `(*App) Menu()` | `internal/ui/shell/menu.go` | 原生菜单 |

### 11.2 状态控制器

| 控制器 | 关键方法 |
| --- | --- |
| `taskstate.Controller` | `StateOf`、`EnsureLoaded`、`Start`、`RunAttempt`、`ScheduleRetry`、`Stop`、`ClearOutput`、`StartBatch`、`RunBatchNext`、`AdvanceBatch`、`Move`、`Save`、`Delete` |
| `remotestate.Controller` | `RunRemote`、`StopRemote`、`RemoteTargetFor`、`AddRemoteRef`、`RemoveRemoteRef`、`StartDeploy`、`StartRollback`、`RetryDeploy`、`StartDeployBatch`、`StopDeploy`、`BatchRunning` |
| `serverstate.Controller` | `DraftFor`、`TabFor`、`SetTab`、`Save`、`Cancel`、`Remove`、`TogglePin`、`AddPanel`、`RemovePanel`、`TestConnection`、`OpenTerminal` |
| `accountstate.Controller` | `DraftOf`、`BeginCreate`、`BeginEdit`、`Save`、`AddRef`、`RemoveRef`、`OpenURL`、`Duplicate`、`TogglePin`、`SaveLib`、`AskDeleteLib` |
| `docstate.Controller` | `EnsureLoaded`、`Scan`、`Open`、`Pick`、`Flush`、`Overwrite`、`Search` |
| `gitstate.Controller` | `EnsureLoaded`、`Load`、`LoadMore`、`LoadDetail`、`SelectCommit`、`ShowBranch`、`Refresh` |
| `palettestate.Controller` | `Open`、`Close`、`MoveCursor`、`Select`、`Candidates`、`RunHit` |
| `backup.Controller` | `BackupNow`、`LoadList`、`Restore`、`StartAutoBackup`、`CheckAutoBackup` |
| `notes.Controller` | 装载、防抖保存、`FlushIfHidden` |
| `probe.Controller` | 项目探测缓存与进行中标记 |
| `shortcut.Controller` | 录制态与生效键位缓存 |

### 11.3 存储与服务

| 符号 | 说明 |
| --- | --- |
| `storage.Load(dir)` | 加载主数据、历史与警告 |
| `storage.Store.Save()` | 原子写入 `portal.json` |
| `storage.Store.AppendRun` / `AppendDeploy` | 追加并裁剪历史 |
| `storage.Store.Backup` / `storage.InspectBackup` / `storage.Store.Restore` | 备份与恢复 |
| `storage.CompareBackup` | 恢复前差异 |
| `storage.NewID()` | 生成实体 ID |
| `service.New(store)` | 构造用例层 |
| `service.Core.AddProject` | 校验目录、去重、追加 |
| `service.Core.CreateVaultWithMigration` | 创建密码库并迁移钥匙串密码 |
| `service.Core.BackupData` / `InstallVaultFile` | 备份数据与密码库密文 |

### 11.4 运行与部署

| 符号 | 说明 |
| --- | --- |
| `exec.Run` | 一次运行的状态：`Session`、`Out`、`Status`、`Code`、耗时、重试 |
| `exec.Status` | `Idle` / `Running` / `Exited` / `Stopped` / `Failed` |
| `exec.HistoryCapture` | 线程安全的输出收集（末尾 2000 行） |
| `remotestate.Plan` | 部署执行计划 |
| `remotestate.DeployRun` | 单台部署状态与阶段耗时 |
| `remotestate.Batch` | 批量部署状态与策略 |
| `remotestate.StepName` | 阶段中文名 |
| `remotestate.RollbackScript` | 回滚脚本 |
| `remotestate.PruneScript` | 清理旧版本脚本 |
| `remotestate.CheckSource` | 上传前本地目录校验 |
| `remotestate.BatchStatusText` | 批次状态文案 |

### 11.5 平台接口

| 接口 | 方法 |
| --- | --- |
| `exec.Runner` | `Start(dir, command, env, onLine, onExit)` |
| `exec.Session` | `Stop()` |
| `remote.RemoteRunner` | `Start(target, command, onLine, onExit)` |
| `remote.SyncEngine` | `Start(target, local, opts, onLine, onExit)` |
| `remote.SSHTerminal` | `OpenSSH(target)` |
| `gitx.GitReader` | `Log`、`Branches`、`Detail` |
| `docs.DocReader` | `List`、`Read`、`Write`、`WriteForce` |
| `keychain.SecretStore` | `Available`、`Set`、`Get`、`Has`、`Delete` |
| `webdav.NutstoreBackend` | `Upload`、`List`、`Download`、`Delete` |
| `dock.Picker` / `Opener` / `Prober` | 选择、打开、探测 |

---

## 12. 依赖关系汇总

### 12.1 包级依赖

```text
cmd/portal
 ├── github.com/egoist/mygo
 ├── mygo/plugins/updater + native
 └── internal/ui/shell
       ├── internal/service
       │    ├── internal/storage
       │    └── internal/platform/keychain
       ├── internal/storage
       │    └── internal/domain
       ├── internal/platform/{dock,docs,exec,gitx,keychain,remote,webdav}
       ├── internal/ui/pages/* ──▶ internal/ui/*state
       ├── internal/ui/*state ──▶ internal/domain, platform/*
       ├── internal/ui/exec ──▶ platform/exec, storage, mygo/ui
       ├── internal/ui/widget
       ├── internal/ui/design
       ├── internal/ui/icon
       └── internal/domain
```

### 12.2 禁止方向

- `domain` 不得引用任何上层包
- `platform/*` 不得引用 `storage` / `service` / `ui`
- `storage` 不得引用 `service` / `ui`
- `service` 不得引用 `ui`
- `pages/*` 与 `*state` 不得引用 `shell`
- `widget` 不得引用 `pages` / `*state` / `shell`
- `design` 不得引用业务包

这些规则由 depguard 机器校验，不靠人工评审兜底。

---

## 13. 扩展指南

### 13.1 新增一个项目页签

1. 在 `internal/ui/shell/shell.go` 的 `tabNames` / `tabLabels` 增加条目
2. 在 `internal/ui/shell/pages.go` 的 `contentPage` 增加路由分支
3. 新建 `internal/ui/pages/<页签>` 视图包，定义 `Host` 与 `Page`
4. 新建 `internal/ui/<页签>state` 状态包（状态 + 控制器）
5. 在 `internal/ui/shell` 增加宿主适配文件（实现页面与状态需要的 `Host`）
6. 在 `keymap.go` 注册页签快捷键
7. 补 `ui.Tester` 无头测试与状态包单元测试

### 13.2 新增一个平台能力

1. 在 `internal/platform/<能力>` 定义接口与真实实现，只依赖标准库
2. 在 `shell.App` 增加接口字段
3. 在 `newApp` 用 `config` 注入真实实现，缺省时填充系统实现
4. 在 `services` 中加入只读句柄
5. 在测试工具中提供假实现
6. 如需平台差异，按 `*_darwin.go` / `*_windows.go` / `*_linux.go` 拆分

### 13.3 修改数据结构

1. 在 `internal/domain` 增字段（零值语义要明确）
2. 在 `storage` 读取时按 `Version` 迁移；必要时提升 `domain.Version`
3. 更新 `storage` 与 `service` 的往返测试，覆盖：
   - 省略空值的 JSON 形状
   - 旧版本数据向前兼容读取
   - 损坏数据的降级处理
4. 如涉及备份，评估是否提升 `BackupVersion` 并保持旧版本可读

### 13.4 新增设置分类

1. 在 `internal/ui/settingsstate/state.go` 增加 `Section*` 常量
2. 在 `internal/ui/pages/settings/sections.go` 增加 `Section`、`Sub` 与图标
   （可选 `Section.ContentMax` 限制内容宽、`Section.HeaderAction` 放页头动作、`Sub.Card` 收进同构卡片；外观分类即如此）
3. 在 `pages/settings` 增加对应 `Body` 渲染函数
4. 在 `internal/ui/shell/settingsviewhost.go` 实现 `Host` 方法
5. 如涉及持久化，补 `domain.Settings` 字段与 `storage.Set*` 方法

### 13.5 新增命令面板动作

1. 在 `palettestate` 的 `Actions()` 注册动作与执行函数
2. 敏感操作不要加入模糊搜索候选
3. 需要跳转时通过 `Host` 接口调用外壳，避免直接引用 `App`
4. 补候选排序、分组上限、无结果入口的测试

---

## 14. 测试策略与质量门禁

### 14.1 测试分层

| 类型 | 做法 |
| --- | --- |
| 纯函数/领域规则 | 直接表驱动测试（`domain`、`design`、`text`、`palettestate`） |
| 存储/迁移 | 临时目录 + 真实文件读写，覆盖损坏、旧版本、空值 |
| 进程执行 | 临时目录里的假脚本（假 `ssh`、假 `rsync`），验证参数、输出清洗、进程组终止 |
| UI 逻辑 | `ui.Tester` 无头渲染，点击、输入并断言文案与状态，不做截图比对 |
| 外部世界 | `fakePicker`、`fakeOpener`、`fakeProber`、`fakeRemote`、`fakeSync`、`fakeSecrets`、`fakeNutstore` |

### 14.2 约定

- 新增功能必须带单元测试
- 行为变更需同步更新受影响测试，不得放宽断言
- 进程/并发测试用轮询等待（100ms），超时上限 10–15 秒，避免机器负载导致偶发失败
- 测试命令使用 `-count=1` 禁用缓存
- 覆盖率统一 `-coverpkg=./internal/...`，阈值 85%

### 14.3 提交前检查

```bash
make check     # fmt-check + vet + test
make deps      # 分层依赖方向
make lint      # golangci-lint
make cover-check
```

`.githooks` 可自动执行提交前（fmt + vet）与推送前（test + deps）检查。

---

## 15. 已知约束与排障提示

### 15.1 数据与备份

- `portal.json` 全量原子写入，**没有并发冲突检测与合并能力**；多机同时自动备份可能静默覆盖
- 恢复前必须展示本地与云端差异并由用户显式选择
- 备份只含配置，不含任务/部署运行历史
- 恢复前自动生成本机 `portal.json.pre-restore.bak`
- 历史文件损坏会自动备份为 `.bak` 并继续启动
- 退出落盘失败必须显式提示，不能静默吞掉

### 15.2 进程与平台

- macOS 必须用交互式登录 shell（`-ilc`）解析 PATH，否则找不到 `pnpm` 等用户工具
- 停止任务必须终止整个进程组，不能只杀 shell
- Windows 命令执行需 `cmd.exe /d /s /c` + `chcp 65001`，停止用 `taskkill /T /F`
- Windows 打开链接用 `rundll32 url.dll,FileProtocolHandler`，避免 `&` 截断
- Windows 部署依赖 `rsync`，缺失时给出明确中文安装指引
- Linux 缺少 `secret-tool` / `notify-send` / `xdg-open` 时对应功能降级或提示

### 15.3 安全与凭据

- 密码永不写入 `portal.json`
- 备份只上传密码库密文，不上传明文密码
- 密码库主密码错误与文件损坏返回固定文案，不泄露细节
- 复制密码后 30 秒自动清空剪贴板
- 自动填充默认关闭，只在显式点击「登录」且域名一致时执行，只填不提交
- 敏感操作不出现在命令面板模糊搜索结果中

### 15.4 发布

- 当前使用自签名证书 `Portal Dev`，未做 Apple Developer ID 签名与公证，
  从网页下载的 dmg 会被 Gatekeeper 拦截；dmg 内附首次打开说明
- macOS 签名必须在交互式前台终端执行，后台会丢失钥匙串会话上下文
- 未安装 `makensis` 时 Windows 产物退化为免安装 `Portal.exe`
- 安装包发布到 GitCode 发行版（不依赖 `gh`）；应用内自动更新源走 GitHub Releases `maculosa/portal`，`make release` 需要 `gh` 已登录
- 发布说明来自 `CHANGELOG.md`，发版必须同时更新 `mygo.json` 与 `CHANGELOG.md`

### 15.5 界面约定（改代码前必读）

- 字号、间距、圆角、阴影、动效、行高必须使用 `design` 令牌，禁止硬编码
- 玻璃只用于窗口根背景、图标栏、侧栏与浮层，内容区近实底，禁止玻璃叠玻璃
- 表单 label 在上、输入框在下，12 列栅格自适应，禁止固定 360/480 宽度
- 设置页「外观」用 `sectionCard` 同构卡片：卡片上限 800、单字段上限 380、成对字段内宽 ≥ 440 才并排；
  其它分类保持原排版，`Sub.Card` 与 `Section.ContentMax` 只对外观开启
- 条件出现的动作（页头「恢复默认外观」、卡头「恢复默认风格」、字段「恢复默认」）在默认态不占位
- 保存/提交动作只在有未保存改动时显示
- 键盘焦点环只对键盘触发显示
- 所有可点击自绘元素必须可 Tab 聚焦并有焦点环
- 常驻高风险删除操作必须收进溢出菜单，危险操作放在末尾并保留二次确认
- 按钮统一使用 lucide 图标，图标按钮悬停气泡包含功能说明与快捷键
- 侧栏与表格行高使用语义令牌，禁止硬编码 11 号字等字面量

---

## 附：相关文档

- [架构说明](architecture.md)
- [架构设计文档](architecture-design.md)
- [UI 设计规范 v2 · Graphite](ui-design-system.md)
- [主窗口设计原型](prototypes/portal-main-graphite.html)（[渲染图](prototypes/portal-main-graphite.png)）
- [构建与发布](build-and-release.md)
- [Liquid Glass 背景](liquid-glass.md)
- [参与开发](../CONTRIBUTING.md)
- [更新日志](../CHANGELOG.md)
