# Portal 「在终端中打开 / 用编辑器打开」自定义应用设计

日期：2026-10-12
状态：设计完成，待实现

## 1. 背景与目标

当前「在终端中打开」（项目目录与服务器 ssh）硬编码 WezTerm；「用编辑器打开」虽读
`Settings.Editor`（默认 `code`），但没有任何界面入口，实际等于硬编码。

目标：

1. 终端链路（项目目录、服务器 ssh 会话）与编辑器链路都支持选择外部应用；
2. 启动时自动识别系统里已安装的候选应用，并按优先级设定默认；
3. 选择持久化到设置，改动立即生效；
4. 不新增全局设置页——选择器放在对应动作按钮旁（就地切换）。

## 2. 数据模型

`store.Settings` 增加一个字段、澄清一个字段（均在 model.go）：

```go
// Terminal 是「在终端中打开」使用的终端应用 ID（见 core 终端候选表）；
// 空表示自动（探测结果第一项）。
Terminal string `json:"terminal,omitempty"`
// Editor 语义更新为编辑器应用 ID（vscode / cursor / zed …）；
// 旧值 code / cursor 与候选 ID 一致，旧配置继续生效。
Editor string `json:"editor"`
```

## 3. 应用探测（core/apps.go 新增）

### 3.1 候选模型

```go
type AppKind string // "terminal" / "editor"
type AppChoice struct{ ID, Name string } // ID 落盘（wezterm / iterm2 / terminal / code …），Name 显示
```

### 3.2 固定候选表（顺序 = 默认优先级）

| 类别 | ID | 显示名 | 探测方式 |
|---|---|---|---|
| 终端 | wezterm | WezTerm | CLI `wezterm` |
| 终端 | kitty | kitty | CLI `kitty` |
| 终端 | ghostty | Ghostty | CLI `ghostty` |
| 终端 | alacritty | Alacritty | CLI `alacritty` |
| 终端 | iterm2 | iTerm2 | App `iTerm.app` |
| 终端 | terminal | 系统终端 | App `Terminal.app`（系统内置，兜底恒可用） |
| 编辑器 | vscode | VS Code | CLI `code` 或 App `Visual Studio Code.app` |
| 编辑器 | cursor | Cursor | CLI `cursor` 或 App `Cursor.app` |
| 编辑器 | zed | Zed | CLI `zed` 或 App `Zed.app` |
| 编辑器 | subl | Sublime Text | CLI `subl` 或 App `Sublime Text.app` |
| 编辑器 | nova | Nova | App `Nova.app` |
| 编辑器 | bbedit | BBEdit | App `BBEdit.app` |
| 编辑器 | textedit | 文本编辑 | App `TextEdit.app`（系统内置，兜底恒可用） |

探测源：`exec.LookPath`（PATH）与 `os.Stat`（`/Applications`、`~/Applications`、
`/System/Applications/Utilities`）。结果按表序过滤，每类至少含系统兜底项。

### 3.3 选择解析

```go
// ResolveApp：id 命中候选表就用它；空或未命中回落第一项（自动默认）。
func ResolveApp(id string, detected []AppChoice) AppChoice
```

## 4. 打开执行（core/open.go、core/remote.go 改造）

### 4.1 终端 argv（表驱动，按 ID 分派）

| ID | 打开目录 | 打开 ssh |
|---|---|---|
| wezterm | `wezterm start --cwd <dir>` | `wezterm start -- ssh …`（现状不变） |
| kitty | `kitty --directory <dir>` | `kitty +kitten ssh …` |
| ghostty | `ghostty --working-directory=<dir>` | `ghostty -e ssh …` |
| alacritty | `alacritty --working-directory <dir>` | `alacritty -e ssh …` |
| iterm2 | `open -a iTerm <dir>` | osascript：`create window with default profile command "ssh …"` |
| terminal | `open -a Terminal <dir>` | osascript：`do script "ssh …"` + `activate` |

