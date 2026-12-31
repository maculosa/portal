# 参与开发

本文说明目录约定、依赖规则与本地检查流程。分层细节见 [架构说明](docs/architecture.md)，
打包与发布见 [构建与发布](docs/build-and-release.md)。

## 目录结构

```
cmd/portal/             进程入口：注册更新插件、创建窗口、装配 shell.App
internal/domain/        纯数据模型，不依赖任何其他 internal 包
internal/storage/       portal.json 读写、备份恢复、导入导出、凭据引用
internal/service/       跨存储的业务编排（备份、恢复、部署记录、更新）
internal/platform/      与界面无关的系统能力，每个子包只做一件事
internal/ui/design/     设计令牌与配色
internal/ui/widget/     自绘通用控件（按钮、空态、玻璃底等）
internal/ui/pages/      纯展示结构：只描述「长什么样」，不持有会话状态（已迁入 doc、git、tasks、server、servers、accounts、vault、settings、runview、projsettings）
internal/ui/docstate/   文档页的状态与读写流程，供 pages/doc 只读消费
internal/ui/gitstate/   Git 页的状态与加载流程，供 pages/git 只读消费
internal/ui/taskstate/  任务页的状态与运行流程，供 pages/tasks 只读消费
internal/ui/remotestate/ 服务器页签的远端执行与部署状态，供 pages/server 只读消费
internal/ui/serverstate/ 服务器库页的草稿、页签与连接测试状态，供 pages/servers 只读消费
internal/ui/accountstate/ 账号页签与账号管理页的草稿、引用与凭据状态，供 pages/accounts 只读消费
internal/ui/vaultstate/  密码库解锁弹层与设置页表单状态，供 pages/vault 只读消费
internal/ui/settingsstate/ 设置窗口的常量、会话表单状态与主题取值映射，供 pages/settings 消费
internal/ui/projsettingsstate/ 项目「设置」页签的子分类、基本信息草稿与分组/文档排除状态
internal/ui/onboardstate/  引导窗口的尺寸、步骤数与推进逻辑，供 pages/onboard 消费
internal/ui/palettestate/  命令面板的会话状态、候选模型、排序与执行分派，供 pages/palette 消费
internal/ui/workstate/  个人工作台的会话状态与纯派生（今日三段、收件箱排序、笔记列表、回顾统计）
internal/ui/bookmarkstate/ 书签模块的会话状态（列表筛选、编辑 / 分享 / 海报弹层、隐藏门禁与推荐生成标记）
internal/deploy/        与界面无关的部署目标、release/current 路径和阶段计划
internal/ui/exec/       运行状态与输出缓冲，任务页与服务器页共用
internal/ui/icon/       内嵌图标资源的解析，供外壳与页面视图共用
internal/ui/shell/      应用外壳：App、路由、页面与交互；页面模块的控制器在各子包
scripts/                构建、打包、发布脚本
.githooks/              提交与推送前的检查钩子（make hooks 启用）
docs/                   架构、构建发布等文档，历史材料在 docs/archive
```

新建目录时先判断它属于哪一层：属于哪一层就把文件放进去，不在 `internal/ui/shell` 根目录
平铺新文件。`shell` 根只放应用的装配、路由、主题、快捷键与外壳组件；页面模块的控制器
放 `shell/<模块>`，纯展示结构放 `ui/pages/<模块>`。

## 依赖方向

只允许自上而下，规则由 `.golangci.yml` 的 depguard 机器校验（`make deps`）：

```
internal/ui/shell  →  internal/service  →  internal/storage  →  internal/domain
        ↘            internal/platform/*        ↘
          internal/ui/widget、internal/ui/design、internal/ui/pages
```

| 包 | 不能依赖 |
| --- | --- |
| `internal/domain` | 其他任何 `internal` 包 |
| `internal/platform/*` | `storage`、`service`、`ui` |
| `internal/storage` | `service`、`ui` |
| `internal/service` | `ui` |
| `internal/cli` | `internal/ui`、`internal/platform`（只复用 service/storage/domain/deploy；本地进程由 service 装配，不启动 GUI） |
| `internal/ui/widget`、`internal/ui/design` | `storage`、`service`、`platform` |
| `internal/ui/docstate`、`internal/ui/gitstate`、`internal/ui/taskstate`、`internal/ui/remotestate`、`internal/ui/serverstate`、`internal/ui/accountstate`、`internal/ui/vaultstate`、`internal/ui/settingsstate`、`internal/ui/onboardstate`、`internal/ui/palettestate`、`internal/ui/helpstate`、`internal/ui/projsettingsstate`、`internal/ui/workstate`、`internal/ui/bookmarkstate` | `internal/ui/shell`（宿主能力通过接口注入） |
| `internal/ui/pages/*`（含 `pages/settings`） | `internal/ui/shell`（宿主能力通过接口注入） |

