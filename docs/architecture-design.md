# Portal 架构设计文档

> 适用范围：portal-mygo 全仓库
> 版本基线：mygo.json 当前版本 1.4.2
> 关联文档：[架构速查](architecture.md)、[构建与发布手册](build-and-release.md)、[参与开发](../CONTRIBUTING.md)

本文是架构设计的整合版，把「分层结构、目录职责、依赖校验、状态管理、质量门禁、发布流程」放在一处讲清。
日常查分层只看 [architecture.md](architecture.md) 即可，操作命令看 [build-and-release.md](build-and-release.md)。

---

## 1. 项目定位与设计目标

Portal 是一个本地优先的开发者桌面工作台，把「本地项目」相关的日常操作收进一个窗口：项目收藏与概览、
任务运行、Git 浏览、文档编辑、服务器 SSH / rsync 部署、账号库、加密保险库、坚果云备份。

架构上的四条硬约束：

| 约束 | 落地方式 |
| --- | --- |
| 单二进制、可交叉编译 | 纯 Go，`CGO_ENABLED=0`，UI 用 mygo 原生绘制 |
| 业务逻辑与界面解耦 | domain / storage / service / platform / ui 五层，依赖单向 |
| 外部世界可替换 | 平台能力全部定义为接口，生产实现装配进 `App`，测试注入假实现 |
| 架构规则不靠人记 | depguard + Makefile + Git 钩子 + CI，机器校验越界 |

---

## 2. 技术选型

