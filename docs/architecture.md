# 架构说明

本文说明 Portal 的分层、状态管理与关键子系统。目录层面的介绍见 [README](../README.md)。

## 1. 分层与依赖方向

```
cmd/portal/main.go
  └── internal/ui/shell        应用外壳：App、路由、页面与交互
        ├── internal/service   跨存储的业务编排（备份、恢复、部署记录、只读列表、更新）
        ├── internal/storage   portal.json 读写、导入导出、凭据引用、只读加载
        ├── internal/platform 无业务语义的系统能力
        ├── internal/ui/pages  纯展示结构（doc / git / tasks / server / servers / accounts / vault / settings / onboard / palette / help / overview / runview，宿主能力通过接口注入）
        ├── internal/ui/docstate 文档页的状态与读写流程
        ├── internal/ui/gitstate Git 页的状态与加载流程
        ├── internal/ui/taskstate 任务页的状态与运行流程
        ├── internal/ui/remotestate 服务器页签的远端执行与部署状态
        ├── internal/ui/serverstate 服务器库页的草稿、页签与连接测试状态
        ├── internal/ui/accountstate 账号页签与账号管理页的草稿、引用与凭据状态
        ├── internal/ui/vaultstate 密码库解锁弹层与设置页表单状态
        ├── internal/ui/settingsstate 设置窗口的常量、会话表单状态与主题映射
        ├── internal/ui/onboardstate 引导窗口的尺寸、步骤数与推进逻辑
        ├── internal/ui/palettestate 命令面板的会话状态、候选模型、排序与执行分派
        ├── internal/ui/helpstate 帮助页的搜索词与选中主题
        ├── internal/ui/projsettingsstate 项目「设置」页签的子分类、基本信息草稿与分组/文档排除状态
        ├── internal/ui/workstate 个人工作台四页（今日 / 收件箱 / 笔记 / 回顾）的会话状态与纯派生函数
        ├── internal/ui/bookmarkstate 书签模块的会话状态（列表筛选、编辑 / 分享 / 海报弹层、隐藏门禁与推荐生成标记）
        ├── internal/deploy    与界面无关的部署目标、release/current 路径和阶段计划
        ├── internal/ui/exec   运行状态与输出缓冲（任务页与服务器页共用）
        ├── internal/ui/icon   内嵌图标资源的解析
        ├── internal/ui/widget 自绘控件
        └── internal/ui/design 设计令牌
internal/domain                纯数据模型，不依赖任何上层

cmd/portalctl/main.go
  └── internal/cli             参数解析、锁内加载、退出码与文本/JSON 输出
        └── internal/service   查询 DTO、任务执行/历史与部署计划，不经过 mygo 或 shell
              ├── internal/deploy   共享部署计划纯规则
              └── internal/platform/exec  仅由 service 装配本地进程 Runner
```

依赖只允许自上而下：

| 包 | 允许依赖 | 说明 |
| --- | --- | --- |
| `internal/domain` | 标准库 | 纯结构体与常量，任何包都可以引用 |
| `internal/platform/*` | 标准库、少量第三方 | 每个子包只做一件事，不引用 `storage` / `service` / `ui` |
| `internal/storage` | `domain` | 负责一致性、迁移与落盘，不做界面相关判断 |
| `internal/deploy` | `domain`、`platform/remote`、标准库 | 部署引用解析、目标校验、release/current 路径与阶段清单；不执行传输或命令 |
| `internal/service` | `storage`、`domain`、`platform/*`、`deploy` | 跨存储用例、任务执行与历史、部署计划；只读列表 DTO 不包含命令、环境变量或凭据 |
| `internal/cli` | `service`、`storage`、`domain`、`deploy`、标准库 | `portalctl` 适配层，不导入 `mygo` / `ui` / `shell` / `platform`；`task run` 经 service 执行，`deploy` 仅开放预检 |
| `internal/ui/pages/*` | `domain`、`platform/*`、`exec`、`docstate`/`gitstate`/`taskstate`/`remotestate`/`serverstate`/`accountstate`/`vaultstate`/`settingsstate`/`onboardstate`/`palettestate`/`helpstate`/`projsettingsstate`/`bookmarkstate` | 只描述「长什么样」，不引用 `shell` |
| `internal/ui/docstate`、`internal/ui/gitstate`、`internal/ui/taskstate`、`internal/ui/remotestate`、`internal/ui/serverstate`、`internal/ui/accountstate`、`internal/ui/vaultstate`、`internal/ui/settingsstate`、`internal/ui/onboardstate`、`internal/ui/palettestate`、`internal/ui/helpstate`、`internal/ui/projsettingsstate`、`internal/ui/workstate`、`internal/ui/bookmarkstate` | `domain`、`platform/*`、`exec` | 页面状态与读写流程，不引用 `shell` |
| `internal/ui/exec` | `domain`、`platform/*`、`service`、`ui` | 运行状态与输出缓冲；`HistoryCapture` 是 service 共用类型的 UI 兼容别名 |
| `internal/ui/shell` | 以上全部 | 只在本层做界面与交互 |