- CLI 型（前四个）无系统弹窗；iterm2 / terminal 的 ssh 走 osascript，首次会弹
  「Portal Dev 想控制终端」授权，属预期，界面提示里说明。
- kitty / ghostty / alacritty 的参数按各自 1.x 手册书写，真实机器首次使用时验证。

### 4.2 编辑器 argv

- CLI 型（code / cursor / zed / subl，探测到 CLI 时）：`<cli> <file>`
- App 型：`open -a "<App 名>" <file>`

### 4.3 注入与生效

```go
// core 定义，shell 实现：每次打开时查询，设置改动立即生效。
type AppChooser interface {
    Terminal() AppChoice
    Editor() AppChoice
}
func NewOpener(chooser AppChooser) Opener            // 签名变更（原为 editor string）
func NewSSHTerminal(chooser AppChooser) SSHTerminal  // 签名变更
```

shell 启动时 `core.DetectApps()` 探测一次并缓存；`appChooser` 读
`Settings().Terminal/Editor` 经 `ResolveApp` 解析。

## 5. 界面（设置页）

- 图标栏（rail）新增「设置」模块：齿轮图标，点击进入 `/settings`；设置页通栏显示，
  不渲染模块侧栏（侧栏只服务列表型模块）。
- 快捷键 **⌘,**（`ui.KeyComma`）在任何页面进入设置页；已在设置页时不重复入栈。
  与其他快捷键一致：每帧无条件注册、只对动作设条件。
- 设置页「外部应用」分区：
  - 终端：下拉，选项为「自动」+ 识别到的候选；显示值在自动时为
    「自动（当前生效名）」（让用户看到自动会选谁），选择后显示应用名。
  - 编辑器：同模式。
  - 切换立即写 `Settings.Terminal/Editor` 并 toast；选「自动」清空设置
    （打开时按候选表第一项解析）；选到与当前生效一致的项不写入也不提示。
- 各页不再有就地选择器（服务器页信息条与命令行、文档页左列、全局服务器页标题行
  均已移除），配置集中在一处。

> 修订（实现期）：历经三轮调整——▾ 紧凑菜单（省空间但入口隐晦）→ 页面内显式选择器
> （各页工具行宽度受限，实测会挤压「移除引用…」、文件名与保存状态）→ 最终按反馈
> 采用 macOS 惯例的**独立设置页**（rail 入口 + ⌘,），各页工具行恢复原布局。

