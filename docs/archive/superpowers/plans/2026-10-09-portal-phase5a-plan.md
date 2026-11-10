# Portal Phase 5a 实现计划

依据：[2026-10-09-portal-phase5a-servers-design.md](../specs/2026-10-09-portal-phase5a-servers-design.md)（已确认）

## 约定

- 每步 `go build ./... && go test ./...` 通过后小步提交；手工运行 `go tool mygo dev`
- 沿用既有注入模式：`core` 用接口 + 假实现（测试注入），界面用 `ui.NewTester`、`config` 注入假依赖
- 界面文案、代码注释用中文；`core` 不依赖 `ui`、不依赖 `store`
- 每步完成后 `gofmt -w` 涉及文件；重构步骤以既有测试为安全网，行为必须不变

## 步骤 1：store 服务器模型与全局清单

文件：`store/model.go`、`store/store.go`、`store/store_test.go`

- `Server{ID, Name, Host, Port, User, Dir}`、`ProjectServer{ServerID, Dir}`
- `Document.Servers []Server`（omitempty）、`Project.Servers []ProjectServer`（omitempty）、`Settings.RemotePaneWidth`（omitzero）+ `SetRemotePaneWidth`
- `Servers()`、`ServerByID(id)`、`AddServer(s)`、`UpdateServer(id, fn)`、`RemoveServer(id)`（同时清理所有项目里的引用）
- 测试：服务器与引用随文档往返、空字段 omitempty、删除服务器清理引用、宽度设置写回
- 验证：`go test ./store`

## 步骤 2：core 抽出 argv 执行引擎

文件：`core/run.go`、`core/run_unix.go`、`core/run_other.go`、`core/run_test.go`

- 把「argv 启动 → 合并输出逐行 → 进程组停止 → 退出回调」抽成内部引擎（argv 形式，带 dir/env）
- `shellRunner`（`/bin/sh -lc <command>`）改为薄壳调用引擎；`Runner` 接口与行为完全不变
- 非 Unix 仍返回 `ErrUnsupported`
- 验证：`go test ./core`（Phase 3 的既有测试必须全绿，且不改断言）

## 步骤 3：core 远端执行

文件：`core/remote.go`、`core/remote_test.go`

- `RemoteTarget{Host, Port, User, Dir}`、`RemoteRunner` 接口、`NewRemote()`
- argv：`ssh [-p port] [-o BatchMode=yes] [-o ConnectTimeout=10] [-o ServerAliveInterval=30] [user@]host -- <命令>`；`Dir` 非空前置 `cd <转义目录> && `（单引号转义 `'`，开头的 `~/` 保留在引号外）
- 输出清洗与停止复用引擎；非 Unix 返回 `ErrUnsupported`
- 测试：argv 构造（别名 / user@host / port / dir 各组合、目录含空格与单引号、`~/`）、参数含 BatchMode 与 ConnectTimeout、用假 ssh 脚本跑通输出/退出码/停止（进程组）、错误向上传递
- 验证：`go test ./core`

## 步骤 4：抽出共用运行/输出组件

文件：`ui/shell/exec.go`（新建）、`ui/shell/tasks.go`、`ui/shell/taskpage.go`

- `outputBuffer`、`runStatus`、`taskRun`（改名 `execRun`）、状态标记与文案、输出面板渲染抽到 `exec.go`
- 任务页改用共用件，界面行为不变（Phase 3 的界面测试保持绿）
- 验证：`go test ./ui/...`

## 步骤 5：服务器页签状态与执行流程

文件：`ui/shell/servers.go`（新建）、`ui/shell/shell.go`、`ui/shell/actions.go`

- `remoteState`（见设计 §5.5）、`App.remote`（`core.RemoteRunner`）、`remoteStates map[string]*remoteState`、`remotePaneW`
- `runRemote`（危险确认 → 启动）、`stopRemote`、`clearRemoteOutput`、`copyRemoteOutput`、`testConnection`、`openServerTerminal`、历史记录（每服务器 10 条）、并发上限 4、`stopRemotes`（Flush 断开）
- `config.remote` 注入；`testApp` 默认注入 `fakeRemote`
- 测试：执行 → 输出 → 状态、停止、重复运行忽略、并发超限、历史与重跑、危险确认（拒绝则不执行）、退出断开
- 验证：`go test ./ui/...`

## 步骤 6：侧边栏分区与全局服务器页

文件：`ui/shell/sidebar.go`、`ui/shell/serverpage.go`（新建）、`ui/shell/pages.go`、`ui/shell/shell.go`

- 侧边栏新增「服务器」分区（列出全局库 + 「＋ 新建服务器」）；路由 `/s/{id}` 与 `/s/new`
- 全局页：名称 / 目标 / 端口 / 用户 / 远端目录编辑，测试连接（显示耗时）、在终端中打开、被引用项目列表（可点过去）、删除（确认框提示引用数）
- 测试：分区渲染、新建/编辑/删除、引用提示、测试连接耗时、删除后项目引用被清理
- 验证：`go test ./ui/...`

## 步骤 7：项目页「服务器」页签

文件：`ui/shell/serverpage.go`、`ui/shell/pages.go`、`ui/shell/placeholders.go`

- 左列引用列表（状态标记、「＋ 引用服务器」、「清理已移除的引用」）
- 右侧工具行（服务器名与目标、测试连接、在终端中打开、移除引用）+ 命令输入（回车即运行）+ 运行/停止/清空/复制 + 历史下拉 + 输出面板
- 移除占位页 `serversPage`；`pages.go` 接线
- 测试：引用增删、执行与输出、历史、状态标记、已删除服务器的占位行
- 验证：`go test ./ui/...`；`go tool mygo dev` 目视

## 步骤 8：收尾

- 错误处理逐条对照设计 §6；`Flush` 断开远端连接
- `go vet ./...`、`go test ./...`、`go test -race ./ui/shell`、`CGO_ENABLED=0 GOOS=linux/windows go build ./...`
- 提交并请用户按设计 §8 验收（3、4、7 需真机 ssh）

## 风险与回退

- 步骤 2 是重构：只动内部结构，`Runner` 接口与行为不变；若测试出现非预期差异，先回退该步再查
- ssh 的停止是「断开连接」：测试用假 ssh 脚本验证进程组被杀，真实远端进程的去留属已知局限（设计 §9）
- `-tt` 未启用：交互式程序（top 等）不在本期范围，需交互时走「在终端中打开」
- 本机没有可用的 ssh 服务器时，步骤 3 的测试用假 ssh 脚本，真机验收留给用户