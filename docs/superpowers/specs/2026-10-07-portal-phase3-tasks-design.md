# Portal Phase 3 设计：命令执行（任务）

日期：2026-10-07
状态：已确认（待实现计划）
上游：`2026-10-07-portal-phase1-design.md`

## 1. 背景与目标

Phase 1 交付骨架与项目维护，Phase 2 交付只读 Git 视图；「任务」页目前是占位页（`ui/shell/placeholders.go` 的 `tasksPage`）。

本期目标：把「执行开发、构建」落到任务页——每个项目维护一组命令任务，一键运行，实时看到输出，可停止；任务定义可手动维护，也能从项目里的任务文件导入建议。

## 2. 范围

### 本期包含

- `store`：项目下新增任务定义（名称、命令、工作目录、环境变量）
- `core/run.go`：进程启动与终止（进程组、SIGTERM→SIGKILL）、逐行输出回调
- `core/suggest.go`：从 `package.json` scripts、`Makefile` targets、`justfile` recipes 解析建议，外加常见技术栈的惯用命令
- 任务页：任务列表（可拖拽宽度）+ 工具行 + 实时输出面板 + 编辑表单 + 建议导入
- 多任务并行；应用退出时终止所有运行中的任务

### 本期不包含

- 内嵌真终端（`terminal` 插件 / libghostty-vt）：需要原生库依赖，本期用不到交互式命令
- `Taskfile.yml` 解析：YAML 解析要引入第三方依赖（现只有 mygo 一个依赖），暂不做；将来可用轻量行扫描或按需加依赖
- 每行输出加时间戳：dev server 输出量大，时间戳噪声大于价值（任务级起止时间照常显示）
- Windows 支持：`sh -lc`、进程组语义均为 Unix，Windows 留后续
- 任务分组、定时/触发式运行、运行历史留档

## 3. 数据层（store）

```go
// Task 是一个可执行的任务定义，挂在项目下。
type Task struct {
    ID      string   `json:"id"`      // 稳定标识（NewID 生成）
    Name    string   `json:"name"`    // 显示名，如「启动开发服务」
    Command string   `json:"command"` // 命令行，经 shell 执行
    Dir     string   `json:"dir"`     // 相对项目根的工作目录，空表示项目根
    Env     []string `json:"env,omitempty"` // KEY=VALUE 形式的环境变量，追加在系统环境之后
}
// Project 增加 Tasks []Task（json: "tasks",omitempty）
```

命令经 shell 执行（`/bin/sh -c "<command>"`）：才能用 PATH 加载、管道、`&&`、内联变量（`PORT=3000 npm run dev`）。任务的 PATH 用启动时从登录 shell 解析一次的值覆盖（见 §4）——从 Finder 启动的应用 PATH 常常缺 Homebrew、版本管理等目录，而每次任务都跑登录 shell 既慢又会把 profile 的输出混进任务输出。

## 4. 运行层（core/run.go）

```go
// Session 是一次运行中的任务，用于请求终止。
type Session interface {
    // Stop 请求终止：先 SIGTERM 整个进程组，2 秒未退再 SIGKILL。
    Stop()
}

// Runner 启动与终止任务进程。
type Runner interface {
    // Start 在 dir 下用 shell 启动 command：
    // 每读到一行输出调用 onLine（stdout 与 stderr 合并），
    // 进程结束时调用 onExit（退出码；被主动停止时 code 为 -1 且 stopped 为 true）。
    Start(dir, command string, env []string,
        onLine func(string), onExit func(code int, stopped bool)) (Session, error)
}

func NewRunner() Runner
```

要点：

- `exec.Command("/bin/sh", "-c", command)`，`cmd.Dir` 为项目根拼接任务的工作目录
- 环境：`os.Environ()` 的 PATH 先被登录 shell 的 PATH 替换（`/bin/sh -lc 'printf %s "$PATH"'`，用 `sync.Once` 只解析一次），再追加任务自己的 `Env`
- `SysProcAttr{Setpgid: true}` 起独立进程组；终止时 `syscall.Kill(-pgid, SIGTERM)`，2 秒后 `SIGKILL` 整组——只杀 shell 会留下 npm→node 这类子进程
- stdout、stderr 合并读取；按 `\n` 切行，剥离 ANSI 转义序列，`\r` 只保留最后一次覆盖（进度条不刷屏）