> 修订（2026-10-13）：独立设置页 / 窗内模态弹窗 → 最终形态为**独立窗口**
> （`mygo.NewWindow` + `ui.View(a.settingsView)`）。这段记录两步演变，最终以末段为准。
>
> 第一步（窗内模态，`ui.Modal`）：入口不变、都不再切路由，`/settings` 路由与
> `moduleOf`/`defaultModulePath` 的 settings 分支一并删除，`App.settingsOpen`
> 是会话级开关（不落盘）；rail「设置」项不再参与模块派生，点击只打开设置、不切模块；
> 关闭方式为 Esc / 点击遮罩 /「关闭 Esc」按钮；顺带修掉设置原为通栏路由页时，
> 隐藏标题栏的顶部窗口条仍按三栏配色画出「侧栏段」色块（截图反馈的多余色块）。
>
> 第二步（独立窗口，按反馈再改）：
> - `settingsView` 是**窗口内容视图**（不再是叠在主窗口上的模态）：默认窗口 900×600
>   （与主窗口 1200×800 同比例 3:2，看起来是一套窗口）、最小 620×420，
>   `StateKey: "settings"` 记住位置与大小。
> - 窗口内是**左右两列**（按反馈再改）：左侧 `ui.Sidebar` 列分类，右侧是该分类的
>   标题 + 说明 + 若干小节（`settingsSection{subs}` 表驱动），随窗口高度滚动；
>   选中项记在会话态 `App.settingsSection`（空表示默认第一项），分类项的无障碍名是
>   「设置分类：<名>」。新增设置项 = 分类表加一项（或加一个小节）+ 内容构建函数。
> - 分类与命名（按反馈再改）：**个人偏好**（小节「默认应用」：终端 / 编辑器）、
>   **资产归属**（原「归属」）、**备份与导出**（小节「导出到本地文件」+
>   「坚果云备份（WebDAV）」，两者归为一类）、**快捷键**（各动作可在设置里录制新键位，
>   见 [快捷键自定义设计](2026-10-14-portal-shortcuts-custom-design.md)）、**关于 Portal**
>   （名称与版本「v<版本>」+ **「检查更新」按钮**、一句话说明、本机统计、数据文件位置 +
>   「在访达中显示」，版本取 `runtime/debug.ReadBuildInfo`，本地构建回落 dev；
>   数据路径由新增的 `store.Path()` 提供）。每个分类各有一个静态图标资源
>   （`icons/prefs.svg` 滑杆 / `icons/owners.svg` 楼宇 / `icons/backup.svg` 归档箱 /
>   `icons/keyboard.svg` 键盘 /
>   `icons/about.svg` 信息圈；见 `ui/shell/icons.go` 的 `//go:embed` 载入方式）。
> - 设置窗口**与主窗口一样隐藏标题栏**（`TitleBarStyle: TitleBarHidden`），
>   顶部由 `settingsTitleBarStrip` 自绘：左段与分类列表同色（`Surface`）并把红绿灯
>   包在栏内（`settingsNavWidthFor` 保证栏宽 ≥ 控件右缘 + 12），右侧内容段随窗口背景；
>   只有左段能拖动窗口（点按仍是选择分类）。平台不上报标题栏高度时不占位。
>   **Esc 仍关窗**。
> - 窗口是**单例**：`openSettingsWindow` 在已打开时只 `Show`+`Focus`，不重复创建；
>   关闭由 `Window.OnClosed` 收尾（清 `settingsWin`、`settingsOpen=false`，主窗口重绘
>   熄灭图标栏高亮）。`Parent: 主窗口`，避免设置窗口被主窗口盖住后找不到。
> - **窗口创建是注入依赖**（`App.openSettings` / `config.settingsWin`）：单元测试里
>   替换为非窗口实现，设置内容由 `ui.NewTester(app.settingsView, …)` 单独驱动，
>   入口测试只断言「走到了打开入口」。
> - **提示分两条通道**：设置窗口与主窗口各自渲染，共用一条提示会被先渲染的那个抢走，
>   因此设置里的动作（切换应用、增删归属、导出）走 `notifyInSettings` /
>   `notifySettingsAction`，在 `settingsView` 里由 `flushSettingsPending` 显示；
>   主窗口的提示不变。
> - **系统对话框跟随当前窗口**：设置窗口打开时，`askConfirm` 与「另存为」/目录对话框
>   的父窗口指向设置窗口（`dialogParent` / `rebindDialogWindows`），否则指向主窗口。
> - Esc 优先级不变：下拉弹层作为 overlay 先拿到按键，第一次 Esc 关弹层、第二次关窗口
>   （`TestSettingsEscClosesSelectFirst` 固定这一契约）。

