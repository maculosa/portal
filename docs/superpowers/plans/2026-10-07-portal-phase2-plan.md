# Portal Phase 2 实现计划

依据：[2026-10-07-portal-phase2-git-design.md](../specs/2026-10-07-portal-phase2-git-design.md)（已确认）

## 约定

- 每步完成即 `go build ./... && go test ./...`，通过后小步提交
- 复用 Phase 1 的注入模式：`core` 的 `runner`、界面层假 `GitReader`、`ui.NewTester`
- 手工运行 `go tool mygo dev`

## 已核实的事实（实现时直接使用）

| 事实 | 说明 |
|------|------|
| `%x1f` / `%x1e` | 在 `git log --pretty=format:` 中有效（分字段 / 分记录）；`%1f` 只在 `for-each-ref` 中有效 |
| 字面量格式串 | 必须写 `--pretty=format:META…`；`--format=META` 会报 `invalid --pretty format` |
| numstat 与 name-status | 同时给出时只有**后者**生效，详情必须分两条命令再按路径合并 |
| `--first-parent` | `git show --first-parent --numstat <合并提交>` 给出与第一父的对比（已实测） |
| 虚拟化组件 | `ui.Table` / `ui.List` 只构建可见行；`ListState` 提供 `Key/Label/Selected/Header/Visible/AtEnd/ScrollToEnd` |

## 步骤 1：core/git.go（只读 Git 服务）

文件：`core/git.go`、`core/git_test.go`

- 类型与接口按设计 §3；`ErrNotRepository` 哨兵错误
- `NewGit() GitReader` 复用 `core.runner`；每条命令单独超时（Log 15s，其余 10s）
- 内部小函数：`parseLog`、`parseBranches`、`parseNumstat`、`parseNameStatus`、`mergeChanges`
- 测试（假 runner）：断言 argv（含 `--max-count/--skip/--first-parent/--no-renames`、分支参数）；解析用例：普通提交、多行正文、装饰 `HEAD -> main`、空输出、二进制文件、upstream 三态、远程 `HEAD` 过滤、非仓库 → `ErrNotRepository`

验证：`go test ./core`

## 步骤 2：状态与加载流程

文件：`ui/shell/git.go`（新建）、`ui/shell/shell.go`、`ui/shell/actions.go`（如需要）

- `App` 增加：`git map[string]*gitState`、`gitSeq map[string]int`、`git core.GitReader`（`config` 注入，默认 `core.NewGit()`）
- `loadGit(id)`（并发拉取 Log 200 条 + Branches）、`loadMore(id)`、`loadDetail(id, hash)`、`refreshGit(id)`、`showBranch(id, branch)`
- seq 序号丢弃过期结果；`loading` 期间不重复触发；结果经 `win.Update` 回写
- 测试：假 `GitReader` 记录调用；断言首次加载进入状态、增量追加到 5000 上限后停止、详情缓存命中不重复调用、非仓库错误落到 `err`

验证：`go test ./ui/...`

## 步骤 3：Git 页面（分支面板 + 工具行 + 日志表）

文件：`ui/shell/git.go`、`ui/shell/placeholders.go`（移除 `gitPage`）

- 进入 `/p/{id}/git` 且无数据 → 自动加载
- 分支面板：`ui.List` + `Header` 分「本地 / 远程」，显示相对时间、`●` 当前分支、`↑n ↓n`、上游失效
- 工具行：搜索框（占位注明只过滤已加载提交）、当前分支名、刷新按钮、加载中指示
- 日志表：`ui.Table` 四列；`Selected` 驱动详情；`AtEnd` 触发增量加载

验证：`go test ./ui/...`；`go tool mygo dev` 目视

## 步骤 4：提交详情面板

文件：`ui/shell/git.go`

- 元信息（短哈希 + 复制完整哈希、作者、绝对时间、refs）、正文等宽、变更文件表与汇总
- 合并提交注明「按第一父提交展示」；详情加载失败在面板内显示错误行

验证：`go test ./ui/...`

## 步骤 5：空态、错误处理与上限

- 非仓库 / 空仓库 / 加载中 / 搜索无命中 / 达到上限 的文案
- 命令失败：页面错误行 + toast，保留已加载数据，刷新可重试

验证：`go test ./ui/...`

## 步骤 6：收尾

- `go vet ./...`、`go test ./...` 全绿；对照设计 §8 的 7 条验收标准逐条核对
- 提交并在真机上用 `go tool mygo dev` 目视验收（分支面板宽度、表格列宽、详情高度）

## 风险与回退

- 表格列宽/详情高度是视觉取舍，测试覆盖不到，留给目视验收后微调
- 若 `ui.Table` 的 `Header`/列宽行为与预期不符，退回 `ui.List` + 自绘行（数据层不受影响）
- 复制哈希在无窗口测试中断言到「点击不报错」为止