这张表由 `.golangci.yml` 的 depguard 规则机器校验：`make deps`（CI 的 `make ci` 也会跑）
在出现反向依赖时直接失败，不靠人工评审兜底。

`internal/ui/shell/contracts.go` 把页面模块对 `App` 的访问收敛成六组能力接口（存储、提示、导航、
快捷键、控件、平台服务），页面模块只通过这些接口读写状态，避免直接摸 `App` 的内部字段。

## 2. 入口与装配

`cmd/portal/main.go` 只做三件事：注册 mygo 更新插件、创建窗口、把真实实现装配进 `shell.App`：

```go
app, err := shell.New(dir)                 // dir 是 mygo.PathUserData
app.SetUpdateCheck(updater.CheckForUpdates) // 设置页「检查更新」
app.ApplyStoredTheme()                      // 创建窗口前应用上次的外观
```

`cmd/portalctl/main.go` 是独立 CLI 入口，通过 `signal.NotifyContext` 响应 Ctrl-C/SIGTERM，
并由 `internal/cli` 调用 `service.Core`。只读查询与 `deploy --dry-run` 使用
`storage.LoadReadOnly`，不会创建锁文件、备份损坏 JSON 或保存数据；因此 App 运行时仍可预检。
`task run` 则先获取写锁并在锁内重新加载，每次尝试结束只追加/保存 `history.json`，
不无条件重写 `portal.json`。

默认读取系统配置目录下的 `Portal`（不存在时回退 `portal`），也可用全局参数 `--data-dir`
指向隔离的测试数据。列表 `--json` 输出稳定数组，空结果为 `[]`；`task run --json` 的
stdout 只有一个结果对象，实时日志写 stderr。任务非零退出返回原退出码，超时为 124、
取消为 130，参数错误为 2，锁/数据/历史/输出错误为 1。真实 `deploy` 尚未开放；
未带 `--dry-run` 时在读取数据前以退出码 2 拒绝。

### App 与 CLI 的跨进程锁

`storage.LoadForApp` 在启动时获取 `portal.app.lock` 与 `portal.json.lock`，并由
`App.Flush` 在最后一次 `Save()` 后释放。锁由操作系统维护，进程崩溃或被强杀后自动释放；
锁文件本身会保留，**不能以文件是否存在判断是否有进程持锁**。同进程另有目录级令牌，
规避不同平台对重复文件句柄加锁的行为差异。

CLI 写操作先探测 App 存活锁：新版 App 正在运行时立即返回 `ErrAppRunning`，提示先退出
Portal，不等待其退出。另一个 `portalctl` 持有数据锁时按 `--lock-timeout` 等待，默认 10s；
显式 `--lock-timeout=0` 表示只尝试一次。等待可被 context 取消。`Load` / `LoadReadOnly`
本身不加锁，普通只读命令也不创建锁文件。

**兼容性边界**：锁只约束本版本及之后的 App/CLI。旧版 App 不识别这两个锁文件，
新旧版本同时运行仍可能用旧内存覆盖新数据；升级后应避免与旧版 App 混跑。
本批也没有实现 IPC、热重载或第二实例唤醒，CLI 写入后运行中的新版 App 不会自动刷新。

首次启动会先弹引导窗口，引导结束后由 `OnClosed` 回调显示主窗口。`shell.New` 内部把系统实现
（文件夹选择、打开程序、git、进程执行、ssh / rsync、钥匙串、坚果云）装进 `App` 的接口字段；
测试里换成内存假实现，因此绝大多数 UI 逻辑可以无头运行。