需要让下层用到上层能力时，不要反向引用：在上层定义一个 `Host` 接口，由 `*App` 实现并通过
构造函数注入（可参考 `internal/ui/pages/git`、`internal/ui/docstate` 的 `Host`）。

## 页面模块拆分路线

`internal/ui/shell` 根目录目前仍有较多页面文件，目标是把「视图」与「状态」彻底分开。
顺序如下（每步跑通 `make check` 再进下一步）：

1. **状态包迁出外壳**：把 `shell/<模块>` 的控制器与状态包迁到 `internal/ui/<模块>state`
   （或直接留在原处但不再被 `pages` 引用），这是视图包能立起来的前提。
2. **建视图包**：`internal/ui/pages/<模块>`，只接收 `domain` 数据、状态快照与 `Host` 接口，
   不含 `App`、不读写存储；先迁纯渲染文件（如文档预览、执行输出面板）。
3. **外壳只做适配**：`App` 实现各视图包的 `Host` 接口，`shell` 里只保留路由与装配，
   原来 `func (a *App) xxxPage` 收敛成几行的适配函数。
4. **测试跟随**：`ui.Tester` 用例留在 `shell`（用 `App` 构造场景），断言仍走无头渲染。

第 2 步的 depguard 规则已经写好：`internal/ui/pages/*` 不允许引用 `internal/ui/shell`，
一旦引用就会立刻失败，这正是想要的约束。

文档页、Git 页、任务页、服务器域、账号域、保险库域、设置域、引导域、命令面板与项目概览已经按这条路线走完前 3 步，可直接作为模板：

```
internal/ui/docstate/       ← 原 shell/doc：状态、控制器与正文搜索
internal/ui/gitstate/       ← 原 shell/git：状态、分页与分支过滤
internal/ui/taskstate/      ← 原 shell/tasks：状态、运行流程与定时检查
internal/ui/remotestate/    ← 原 shell/remote：远端执行、部署运行与批次状态
internal/ui/serverstate/    ← 原 shell/server：服务器草稿、页签与连接测试
internal/ui/accountstate/   ← 原 shell/account：账号草稿、引用与凭据状态
internal/ui/vaultstate/     ← 原 shell/vault 中的 UIState / FormState：解锁弹层与设置页表单状态
internal/ui/settingsstate/  ← 原 shell/settings* 的常量、FormState 与主题映射：设置窗口状态
internal/ui/onboardstate/   ← 原 shell/onboardpage.go 的常量与步骤推进：引导窗口状态
internal/ui/palettestate/   ← 原 shell/palette：会话状态、候选模型、排序与执行分派
internal/ui/helpstate/      ← 帮助页搜索词与选中主题
internal/ui/exec/           ← 原 shell/exec：运行状态与输出缓冲（多页共用）
internal/ui/pages/doc/      ← 原 shell/docpage.go、docrender.go：纯视图 + Host 接口
internal/ui/pages/git/      ← 原 shell/gitpage.go、gitmeta.go：纯视图 + Host 接口
internal/ui/pages/tasks/    ← 原 shell/taskpage.go、taskform.go、taskhistory.go：纯视图 + Host 接口
internal/ui/pages/server/   ← 原 shell/servertab.go、serverdeploytab.go、deploy*.go：项目服务器页签
internal/ui/pages/servers/  ← 原 shell/serverpage.go、serverform.go、serverpanels.go、serverbadges.go：服务器库页
internal/ui/pages/accounts/ ← 原 shell/accountpage.go、accountdetail.go、accountform.go、accountlib*.go：项目账号页签与账号管理页
internal/ui/pages/vault/    ← 原 shell/vaultview.go、vaultsecret.go、vaultmodal.go 的视图部分：设置页小节与解锁弹层
internal/ui/pages/settings/ ← 原 shell/settingspage.go、settingsfields.go、settingsowner.go、settingsnutstore.go、shortcutsview.go、update.go 的视图部分：设置窗口
internal/ui/pages/projsettings/ ← 项目「设置」页签纯视图（基本信息、三类分组与文档排除）
internal/ui/pages/onboard/  ← 原 shell/onboardpage.go 的视图部分：引导窗口与插图
internal/ui/pages/palette/  ← 原 shell/paletteview.go：命令面板输入框、结果列表与按键提示
internal/ui/pages/help/     ← 帮助主体与侧栏纯视图（shell 仅保留宿主适配）
internal/ui/shell/helpviewhost.go ← App 实现 help.Host / help.SidebarHost 的薄适配层
internal/ui/pages/overview/ ← 原 shell/overview*.go 的视图部分：项目概览摘要、信息卡与备注
internal/ui/pages/runview/  ← 原 shell/execview.go：多页共用的运行状态与输出面板
internal/ui/shell/docviewhost.go     ← App 实现 pages/doc.Host 的适配层
internal/ui/shell/gitviewhost.go     ← App 实现 pages/git.Host 的适配层
internal/ui/shell/taskviewhost.go    ← App 实现 pages/tasks.Host 的适配层
internal/ui/shell/serverviewhost.go  ← App 实现 pages/server.Host 的适配层
internal/ui/shell/serversviewhost.go ← App 实现 pages/servers.Host 的适配层
internal/ui/shell/accountviewhost.go ← App 实现 pages/accounts.Host 的适配层
internal/ui/shell/vaultviewhost.go   ← App 实现 pages/vault.Host 的适配层
internal/ui/shell/settingsviewhost.go ← App 实现 pages/settings.Host 的适配层
internal/ui/shell/onboardviewhost.go  ← App 实现 pages/onboard.Host 的适配层
internal/ui/shell/paletteviewhost.go  ← App 实现 pages/palette.Host 的适配层
internal/ui/shell/overviewviewhost.go ← App 实现 pages/overview.Host 的适配层
internal/ui/shell/projsettingsviewhost.go ← App 实现 pages/projsettings.Host 与 projsettingsstate.Host 的适配层
internal/ui/shell/dochost.go         ← App 实现 docstate.Host 的适配层
internal/ui/shell/githost.go         ← App 实现 gitstate.Host 的适配层
internal/ui/shell/taskhost.go        ← App 实现 taskstate.Host 的适配层
internal/ui/shell/remotehost.go      ← App 实现 remotestate.Host 的适配层
internal/ui/shell/serverhost.go      ← App 实现 serverstate.Host 的适配层
internal/ui/shell/acchost.go         ← App 实现 accountstate.Host 的适配层
```

