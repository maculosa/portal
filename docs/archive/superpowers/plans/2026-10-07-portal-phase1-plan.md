# Portal Phase 1 实现计划

依据：[2026-10-07-portal-phase1-design.md](../specs/2026-10-07-portal-phase1-design.md)（已确认）

## 约定

- 每步完成即验证：`go build ./... && go test ./...`；通过后小步提交（conventional commits）
- 手工运行：`go tool mygo dev`（go.mod 已声明 `tool github.com/egoist/mygo/cmd/mygo`）
- 文件名冲突提醒：我们的包名不能叫 `ui`（与框架 `ui` 同名会混淆），根视图落在 `ui/shell`（package `shell`），设计文档 §3.2 已同步
- `core` 不 import `store`：`Probe(path string)`、`Open(kind, path)` 只收路径，`ui` 同时依赖两者

## 已核实的框架 API（实现时直接使用）

| 用途 | API |
|------|-----|
| 用户数据目录 | `mygo.App.Path(mygo.PathUserData)` → `~/Library/Application Support/Portal` |
| 文件夹选择 | `mygo.Dialog.Open(mygo.OpenDialogOptions{Directory: true, Title: ...})` |
| 主线程回写 | `win.Update(func(){ ... })`（后台 goroutine 结果回写并重绘） |
| 拖入文件 | `win.OnFileDrop(func(e *mygo.FileDropEvent))` |
| 菜单 | `mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{{Label:..., Accelerator:"CmdOrCtrl+O", Click: func(*mygo.MenuItem, *mygo.Window){...}}}))` |
| 退出兜底 | `mygo.App.OnQuit(func())` |
| 侧边栏 | `ui.Sidebar(c, &selected, fn)` / `ui.SidebarSection(c, title, &open, fn)` / `ui.SidebarItem(c, id, nil, label)` |
| 页签 | `ui.Tabs(c, &idx, "概览", "任务", "Git", "服务器")` |
| 路由 | `ui.NewRouter("/")`、`Push`、`Path()`、`View(c, fn)`、`r.Match("/p/{id}/{tab}")`、`r.Param("id")`、`r.Title(...)` |
| 文本输入 | `ui.TextInput(c, &s)`、`ui.TextArea(c, &s)`；事件用 `Element.Changed()/Submitted()/Focused()` |
| 提示 | `c.Toast(message)`（Context 方法，几秒后自动消失） |
| 视图测试 | `ui.NewTester(view, w, h)`：`Click/Type/HasText/Texts/Find/Press/Release/Move/Key` 等，无窗口运行 |
| SVG 图标 | `ui.ParseSVG(data)`；侧边栏图标可传 `nil`，本期不用图标 |

## 步骤 1：store 包（数据与持久化）

文件：`store/model.go`、`store/store.go`、`store/store_test.go`

- `model.go`：`Project`（ID/Name/Path/Description/Tags/Notes/CreatedAt/UpdatedAt/LastOpenedAt）、`Settings`（Editor 默认 `"code"`）、`Document`（Version=1/Settings/Projects），带结构体与字段中文注释、json tag
- `store.go`：
  - `Load(dir string) (*Store, error)`：读 `portal.json`，文件不存在 → 空库；解析失败 → 原文件改名 `portal.json.bak`、返回空库并把原因记为 `Warning` 供 UI toast
  - `(*Store) Save() error`：**原子写**——同目录 `os.CreateTemp` → 写入 → `Close` → `os.Rename` 覆盖
  - 查询与变更：`Projects()`、`ByID(id)`、`ByPath(path)`（路径先 `filepath.Clean` 归一化再比较）、`Add(p Project)`、`Remove(id)`、`Update(id, fn func(*Project))`
  - ID 生成：`crypto/rand` 6 字节 → 12 位十六进制
- 测试：Save→Load 往返一致；文件不存在返回空库；损坏文件恢复出 `.bak` 且库为空；重复路径 `ByPath` 命中；未知 version 可读

验证：`go test ./store`

## 步骤 2：core 包（探测与外部打开）

文件：`core/env.go`、`core/probe.go`、`core/open.go`、`core/probe_test.go`、`core/open_test.go`

- `env.go`：窄接口与类型
  ```go
  type OpenKind string // KindFinder / KindTerminal / KindEditor
  type Picker interface{ PickFolder() (string, error) }
  type Opener interface{ Open(kind OpenKind, path string) error }
  type Prober interface{ Probe(path string) Info }
  ```
  并定义内部 `execFunc func(ctx context.Context, name string, args ...string) error`，生产包装 `exec.CommandContext`，测试注入记录器
- `probe.go`：`Probe(path string) Info`（结构见设计 §4.4）
  - 路径有效性：`os.Stat` 且为目录
  - 技术栈标志文件：`go.mod`→Go、`package.json`→Node、`pubspec.yaml`→Flutter、`Cargo.toml`→Rust、`pyproject.toml`/`requirements.txt`→Python、`Package.swift`→Swift
  - git：`rev-parse --is-inside-work-tree` → `rev-parse --abbrev-ref HEAD`（返回 `HEAD` 表示 detached，改用 `rev-parse --short HEAD`）→ `status --porcelain` 判断 Dirty
  - 所有命令 `context.WithTimeout(5s)`；失败写入 `Info.Err`，不影响其他字段