## 3. 状态管理

状态分三类，界限清晰：

1. **持久化数据**：`App.store`（`*storage.Store`）持有项目、服务器、账号、任务历史、部署记录与设置，
   任何修改后调用 `persist()` 写回 `portal.json`。数据结构带 `Version`，读取时按版本迁移。
2. **页面会话状态**：每个页面模块一个 `Controller`（`nav`、`layout`、`probe`、`apps`、`gitstate`、`taskstate`、
   `docstate`、`serverstate`、`remotestate`、`accountstate`、`vaultstate`、`settingsstate`、`onboardstate`、`palettestate`、`projsettingsstate`、`workstate`、`bookmarkstate`），负责草稿、页签、搜索词、进行中标记等易失状态，
   关闭页面即丢弃。视图包（如 `ui/pages/doc`、`ui/pages/git`、`ui/pages/tasks`、`ui/pages/server`、
   `ui/pages/servers`、`ui/pages/accounts`、`ui/pages/vault`、`ui/pages/settings`、`ui/pages/onboard`、`ui/pages/palette`、`ui/pages/overview`）只读取这些状态，通过 `Host`
   接口把按钮、快捷键与外部打开等能力回调给外壳。
3. **一次性提示**：`pending*` 与 `settingsPending*` 两组字段。主窗口与设置窗口各一套，避免同一时刻
   两个窗口渲染时互相抢走提示。

**路由即状态**：`ui.Router` 的路径决定当前页面，例如 `/p/<id>/overview`、`/s/<id>`（服务器库）、
`/accounts/<id>`（账号库）。项目页的七个页签定义在 `shell.go` 的 `tabNames` 与 `tabLabels`：
概览、任务、Git、文档、服务器、账号、设置；`/s/new`、`/accounts/new` 复用同一页面表示新建。

## 4. 关键子系统

### 进程执行与停止（`platform/exec`）

任务在项目目录下执行命令，stdout / stderr 合流后逐行回调到界面。停止时不是只杀 shell，而是向
**整个进程组**发信号，避免 `cmd &` 之类的后台子进程变成孤儿。测试用一个会写 PID 文件并 `sleep`
的假脚本验证「子进程也被终止」，等待一律用轮询而非固定睡眠。

### 远端执行与同步（`platform/remote`）

- `RemoteRunner`：`ssh -o BatchMode=yes ...` 执行远端命令，输出清洗（去 ANSI 转义、按 `\r` 切进度行）。
- `SyncEngine`：构造 `rsync -avz --human-readable` 参数，支持端口、用户、排除项与 `--delete`；
  同样以进程组方式停止。

### 凭据与保险库（`platform/keychain`）

- 未创建密码库时，密码直接写入系统钥匙串；创建密码库后，`SecretRouter` 把读写切到本地加密文件，
  钥匙串只保留托管的解锁材料。
- 密码库用 Argon2id 派生密钥，校验失败、文件损坏都只报错不覆盖原文件。
- 界面层复制密码后启动 30 秒清除守卫（`clipboardGuard`），到期把剪贴板还原。

### 备份与恢复（`storage/backup.go` + `service/backup.go`）

- 备份由元数据（`portal.json` 的导出）与保险库密文两部分组成；只上传密文，明文密码永不落盘到远端。
- 坚果云按目录保留最近 7 份，超出部分在下次上传时清理。
- 恢复先校验备份可解析再弹确认；旧版（V1 明文）备份走单独的提示文案，恢复后同样重建凭据引用。

### 书签管理（`service/bookmark` + `platform/share` + `platform/poster` + `platform/llm` + `platform/webmeta`）

- **数据与密文**：普通书签按 `Category` 分类，`Frequent` / `Favorite` 为两个独立标记视图；隐藏书签在
  `portal.json` 里只留 `Hidden=true` 的占位，地址 / 标题 / 摘要经 `storage.EncodeBookmarkSecret` 序列化后
  以引用名 `bookmark:<id>` 写入密码存储（真实实现由 `SecretRouter` 落到 `vault.portalvault`），
  页面上的隐藏视图用 `systemauth` 校验电脑登录密码（门禁状态机在 `bookmarkstate.Controller.Gate`，
  闲置 5 分钟自动上锁，`Flush` 与 `resetSession` 也会上锁并封存内存明文）。