| 维度 | 选择 | 理由 |
| --- | --- | --- |
| 语言 | Go 1.27.1 | 单文件分发、跨平台交叉编译、并发模型适合长任务与子进程管理 |
| UI | [mygo](https://github.com/egoist/mygo) | 纯 Go 原生桌面 UI，无 WebView/cgo 依赖，可用 `ui.Tester` 做无头断言 |
| 依赖管理 | go modules，工具链用 `tool` 指令锁定 | `go tool mygo` 无需全局安装，版本随仓库走 |
| 第三方依赖 | 仅 `golang.org/x/crypto`、`golang.org/x/sys` | Argon2id 派生密钥、DPAPI 等系统调用 |
| 数据存储 | 单文件 `portal.json` + 独立历史文件 | 本地优先、可手工备份、无外部服务依赖 |
| 凭据存储 | macOS/Linux 钥匙串、Windows DPAPI、可选加密保险库 | 明文密码不落盘，备份只传密文 |
| 打包 | `go tool mygo build` | 一次产出 dmg / NSIS exe / deb / tar.gz |

---

## 3. 总体分层

```
┌──────────────────────────────────────────────────────────────┐
│ cmd/portal/main.go      入口：注册更新插件、建窗口、装配 App   │
└───────────────────────────┬──────────────────────────────────┘
                            │
┌───────────────────────────▼──────────────────────────────────┐
│ internal/ui/shell       App、路由、交互、Host 适配            │
│   ├── internal/ui/pages     纯视图（page.go / preview.go）     │
│   ├── internal/ui/<x>state  页面状态与流程（docstate、gitstate…）│
│   ├── internal/ui/widget    自绘控件                          │
│   ├── internal/ui/design    设计令牌                          │
│   └── internal/ui/exec      运行状态与输出缓冲                 │
└───────┬──────────────────────┬───────────────────┬───────────┘
        │                      │                   │
┌───────▼────────┐   ┌─────────▼────────┐  ┌───────▼──────────┐
│ internal/service│   │ internal/storage │  │ internal/platform │
│ 跨存储用例编排   │   │ 读写/迁移/备份    │  │ 系统能力（无业务） │
└───────┬────────┘   └─────────┬────────┘  └───────┬──────────┘
        │                      │                   │
        └──────────┬───────────┴───────────────────┘
                   │
        ┌──────────▼──────────┐
        │   internal/domain   │  纯数据模型，零 IO、零 UI
        └─────────────────────┘
```

### 3.1 各层职责边界

| 层 | 职责 | 明确不做的事 |
| --- | --- | --- |
| `cmd/portal` | 进程入口、装配依赖、启动窗口 | 不写业务逻辑 |
| `internal/domain` | 结构体、常量、纯函数规则 | 不读写文件、不调系统命令 |
| `internal/storage` | `portal.json` 读写、版本迁移、备份、导出、凭据引用 | 不做用例编排、不判断界面状态 |
| `internal/service` | 跨存储的多步用例（备份恢复、部署、更新、保险库） | 不依赖任何 UI 包 |
| `internal/platform` | 子进程、git、ssh、rsync、钥匙串、WebDAV、文档扫描 | 不认识项目/服务器等业务概念 |
| `internal/ui/widget`、`design` | 通用控件与设计令牌 | 不依赖 storage / service / platform |
| `internal/ui/<x>state` | 草稿、页签、搜索词、进行中标记等会话状态 | 不引用 `shell`，能力通过接口注入 |
| `internal/ui/pages` | 只描述「长什么样」 | 不引用 `shell`，不直接操作存储 |
| `internal/ui/shell` | 组装页面、处理交互、装配平台实现 | 不承载可复用的业务规则 |

---

## 4. 目录结构详解

```
portal-mygo/
├── cmd/portal/main.go          进程入口（约三步装配）
├── internal/
│   ├── domain/                 纯模型：project.go / task.go / server.go / deploy.go / vault.go
│   ├── storage/                store.go / model.go / history.go / deployhistory.go
│   │                           backup.go / export.go / secretref.go
│   ├── service/                project.go / task.go / deploy.go / backup.go / vault.go / update.go
│   ├── platform/               每个子包只做一件事
│   │   ├── exec/               子进程执行、输出清洗、进程组终止
│   │   ├── gitx/               git 命令封装（只读查询）
│   │   ├── remote/             ssh 远端执行 + rsync 同步
│   │   ├── keychain/           钥匙串 / DPAPI / 保险库加解密
│   │   ├── webdav/             坚果云客户端
│   │   ├── dock/               打开目录、默认程序、项目探测
│   │   ├── docs/               文档目录扫描与 Markdown 渲染
│   │   └── text/               查询归一化、片段截取
│   └── ui/
│       ├── shell/              app.go / pages.go / keymap.go / contracts.go
│       │   ├── apps/ layout/ nav/ notes/ forms/ probe/ shortcut/ backup/   会话状态子包
│       │   ├── docviewhost.go / gitviewhost.go / serverviewhost.go …       Host 适配
│       │   └── notify_darwin.go / notify_windows.go / notify_linux.go     平台差异
│       ├── pages/              纯视图：accounts doc git onboard overview palette
│       │                       runview server servers settings tasks vault
│       ├── docstate/ gitstate/ taskstate/ remotestate/ serverstate/
│       ├── accountstate/ vaultstate/ settingsstate/ onboardstate/ palettestate/
│       ├── exec/               运行状态与输出缓冲（任务页与服务器页共用）
│       ├── widget/             按钮、玻璃底、表单栅格、溢出菜单、空态
│       ├── design/             tokens.go：字号、间距、圆角、阴影、动效时长
│       └── icon/               内嵌图标资源
├── scripts/                    build.sh / package.sh / release.sh / publish-gitcode.sh
├── assets/ resources/          图标与「首次打开说明」
├── docs/                       架构、发布、规格与归档
├── .githooks/                  pre-commit / pre-push
├── .gitcode/workflows/ci.yml   GitCode 流水线（自建 macOS Runner）
├── .github/workflows/ci.yml    GitHub 镜像仓库流水线
├── Makefile                    唯一构建入口
└── mygo.json                   应用元信息 + 版本号唯一来源
```

### 4.1 三处结构性特点

**① state / pages / shell 三段式。** 每个功能域固定拆三包：状态与流程放 `<x>state`，纯视图放 `pages/<x>`，
`shell` 只保留 Host 适配。视图通过 `Host` 接口回调按钮、快捷键与外部打开能力，因此
`pages` 与 `<x>state` 都不引用 `shell`，可单独测试、单独迁移。

**② 契约接口收敛。** [contracts.go](../internal/ui/shell/contracts.go) 把页面对 `App` 的访问收敛为六组能力：
存储、提示、导航、快捷键、控件、平台服务。文件末尾用 `var _ moduleHost = (*App)(nil)` 做编译期断言，
任何签名变更都会先在这里报错，避免悄悄破坏模块侧调用。

**③ 路由即状态。** `ui.Router` 的路径决定当前页面，例如 `/p/<id>/tasks`、`/s/<id>`、`/accounts/<id>`；
`/s/new`、`/accounts/new` 复用同一页面表示新建。不额外维护「当前在哪个页面」的字段。

---

## 5. 状态管理模型

状态分三类，界限必须清晰，否则会出现「关掉页面数据没落盘」或「两个窗口抢提示」的问题。

| 类型 | 载体 | 生命周期 | 说明 |
| --- | --- | --- | --- |
| 持久化数据 | `App.store`（`*storage.Store`） | 永久 | 项目、服务器、账号、任务、部署、设置；修改后 `persist()` 全量原子写回 `portal.json` |
| 页面会话状态 | 各 `<x>state.Controller` | 关闭页面即丢弃 | 草稿、页签、搜索词、进行中标记 |
| 一次性提示 | `pending*` / `settingsPending*` 两组字段 | 渲染后清空 | 主窗口与设置窗口各一套，避免互相抢 |

数据文件划分：

| 文件 | 内容 | 设计原因 |
| --- | --- | --- |
| `portal.json` | 主数据 + `Version` 字段 | 单文件便于手工备份；读取时按版本迁移 |
| 任务输出历史 | 独立文件 | 输出体积大，避免主数据膨胀 |
| `deploy-history.json` | 部署历史（每服务器 20 条、全库 500 条） | 同上；损坏时备份为 `.bak` 后继续启动 |

---

## 6. 依赖校验机制

这是本项目与「靠 Code Review 守分层」的项目最大的差别：**分层规则被写成了可执行的 lint 规则**。

### 6.1 规则定义

规则位于 [.golangci.yml](../.golangci.yml) 的 `depguard` 段，共 7 组：

| 规则名 | 作用范围 | 禁止依赖 | 设计意图 |
| --- | --- | --- | --- |
| `domain` | `internal/domain/**` | 任何 `internal/` 包 | 纯模型不得产生任何耦合 |
| `platform` | `internal/platform/**` | storage、service、ui | 平台能力不认识业务与界面 |
| `storage` | `internal/storage/**` | service、ui | 防止存储与编排循环依赖 |
| `service` | `internal/service/**` | ui | 用例层不感知界面 |
| `controls` | `ui/widget/**`、`ui/design/**` | storage、service、platform | 控件保持纯展示，交互由调用方传入 |
| `pages` | `ui/pages/**` | `ui/shell` | 视图不得反向依赖外壳 |
| `pagestate` | 10 个 `<x>state` 包 | `ui/shell` | 状态包不得反向依赖外壳 |

规则以「禁止清单」表达而非「允许清单」，新增合法依赖不需要改配置；一旦出现反向依赖，报错信息直接给出中文原因。

### 6.2 执行链路（四道闸）

```
开发者保存代码
   │
   ├─ ① make deps        golangci-lint --enable-only depguard ./...
   │                     （只跑依赖规则，秒级）
   │
   ├─ ② pre-commit       make fmt-check vet
   │                     由 make hooks 启用 core.hooksPath=.githooks
   │
   ├─ ③ pre-push         make test + depguard
   │                     全量测试放推送前，避免每次提交都等待
   │
   └─ ④ CI               make doctor → fmt-check → vet → lint → cover-check
                         .gitcode/workflows/ci.yml，与本地 make ci 同源
```

关键设计：**CI 不重复写规则**，所有步骤都调用 Makefile target，本地与流水线永远一致，不会出现「本地过了 CI 挂」的规则漂移。

### 6.3 典型失败与处理

```bash
$ make deps
internal/ui/pages/doc/page.go:12:2: import 'cc.banmao.portal/portal/internal/ui/shell'
  is not allowed from list 'pages': pages 不能反向依赖 shell，宿主能力通过接口注入
```

处理原则：不改 depguard 规则迁就代码，而是在 `shell` 层新增 Host 接口方法（如 `docviewhost.go`），
把能力注入给视图。只有当「新增一层」确实不合理时才调整规则，并在提交信息中说明原因。

---

## 7. 关键子系统设计

| 子系统 | 位置 | 设计要点 |
| --- | --- | --- |
| 进程执行与停止 | `platform/exec` | stdout/stderr 合流逐行回调；停止时向**整个进程组**发信号，避免孤儿进程；PATH 用登录 shell 解析以识别用户本地安装的命令 |
| 远端执行 | `platform/remote` | `ssh -o BatchMode=yes`；输出清洗（去 ANSI、按 `\r` 切进度行） |
| 部署 | `platform/remote` + `service/deploy.go` | 上传到时间戳版本目录 → 全部成功才切 `current` 软链 → 失败保持旧版本；支持健康检查失败自动回滚、旧版本保留策略 |
| 凭据与保险库 | `platform/keychain` | 未建库走系统钥匙串；建库后 `SecretRouter` 切到本地密文，钥匙串只留解锁材料；Argon2id 派生密钥；复制密码后 30 秒清剪贴板 |
| 备份恢复 | `storage/backup.go` + `service/backup.go` | 只上传密文；坚果云保留最近 7 份；恢复先校验再确认，恢复前自动生成本机预恢复备份 |
| 自动更新 | `service/update.go` | 基于 mygo updater 插件（原生窗口固定 `zh-Hans`），发布说明取自 CHANGELOG 对应版本小节；更新源托管在 GitHub Releases `maculosa/portal`（`updates.github`），安装包镜像发布到 GitCode `maculosa/portal-mygo` |

---

## 8. 质量保障体系

| 手段 | 命令 | 阈值/规则 |
| --- | --- | --- |
| 格式 | `make fmt-check` | gofmt -l -s，有差异即失败 |
| 静态检查 | `make vet` | `go vet ./...` |
| Lint | `make lint` | golangci-lint v2：standard + misspell + depguard；测试代码豁免 errcheck |
| 依赖方向 | `make deps` | 见第 6 节 |
| 测试 | `make test` | `go test -count=1 ./...`（禁用缓存，避免误判通过） |
| 覆盖率 | `make cover-check` | `-coverpkg=./internal/...` 统一口径，总覆盖率 ≥ 85% |
| 数据竞争 | `make test-race` | 提交前或 CI 手动执行 |
| CI | `make ci` | 上述门禁串联 |

测试策略三条：

1. **假实现注入**：`fakePicker`、`fakeOpener`、`fakeRemote`、`fakeSecrets`、`fakeNutstore` 把外部世界收敛到内存。
2. **无头渲染断言**：用 mygo `ui.Tester` 构建界面、点击输入并断言文案与状态，不做截图比对。
3. **进程类测试用假脚本**：临时目录里放假 `ssh` / 假 `rsync`；等待条件一律轮询，不写固定 sleep。

---

## 9. 发布流程

### 9.1 版本号来源

唯一来源是 [mygo.json](../mygo.json) 的 `version` 字段。产物命名、更新窗口读取的发布说明都依赖它，
不要再引入第二个 VERSION 文件。

### 9.2 完整步骤

```bash
# 1) 确认工作区干净，查看自上次 tag 以来的变更
make notes

# 2) 升级版本（只改文件，不提交、不打 tag）
make bump BUMP=patch          # 或 minor / major，或 NEW_VERSION=1.4.3

# 3) 人工检查 CHANGELOG 后提交并打 tag
git add mygo.json CHANGELOG.md
git commit -m "chore(release): v1.4.3"
git tag -a v1.4.3 -m "Portal v1.4.3"

# 4) 打包各平台产物到 release/<版本>/
make package

# 5) 推送并上传到 GitCode 发行版
git push origin main --tags
make release
```

`make release` 内部顺序：校验 tag 存在 → 校验 GitCode 令牌 → `package.sh` 打包 → `publish-gitcode.sh` 查/建发行版并上传。

### 9.3 产物矩阵

| 平台 | 产物 | 备注 |
| --- | --- | --- |
| macOS Intel | `Portal <版本>-darwin-amd64.dmg` | 本机签名 + dmg 内附首次打开说明 |
| macOS Apple Silicon | `Portal <版本>-darwin-arm64.dmg` | 同上 |
| Windows x64 | `Portal-Setup-<版本>.exe` | 缺 `makensis` 时退化为免安装 `Portal.exe` |
| Linux x64 / arm64 | `.deb`、`.tar.gz`、`install.sh` | 无签名步骤 |

### 9.4 签名策略

`scripts/build.sh` 与 `scripts/package.sh` 共用同一套降级链：

```
Portal Dev（自签，推荐） → Apple Development → ad-hoc（身份每次变化）
```

固定身份的价值：覆盖安装复用同一条系统授权记录，自动更新链路稳定。ad-hoc 每次编译 cdhash 都变，
会让授权与更新不稳定，因此仅在无证书的机器上兜底。

macOS 打包后逐个执行 `codesign --verify --strict`，任一 `.app` 校验失败即整体失败；dmg 会挂载、
写入 `resources/首次打开说明.txt`、重新压缩并用同一身份签名。

### 9.5 发布前置条件

1. 当前版本已有 tag `v<version>`；
2. 提供 `GITCODE_TOKEN` 或写入 `~/.config/gitcode/token`；
3. 签名证书可用（见上）；
4. 打 Windows 安装器需要 `makensis`。

任一缺失时 `make release` 直接报出缺什么并退出，不静默跳过上传。

### 9.6 自动更新渠道与限制

应用内自动更新已启用：更新源托管在 GitHub Releases 公开仓 `maculosa/portal`（`mygo.json` 配置 `updates.github`），
利用 GitHub 稳定的 `releases/latest/download/update-<target>.json` 地址与版本化归档地址；安装包手动下载仍走
GitCode `maculosa/portal-mygo` 发行版（附件地址按 tag 区分，仅作安装包镜像）。

限制：1.8.0 及更早不带 `updates` 编译的旧包没有烧入更新源，需手动覆盖安装一次首个带更新的版本；macOS 的
`.app` 需放在用户可写目录（如 `/Applications`）才能自更新替换。

---

## 10. 扩展指引

| 场景 | 步骤 |
| --- | --- |
| 加一个项目页签 | `shell.go` 的 `tabNames`/`tabLabels` 加条目 → `pages.go` 的 `contentPage` 加分支 → 新建 state 与 pages 包 → `keymap.go` 注册快捷键 → 补 `ui.Tester` 测试 |
| 加一个平台能力 | `internal/platform/<能力>` 定义接口与实现（只依赖标准库）→ `App` 加接口字段 → `shell.New` 装配 → 测试工具提供假实现 |
| 改数据结构 | `domain` 加字段 → `storage` 按 `Version` 迁移 → 补「省略空值」「向前兼容读取」两类往返测试 |
| 新增页面域 | 按 state / pages / shell Host 三段式落地，并同步 `.golangci.yml` 的 `pagestate` 规则与架构文档 |

---

## 11. 已知约束与风险

| 项 | 现状 | 影响 |
| --- | --- | --- |
| 数据写入 | 全量原子写入，无冲突检测与合并 | 多机同时开启自动备份可能静默覆盖，恢复前必须比对本地与云端差异 |
| 定时任务 | 仅应用运行期生效 | 应用退出后不触发，不做后台常驻 |
| 部署上传 | 依赖系统 `rsync` | Windows 不自带，缺失时给出的中文安装指引；内置 SFTP 上传未实现 |
| 旧版自动升级 | 1.8.0 及更早包无更新源 | 旧包未烧入 feed/公钥，需手动下载覆盖安装一次 |
| macOS 签名 | 默认自签 | 首次打开需按 dmg 内说明放行，非公证分发 |
| CI 环境 | GitCode 无 macOS 托管资源池 | 必须注册自建 Runner（`self-hosted, macOS, arm64`），未注册时任务一直排队 |