> 修订（2026-10-14，检查更新）：**关于 Portal** 的版本行加「检查更新」按钮。
>
> - **core/update.go** 新增只读的 `UpdateChecker` 接口与 `gitcodeUpdater` 实现：
>   `NewGitcodeUpdater(url, token)`，url 为空用 `DefaultUpdateURL`
>   （本项目 GitCode 发布接口 `https://gitcode.com/api/v5/repos/maculosa/portal-mygo/releases`，
>   GitLab 风格 v5 API）。带令牌时同时设 `PRIVATE-TOKEN` 与 `Authorization: Bearer`；
>   状态映射 401/403 → `ErrUpdateAuth`、404 → `ErrUpdateNoRelease`；
>   响应容错解析（数组 / `{"releases":[…]}` / `{"data":[…]}`），版本取 `tag_name` 否则
>   `name`、地址取 `html_url` 否则 `web_url`、说明截断 400 字节。请求超时 15s、响应上限 1MiB。
> - 令牌存在系统钥匙串（`store.UpdateSecretRef = "update:token"`，全局唯一一条）：
>   「访问令牌」一行与坚果云应用密码同一套草稿语义（草稿只在内存，点「保存令牌」才写入，
>   「清除令牌」为危险动作、先二次确认）。只有更新源需要鉴权（如私有仓库）时才需填写。
> - **ui/shell/update.go**：`updateState` 会话状态（草稿 / 检查中 / 结果 / 错误 / 是否有更新）；
>   `aboutSettingBody` 里的版本行由 `updateRows` 渲染——名称 + 版本 + 按钮，下面是结果文案
>   （未查为空、失败红色、有更新强调色、否则「已是最新版本」）与「打开发布页」（`KindURL`）。
>   检查走 `asyncRun`（测试 win==nil 时同步执行），`a.updater` 为 nil 时按当前令牌构造真实实现。
> - 版本比较是纯函数 `compareVersions` / `versionNewer` / `isDevVersion`：按数字段从左到右、
>   段数不同按 0、段内非数字后缀忽略；开发构建（dev）不参与比较，只报更新源最新版本。
>   展示用 `versionLabel` 统一补前导 v，避免源已带 v 时出现 vv。

## 6. 兼容与回退

- `Opener` / `SSHTerminal` 接口不变 → UI 层 fake 与既有测试不受影响。
- `Settings.Editor` 旧值（code）与新 ID 一致；未命中候选表的值回落自动默认。
- 极端情况候选为空时，终端回退 `open -a Terminal`、编辑器回退 `open` 直接打开。

## 7. 测试计划

- core：探测表（注入 fake look / stat）、ResolveApp（命中 / 未命中 / 空）、
  各终端与编辑器的 argv 表驱动断言、opener 与 sshTerminal 新签名的既有测试更新。
- ui/shell：服务器页与文档页选择器渲染、切换后设置落盘与 toast、既有 fake 不受影响。
- ui/shell（设置独立窗口后）：入口（rail 点击 / ⌘,）只走到打开入口、不改路由；
  设置内容由 `ui.NewTester(app.settingsView, …)` 单独驱动（终端 / 编辑器切换、归属、
  导出等既有用例都改为这一构造）；Esc 关窗且弹层优先。
- ui/shell（左右两列后）：用例先经 `openSettingsSection(t, tt, "<分类名>")`
  点左侧分类项切到目标分类再操作其中的控件（导出与坚果云同在「备份与导出」分类，
  归属在「资产归属」）；分类切换由 `TestSettingsSectionSwitch` 覆盖（默认「个人偏好」、
  切换后右侧换内容、切回恢复），窗口条由 `TestSettingsTitleBarStrip` 覆盖
  （占位下移、控件很宽时左栏加宽、高度清零回退）。
- core（检查更新）：`core/update_test.go` 用 `httptest` 假更新源覆盖数组 / 包一层 /
  字段回落 / 鉴权头 / 401·403 / 404·空列表 / 其它状态 / 坏格式 / 缺版本号 / 截断。
- ui/shell（检查更新）：`update_test.go` 覆盖版本比较与文案（纯函数）、「关于 Portal」
  渲染、「检查更新」触发 `fakeUpdater` 并显示结果与「打开发布页」、鉴权与无版本提示、
  令牌保存 / 清除（危险动作需确认）与钥匙串联动。

## 8. 不做

- 不提供「自填任意命令」入口：选择限定在识别出的候选表内（后续需要再加）。
- 不做全局设置页：选择器就地放置，发现性最好。