- **每日推荐**：今日页顶部卡片由 `bookmark.Recommender` 生成并缓存到当天的 `DailyRecommend`。
  配置齐全（启用 + Endpoint + Model + 密码库里的 `llm:apikey`）时调用 OpenAI 兼容
  `/chat/completions`，任何失败（非 2xx、超时、非法 JSON、新书签地址重复）都降级到本地的
  `Offline` 规则并标注「离线推荐」；离线候选与文案模板固定，同一天结果稳定可复现。
- **限时分享**：`platform/share` 在当前进程内起一个 HTTP 服务（默认 `127.0.0.1:0` 随机端口，
  可在设置里固定端口），`/s/<token>` 经 `shareResolver` 校验撤销 / 过期 / 次数，访问成功记一次
  书签访问；链接只在 Portal 运行期间有效，删除书签或撤销令牌立即失效。
- **海报卡片**：纯 Go 由 `platform/poster` 用 `golang.org/x/image` 画 PNG（中文内嵌 Fusion Pixel
  字体，位图资源在 `assets/fonts/`），三平台渲染一致；导出走 `fileSaver` 另存为 PNG 并提供
  「打开所在文件夹」的 toast 动作。
- **网址自动识别**：新建 / 编辑书签时，地址输入停止 0.8 秒后（或点「重新识别」）触发
  `bookmark.Enricher`：`platform/webmeta` 抓取网页 HTML 并提取标题 / 摘要（优先 Open Graph /
  Twitter 卡片，其次 `<title>` 与 description，按 Content-Type 与 meta charset 自动解码，限制
  超时、重定向次数与响应体大小）；大模型客户端与每日推荐共用同一配置门槛
  （`App.newLLMClient`），按现有分类给出建议或新分类，未配置 / 锁库 / 失败时降级为本地关键词规则
  匹配现有分类并提示「未生成 AI 分类」。结果回到主线程后按「只填空字段」回填：标题、摘要为空才填，
  分类在用户未选现有分类也未填新分类时才填（现有分类写回下拉，新分类写进「新分类名」）；
  每次识别带递增序号，弹层关闭或地址已改后的过期结果直接丢弃（防抖与序号状态在
  `bookmarkstate.EditorState`）。
- **模型厂商预设**：设置页「模型」在「服务地址 / 模型名」之上提供「模型厂商」下拉，选项来自
  `domain.LLMProviders()` 的固定 8 项（OpenAI、DeepSeek、通义千问、智谱 GLM、Kimi、硅基流动、
  OpenRouter、Ollama，每次返回新切片防篡改）；`domain.LLMSettings.Provider` 记预设 ID（空串或
  `domain.LLMProviderCustom` 表示手动配置，`Normalize` 去空白）。选预设由 `App.setLLMProvider`
  写入该厂商的兼容地址与推荐模型并提示确认 API Key 归属（不动启用开关与 API Key）；选「自定义（手动填写）」
  只改标记、保留已填地址与模型名；手动把地址改得与所选预设不同时 `saveLLMSettings` 自动转为 custom，
  只改模型名则保留厂商标记。预设 ID 与显示名的互转在 `settingsstate` 的 `LLMProviderOptions` /
  `LLMProviderLabel` / `LLMProviderIDOfLabel`（空串与未知值回落自定义）。
  预设只是填表捷径：是否调用大模型仍只看启用开关、地址、模型名与密码库里的 API Key。