### 下一阶段计划

1. **Shell 模块化收敛**：以现有 `pages/<module>` 与 `*state` 为边界，逐个把仍留在
   `shell` 根目录的视图动作、路由适配和 `*viewhost.go` 迁入对应模块包；`App` 只保留
   装配、路由与跨模块协调。`contracts.go` 中尚未被实际消费的 `moduleHost` 总接口不再
   扩张，改为各模块的小接口。每迁移一个模块执行 `make check`，并在 `.golangci.yml`
   增加该模块的依赖约束；以 shell 根目录生产代码行数、`App` 字段数不再增长为验收指标，
   不做一次性重写。
2. **CLI（`portalctl`）**：只读命令 `projects list`、`servers list`、`tasks list`、
   `deploy history` 之外，已开放 `task run <项目> <任务>` 和
   `deploy <服务器> --project <项目> --dry-run`。入口为 `cmd/portalctl`，构建命令为
   `make cli`；查询、任务执行/历史与部署计划在 `internal/service`，参数和输出在
   `internal/cli`，共享部署路径规则在 `internal/deploy`。

   App 通过 `LoadForApp` 长期持有 App/data 两把 OS 锁，退出 flush 后释放；CLI 写操作在
   data 锁内重新加载，App 运行时立即拒绝，其他 CLI 持锁按 `--lock-timeout` 等待。
   `task run` 只保存 `history.json`，不重写 `portal.json`；`deploy --dry-run` 是只读预检，
   不执行构建/SSH/rsync、不写历史。真实 `deploy`、回滚、任务停止和数据增删改尚未开放。
   旧版 App 不识别锁，新旧混跑仍可能覆盖；也没有 IPC/热重载。后续新的 CLI 用例编排仍应先
   下沉到 `service`，禁止在 `cli` 直接引用 `internal/platform` 或复制 GUI 执行逻辑。

## 本地检查

```bash
make hooks          # 一次性启用 .githooks（提交前 fmt-check + vet，推送前 test + deps）
make check          # 格式 + go vet + 全量测试
make deps           # 分层依赖方向（depguard）
make cover-check    # 总覆盖率阈值（默认 85%）
make cover-packages # 每个 internal 包的覆盖率清单
make ci             # CI 完整入口：fmt-check + vet + deps + lint + cover-check
```

CI 运行 `make ci`，与本地保持一致。改动包路径或新增分层时，同步更新 `.golangci.yml` 的
depguard 规则与 [架构说明](docs/architecture.md)，否则边界会悄悄失效。

## 代码约定

- 格式由 `gofmt -s` 定稿（Tab 缩进）；文本文件用 4 空格，YAML / JSON / Markdown 用 2 空格，
  Makefile 必须用 Tab（见 `.editorconfig`）。
- 文件头写功能、作者、日期；导出标识符必须有中文注释，函数注释写明参数、返回值与错误来源。
- 每行不超过 120 字符；错误用 `errors.New` / `fmt.Errorf` 包装，不用 `panic` 处理可预期错误。
- 提交信息：`<类型>: <简短描述>`，类型取 `feat` / `fix` / `refactor` / `test` / `docs` / `chore` / `ci`。

## 测试

- 新增功能必须带单元测试；UI 逻辑优先用 `ui.Tester` 做无头断言（点击、输入、断言文案与状态）。
- 外部世界（Finder、git、ssh、钥匙串、坚果云、剪贴板）一律通过接口注入假实现，测试不触达真实系统。
- 进程类用例用临时目录里的假脚本，等待条件用轮询；避免固定 `sleep`。