### 建议解析（core/suggest.go）

```go
// Suggestion 是一条可导入的任务建议。
type Suggestion struct {
    Name    string // 建议的任务名
    Command string // 建议的命令
    Source  string // 来源说明：package.json / Makefile / justfile / 惯用命令
}
func Suggest(dir string) []Suggestion
```

| 来源 | 解析方式 | 生成的命令 |
|------|----------|-----------|
| `package.json` | `encoding/json` 读 `scripts` | 按锁文件选包管理器：`pnpm-lock.yaml`→pnpm、`yarn.lock`→yarn、否则 npm，形如 `npm run <script>` |
| `Makefile` | 行扫描 `^[A-Za-z0-9][A-Za-z0-9._/-]*:`，跳过 `:=` 赋值、`.` 开头的伪目标与 `%` 模式规则 | `make <target>` |
| `justfile` | 行扫描同上，只取**无参**配方（带参配方直接运行会缺参数，因此不建议）| `just <recipe>` |
| 惯用命令 | 按标志文件存在与否 | `go.mod`→`go build ./...`、`go test ./...`、`go run .`；`Cargo.toml`→`cargo build`、`cargo test`、`cargo run`；`pubspec.yaml`→`flutter run`、`flutter test`、`flutter build macos`；`package.json`→`npm run dev`（有 dev script 时已由 scripts 覆盖） |

建议是只读的即时结果，不落盘；用户点「＋」把它复制成一条任务后再自由编辑。

## 5. 状态与并发（ui/shell）

```go
// tasksState 是一个项目在任务页的状态。
type tasksState struct {
    runs     map[string]*taskRun // 任务 ID → 运行状态
    selected string              // 当前查看的任务
    edit     *store.Task         // 编辑草稿（nil 表示不在编辑）
    sugg     []core.Suggestion   // 探测到的建议
    suggErr  string
    out      ui.ListState        // 输出列表（FollowEnd）
    list     ui.ListState        // 任务列表
}

// taskRun 是一个任务当前的运行状态。
type taskRun struct {
    session core.Session
    out     *outputBuffer // 环形输出缓冲（互斥保护）
    status  runStatus     // 未运行 / 运行中 / 已退出 / 已停止 / 启动失败
    code    int
    started time.Time
    ended   time.Time
    runErr  string
}
```

`App` 另增：`runner core.Runner`、`taskPaneW float32`（任务页列表宽度，默认 280，退出时写回 `settings.taskPaneWidth`，与 Git 页的分支面板各记一份）。

- **输出缓冲**：`outputBuffer` 持有 `[]string` 与上限 5000 行，`append` 由读取协程调用、视图在主线程读取，均经 `sync.Mutex`；超出上限丢弃最早的行
- **重绘节流**：读取协程每行都写缓冲，但最多每 100ms 调一次 `Window.Invalidate()`；退出码与状态这些主线程状态经 `Window.Update` 写回
- **并发上限**：同一项目最多 4 个任务同时运行，超出时提示并拒绝启动
- **生命周期**：`Flush()`（退出前）终止所有运行中的任务，避免留下 dev server

## 6. 界面

```
任务(280，可拖拽)             │ 工具行：启动开发服务  ● 运行中 12s  [运行][停止][清空][复制]
  ▶ 启动开发服务   ● 运行中   │ $ npm run dev
  ▶ 构建          ✓ 退出 0    │ VITE ready in 320 ms
  ▶ 测试          ✗ 退出 1    │ …（等宽、自动跟随末尾、上限 5000 行）
  ＋ 新建任务                 │
建议（探测到）                │ （编辑态：名称 / 命令 / 工作目录 / 环境变量 + 保存 / 删除 / 取消）
  ＋ npm run test            │
```

