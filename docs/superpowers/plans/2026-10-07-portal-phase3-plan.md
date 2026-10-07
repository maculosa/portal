# Portal Phase 3 实现计划

依据：[2026-10-07-portal-phase3-tasks-design.md](../specs/2026-10-07-portal-phase3-tasks-design.md)（已确认）

## 约定

- 每步 `go build ./... && go test ./...` 通过后小步提交；手工运行 `go tool mygo dev`
- 沿用既有注入模式：`core` 用接口 + 假实现，界面用 `ui.NewTester`
- 平台：Unix（`/bin/sh -lc`、进程组信号）；测试在非 Unix 上 `t.Skip`

## 步骤 1：store 任务模型

文件：`store/model.go`、`store/store_test.go`

- `Task{ID, Name, Command, Dir, Env}`；`Project.Tasks []Task`（`omitempty`）
- 增删改直接用现有 `Update(projectID, fn)`，不加新方法
- 测试：任务随项目往返；无任务时 JSON 不含 `tasks` 键

验证：`go test ./store`

## 步骤 2：core/run.go（进程启停）

文件：`core/run.go`、`core/run_test.go`

- `Session`（`Stop()`）、`Runner`（`Start(dir, command, env, onLine, onExit)`）、`NewRunner()`
- `/bin/sh -c`（PATH 用登录 shell 解析一次的值覆盖），`Setpgid` 独立进程组；`io.Pipe` 合并 stdout/stderr；`cmd.Wait()` 后关闭写端让读取协程收尾
- 逐行清洗：`\n` 切行、`\r` 只留最后覆盖、剥离 ANSI（正则）
- `Stop()`：SIGTERM 整组 → 2 秒 → SIGKILL；被停止时 `onExit(-1, true)`
- 测试（真实 sh）：输出行与退出码 3；stderr 合并；工作目录与任务环境变量；任务 PATH 与登录 PATH 一致；`sleep 30` 后 Stop 在 3 秒内结束；**后台子进程一并被杀**（子进程 PID 在停止后消失）；重复 Stop 幂等；`cleanLine` 单测（ANSI、`\r`）

验证：`go test ./core`

## 步骤 3：core/suggest.go（建议解析）

文件：`core/suggest.go`、`core/suggest_test.go`

- `Suggestion{Name, Command, Source}`、`Suggest(dir)`
- `package.json` scripts（按锁文件选 pnpm/yarn/npm，统一 `run` 形式）、`Makefile` targets、`justfile` recipes、惯用命令（go/cargo/flutter）
- 按 Command 去重，保留首次出现
- 测试：临时目录构造四种来源；`.PHONY` 与 `:=` 不误判；去重

验证：`go test ./core`

## 步骤 4：任务状态与运行流程

文件：`ui/shell/tasks.go`（新建）、`ui/shell/shell.go`、`ui/shell/actions.go`、`store/model.go`（`taskPaneWidth`）

- `tasksState`、`taskRun`、`runStatus`、`outputBuffer`（互斥 + 上限 5000、按 1000 行批量丢弃）
- `App`：`taskStates`、`runner core.Runner`、`taskPaneW`；`config.runner`；`postMain` 助手
- `startTask` / `stopTask` / `clearOutput` / `runTaskText`（复制用）/ `importSuggestion` / `saveTask` / `deleteTask` / `stopAllRunning`（Flush 调用）
- 读取协程写缓冲并每 100ms 触发一次重绘；退出与状态经 `postMain` 回主线程
- 并发上限 4；重复运行忽略
- 测试：假 Runner 脚本化「两行输出 + 退出码 3」→ 缓冲、状态、耗时；Stop 后状态为已停止；清空；并发超限拒绝；Flush 停掉运行中的任务；建议导入生成任务并去重

验证：`go test ./ui/...`

## 步骤 5：任务页（列表 + 工具行 + 输出）

文件：`ui/shell/taskpage.go`（新建）、`ui/shell/placeholders.go`（移除 `tasksPage`）、`ui/shell/pages.go`

- `ui.Split`（默认 280，写回 `settings.taskPaneWidth`）：左任务列表（状态标记 + 建议区 + 新建按钮）、右工具行 + 输出面板（`FollowEnd`）
- 双击列表项运行
- 任务页自己管理滚动，`pages.go` 里与其他页签一致处理

验证：`go test ./ui/...`；`go tool mygo dev` 目视

## 步骤 6：编辑表单与建议导入

- 名称 / 命令 / 工作目录 / 环境变量（每行 `KEY=VALUE`）+ 保存 / 删除 / 取消；命令为空拒绝保存
- 建议「＋」→ 生成任务并选中

验证：`go test ./ui/...`

## 步骤 7：收尾

- 错误处理逐条对照设计 §7；`go vet ./...`、`go test ./...`；`linux`/`windows` 交叉编译（run.go 需平台判断，保证非 Unix 也能编译）
- 提交并在真机上验收设计 §9 的 7 条

## 风险与回退

- `io.Pipe` 合并两路输出的顺序是「按写入到达」，极端交错下可能混行，属预期
- 输出上限按批丢弃会让列表行号整体前移，跟随末尾时不可见；向上翻阅时位置略有跳动，属预期
- 非 Unix 平台：`run.go` 用构建标签或运行时判断，保证 `GOOS=windows go build ./...` 仍通过