- **展示方式**：书签列表支持「卡片视图」与「列显示」两种展示方式，默认卡片视图——用 `ui.Grid` +
  `ui.Fr(1)` 把书签排成多列卡片网格（每张卡片展示标题、域名、分类徽标与标记、摘要与访问次数），
  列数由 `bookmarkCardColumnsFor(窗口宽, 图标栏宽, 侧栏宽)` 按单卡最小宽度 300、间距 16 算出（至少 1 列）。
  卡片上不摆动作按钮：8 个动作（打开 / 复制 / 编辑 / 常用 / 收藏 / 分享 / 海报 / 删除）收进整张卡片的
  右键菜单（`bookmarkCardMenu`，按组分隔线分组、删除用危险色），左键单击卡片即选中并在
  **应用内网页窗口**打开（复用键 `bookmark:<书签ID>`，标题用书签标题，`openWebWindow`）；右键只弹菜单、
  不触发打开；隐藏书签未解锁占位时单击只给「尚未解锁」提示，右键菜单除「删除」外全部禁用。
  卡片本身是一枚可聚焦的按钮（`widget.FocusRing(card, design.RadiusLG).Focusable()` + `Clicked()`）：
  Tab 能到达并画出焦点环，Enter / Space 与左键单击同效，聚焦时 Shift+F10 与菜单键由 mygo 的
  `menuKey` 就地弹出同一份 `bookmarkCardMenu`；未选中卡片悬停时底面从 `GraphitePanel` 抬亮到
  `GraphiteRaised`、描边换 `GraphiteLineStrong`（选中态优先，用强调色描边与 `GraphiteAccentSoft` 底）。
  动作定义只有一份（`bookmarkActionsFor`），列显示的按钮行与卡片右键菜单共用同一批文案、语义与禁用规则。
  书签的「打开」一律走内置浏览器（`openBookmark`，仍只放行 http/https），记录访问次数与时间后落盘；
  今日推荐的「打开已添加书签」同样如此，只有「预览新推荐」（还不是书签）与账号 / 服务器面板按各自设置
  选择系统浏览器或内置窗口。展示方式存 `domain.BookmarkSettings.Layout`（默认卡片视图存空串，
  `EffectiveLayout` 归一未知值），可在书签页页头用分段控件切换或到设置页「书签与分享 → 书签展示方式」
  下拉修改，切换后立即落盘（`a.persist()`）并给出提示，重启后保持上次选择。

### 自动更新

基于 mygo 的 updater 插件，原生更新窗口用 `native.New(updater.Options{Language: "zh-Hans"})` 固定简体中文。
更新源托管在 GitHub Releases `maculosa/portal`（`mygo.json` 的 `updates.github`，Ed25519 签名更新包），
安装包镜像发布到 GitCode `maculosa/portal-mygo`。发布说明取自 `CHANGELOG.md` 中与 `mygo.json` 版本号对应的小节，
因此发版时必须同时更新两处；`make release` 按「GitHub 草稿 → GitCode 安装包 → GitHub 发布 latest」顺序执行，
详见 [构建与发布](build-and-release.md)。

## 5. 测试策略

- **假实现注入**：`fakePicker`、`fakeOpener`、`fakeProber`、`fakeRemote`、`fakeSync`、`fakeSecrets`、
  `fakeNutstore` 等把外部世界收敛到内存，界面逻辑可在无窗口环境完整跑通；应用内网页窗口由
  `App.webOpen`（`fakeWebOpen`）记录「复用键 / 标题 / 地址」，无需真实原生窗口。
- **无头渲染断言**：用 mygo 的 `ui.Tester` 构建界面、点击、输入并断言文案与状态，而不是截图比对。
- **进程类测试**：用临时目录里的假脚本（假 `ssh`、假 `rsync`）验证参数拼接、输出清洗与进程组终止；
  等待条件一律轮询，超时上限留足（并发跑全量测试时进程创建会变慢）。
- **覆盖率口径**：`make cover-check` 用 `-coverpkg=./internal/...` 合并所有测试的插桩结果，
  总覆盖率低于 `COVER_MIN`（默认 85%）即失败。

## 6. 扩展指引

**加一个项目页签**：在 `shell.go` 的 `tabNames` / `tabLabels` 增加条目 → `pages.go` 的 `contentPage`
增加分支 → 新建页面文件与 `Controller` → 在 `keymap.go` 注册页签快捷键 → 补 `ui.Tester` 测试。

**加一个平台能力**：在 `internal/platform/<能力>` 下定义接口与真实实现（只依赖标准库），
在 `App` 增加接口字段，在 `shell.New` 装配真实实现，并在测试工具里提供假实现。

**改数据结构**：在 `internal/domain` 增字段 → `storage` 读取时按 `Version` 迁移 →
更新 `storage` 与 `service` 的往返测试（含「省略空值」与「向前兼容读取」两类用例）。