- 任务列表：名称 + 状态标记 ○ 未运行 / ● 运行中（accent）/ ✓ 退出 0（Success）/ ✗ 非 0（Danger）/ 已停止（Warning）；`Selected` 单选，双击（`Submitted`）即运行
- 工具行：任务名、状态与耗时、运行 / 停止 / 清空 / 复制（整段输出到剪贴板）
- 输出面板：等宽字体，`ListState.FollowEnd = true` 自动跟尾，向上滚动即脱离跟随
- 建议区：列表下方，标题「建议（探测到）」，每条一个「＋」导入为新任务；无建议时不显示
- 编辑态：名称、命令（等宽）、工作目录、环境变量（每行一条 `KEY=VALUE`）四个输入 + 保存 / 删除 / 取消；命令为空时不让保存

## 7. 错误处理

| 场景 | 行为 |
|------|------|
| 同一任务重复运行 | 运行中忽略（按钮显示为「停止」） |
| 命令为空 | 运行按钮禁用；保存时拒绝 |
| 启动失败（shell 或命令不可用） | toast + 状态「启动失败」并显示原因 |
| 退出码非 0 | 状态 ✗ 与退出码，输出保留供查看 |
| 停止 | SIGTERM 整组 → 2 秒 → SIGKILL；状态「已停止」 |
| 并发超限 | 提示「同时运行的任务已达上限 4」，不启动 |
| 退出应用 | 终止所有运行中的任务 |
| 建议探测失败（文件损坏等） | 建议区显示一行错误，不影响任务列表 |

## 8. 测试策略

| 层 | 覆盖 |
|----|------|
| `core` | 真实 `/bin/sh`：输出行回调、退出码（`exit 3`）、stderr 合并、`\r` 覆盖与 ANSI 剥离；`sleep 30` 后 `Stop()` 应在 3 秒内结束且 `stopped` 为 true；进程组终止（脚本起子进程后停止，子进程一并结束）；`Suggest` 解析 package.json / Makefile / justfile 与惯用命令（临时目录构造），锁文件选择包管理器 |
| `store` | Tasks 随项目往返、`omitempty` 不写空字段 |
| `ui` | 假 Runner 脚本化输出与退出：运行→输出逐行出现→状态与退出码→停止→清空→复制；编辑表单保存/删除/空命令拦截；建议导入生成任务；并发上限拒绝 |

## 9. 验收标准

1. 每个项目可维护任务（新建、编辑、删除），重启后任务定义完整还原
2. 一键运行，输出实时逐行出现并自动跟随末尾，滚动向上可脱离跟随
3. 并行运行两个任务互不干扰，各自输出独立保留
4. 停止可靠：SIGTERM 后进程组整体退出，按钮与状态同步
5. 退出应用后没有遗留的子进程
6. 探测建议正确列出项目里的 scripts / targets / recipes 与惯用命令，可一键导入
7. `go test ./...` 通过

## 10. 假设与风险

- 平台：`/bin/sh -lc`、进程组信号均为 Unix 语义；macOS 第一目标，Windows 留后续
- 输出上限 5000 行/任务、并发上限 4：防内存与资源失控；可在设置里放开（本期不做设置 UI）
- 剥离 ANSI 与 `\r` 覆盖是简化处理：交互式进度（如 TUI）无法正确呈现，属预期
- 建议解析基于行扫描，Makefile/justfile 的复杂语法（条件、包含）不解析，属预期
- 任务定义随项目保存在 `portal.json`，不写入被管理的仓库

## 11. 实现顺序（供实现计划展开）

1. `store`：Task 模型与项目字段 + 测试
2. `core/run.go`：Runner 与 Session（进程组、逐行输出）+ 测试
3. `core/suggest.go`：建议解析 + 测试
4. `ui/shell`：tasksState、运行/停止/清理与重绘节流 + 测试
5. 任务页：列表 + 工具行 + 输出面板
6. 编辑表单与建议导入
7. 收尾：错误处理、并发上限、退出清理、验收