- `open.go`：
  - Finder：`open <path>`；终端：`wezterm start --cwd <path>`；编辑器：`settings.editor` 命令 + 路径（默认 `code`）
  - 生产 Picker：包装 `mygo.Dialog.Open`（需要 `*mygo.Window` 作 Parent，在窗口创建后注入）
- 测试：临时目录放置标志文件断言 `Stacks`；`git init` 临时仓库断言分支与 Dirty（无 git 时 `t.Skip`）；opener 注入 fake exec 断言命令与参数

验证：`go test ./core`

## 步骤 3：应用骨架（导航 + 侧边栏 + 占位页）

文件：`ui/shell/`（`shell.go` 状态与路由、`pages.go` 根视图与页面、`sidebar.go` 侧边栏、`overview.go` 概览、`placeholders.go` 占位页、`actions.go` 项目动作与探测、`system.go` 系统对话框、`menu.go` 菜单）、改写 `main.go`；删除 `core/` 下的占位视图与演示用的 `main_test.go`

- `shell.Store`→`shell.App`：字段持有 `*store.Store`、`*ui.Router`、`Picker/Opener/Prober`、`*mygo.Window`（窗口创建后回填）、搜索词、探测缓存 `map[string]core.Info`、加载标记
- 根视图：`ui.Row` → 侧边栏（宽 240）+ `router.View`；路由表：`/`（欢迎页）、`/p/{id}/{tab}`（tab ∈ overview/tasks/git/servers，未知 tab 回落 overview）
- 侧边栏：顶部搜索 `ui.TextInput`（名称/路径过滤，大小写不敏感）；按标签分组的 `SidebarSection`（无标签归"未分组"）；底部「添加项目」按钮（本步先接 Picker）；选中 ID 为 `/p/{id}/overview`
- 内容区页签：`ui.Tabs` 的 index 由路由推导，`Changed()` 时 `Push("/p/{id}/{tab}")`
- 占位页：标题 + 「即将实现（Phase N）」
- `main.go`：`mygo.App.WhenReady` 内加载 store、建窗口（Title "Portal"、1200×800、StateKey "main"）、`OnFileDrop`、菜单（文件›添加项目… ⌘O、视图›刷新项目信息 ⌘R）、`App.OnQuit` 时 `Save()`
- 测试 `ui/shell/shell_test.go`：用 `ui.NewTester` 走无窗口交互（空状态 → 注入 fake Picker 添加 → 侧边栏出现 → 页签切换 → 移除回欢迎页）

验证：`go test ./...`；`go tool mygo dev` 目视导航、空状态、页签切换

## 步骤 4：概览页（本期核心）

文件：`ui/overview/overview.go`、`ui/overview/overview_test.go`

- 自上而下：标题与路径（路径可点击复制到剪贴板，用框架能力，不可用则跳过）→ 失效警示条 → 探测卡片（含加载态与「刷新」）→ 快捷打开三按钮 → 描述 → 标签编辑（`TextInput` 回车添加、chip 点 × 移除）→ 备注 `TextArea`
- 探测：选中项目且缓存缺失时起 goroutine（`Prober.Probe`），结果经 `win.Update` 写回缓存并重绘；「刷新」清缓存重跑；同一项目的并发探测只保留最新一次
- 保存：字段 `Changed()` 即写 store；备注 `Changed()` 后 500ms 防抖 + `Focused()` 由真变假（失焦）时保存 + 切换项目/`App.OnQuit` 时 flush
- 保存失败：`c.Toast` 报错，内存状态保留
- 测试（注入 fake Prober/Opener/Picker）：选中项目后展示探测结果；点「刷新」重新探测；编辑名称后 store 值变化；备注失焦后 store 值变化；快捷打开调用 fake Opener 且参数正确

验证：`go test ./ui/...`；`go tool mygo dev` 手工核对真实项目探测结果

## 步骤 5：添加与移除流程

- 添加（选择器）：Picker 返回路径 → 校验为存在的目录 → `ByPath` 去重（命中则选中已有项目 + toast）→ 新建 Project（Name 默认目录名）→ 保存 → 选中并进入概览
- 拖入：`OnFileDrop` 对每个路径走同一条添加逻辑（多选时逐个添加，非目录跳过并提示）
- 移除：概览页按钮 + 二次确认（`mygo.Dialog.Message`）；移除后回欢迎页
- 测试：fake Picker 走添加 → 侧边栏出现 → 重复添加不新增；移除后列表消失、store 落盘

验证：`go test ./...`；手工：Finder 拖入文件夹、重复拖入、移除

## 步骤 6：收尾

- 对照设计 §6 逐条核对错误处理（写盘失败、损坏恢复 toast、打开失败、探测失败）
- 补测试死角，`go vet ./...`、`go test ./...` 全绿
- 手工验收：逐条走查设计 §8 的 7 条验收标准
- 提交：`feat: 完成 Portal Phase 1（应用骨架 + 项目注册/维护 + 备注）`

## 风险与回退

- 框架 API 细节（Tabs 与路由同步、TextArea 焦点事件、Tester 模拟焦点变化）在实现时对照 mygo v0.2.15 `docs/ui/` 核对；若 `TextArea` 焦点行为不可靠，备注改为「防抖保存为主、失焦保存尽力而为」
- 拖拽在 `go test` 中不可模拟：以直接调用添加逻辑的测试覆盖，拖拽留在手工验收