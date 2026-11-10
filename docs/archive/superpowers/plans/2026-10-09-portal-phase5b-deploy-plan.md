# Portal Phase 5b 实现计划

依据：[2026-10-09-portal-phase5b-deploy-design.md](../specs/2026-10-09-portal-phase5b-deploy-design.md)（已确认）

## 约定

- 每步 `go build ./... && go test ./...` 通过后小步提交；手工运行 `go tool mygo dev`
- 沿用既有注入模式：`core` 用接口 + 假实现（测试注入），界面用 `ui.NewTester`、`config` 注入假依赖
- 界面文案、代码注释用中文；`core` 不依赖 `ui`、不依赖 `store`
- 每步完成后 `gofmt -w` 涉及文件；既有测试是安全网，行为不许变
- 测试不碰真实 rsync / ssh：`core` 用假脚本（注入可执行文件路径），界面用假 `SyncEngine` / `Runner` / `RemoteRunner`

## 步骤 1：core 收口 execTool 并新增 SyncEngine

文件：`core/run_unix.go`、`core/run_other.go`、`core/remote.go`、`core/sync.go`（新建）、`core/sync_test.go`（新建）

- 平台助手 `execRemote` 更名 `execTool`（「以本地进程组运行外部工具」，ssh 与 rsync 共用；实现不变），`remote.go` 改调它
- `core/sync.go`：`SyncOptions{Excludes, DeleteExtraneous}`、`SyncEngine{Start(target RemoteTarget, local string, opts SyncOptions, onLine, onExit) (Session, error)}`、`NewSync()`
- argv（`syncArgv`，可执行文件路径可注入以便测试）：
  ```
  rsync -avz --human-readable [--delete] [--exclude <规则> ...]
        -e "ssh [-p <port>] -o BatchMode=yes -o ConnectTimeout=10 -o ServerAliveInterval=30"
        <local>/ <user@host>:<远端目录>/
  ```
  - ssh 选项从 `sshArgv` 抽出的 `sshArgs(target)` 共用（端口、BatchMode、超时保持一致）
  - 本地与远端路径都补尾斜杠（同步「目录的内容」）
  - 只用 rsync 2.6.9 就有的参数（`-avz`、`--human-readable`、`--delete`、`--exclude`、`-e`）
- 非 Unix：`execTool` 返回 `ErrUnsupported`（`remote_test.go` 的既有断言不变）
- 测试（假 rsync 脚本）：argv 各组合（无端口/有端口、`--delete`、多条 `--exclude`、尾斜杠）、输出与退出码、停止杀进程组、可执行文件不存在时错误传递
- 验证：`go test ./core`；`CGO_ENABLED=0 GOOS=linux/windows go build ./...`

## 步骤 2：store 部署参数

文件：`store/model.go`、`store/store_test.go`

- `ProjectServer` 增 `Build`、`Source`、`Excludes []string`、`DeleteExtraneous bool`、`Post`（全部 omitempty）
- 测试：全部字段随文档往返；空参数不写出对应键
- 验证：`go test ./store`

## 步骤 3：流水线与状态（界面层）

文件：`ui/shell/deploy.go`（新建）、`ui/shell/servers.go`、`ui/shell/shell.go`、`ui/shell/actions.go`、`ui/shell/shell_test.go`、`ui/shell/deploy_test.go`（新建）

- `config.sync` 注入；`newApp` 默认 `core.NewSync()`；`testApp` 默认 `fakeSync`（记录调用、可注入输出/退出码/启动错误/挂起）
- `remoteState` 增：`deploys map[string]*deployRun`（`remoteStateOf` 里初始化）、`outView int`、`showDeploy bool`
- `deploy.go`：
  - `deployStep`（idle/build/prepare/sync/post/done）与阶段名（构建 / 准备远端目录 / 上传 / 发布）
  - `deployRun{step, out, list, status, code, started, ended, runErr, session}`；耗时逻辑与 `execRun` 共用（把 `elapsed` 抽成小助手）
  - `deployStatusText`：未部署 / 部署中：<阶段>… / 部署成功 · 耗时 / 部署失败：<阶段>（退出码 N）· 耗时 / 已停止 · 耗时
  - `startDeploy`：检查（远端目录非空、本地内容存在且是目录）→ 勾了删除则二次确认 → 启动第一阶段；每阶段开始时写阶段标题与 `$ 命令` 回显
  - 阶段推进：退出回调 → `postMain` → 下一步；退出码非 0 或启动错误即停并记下失败阶段
  - `stopDeploy` / `stopDeploys(projectID)` / `stopAllDeploys()`；`startDeploy` 时 `outView = 1`
  - 同一「项目 × 服务器」重复部署忽略
- `shell.go`：`Flush` 增 `stopAllDeploys()`；`actions.go`：`RemoveProject` 增 `stopDeploys(id)`
- 测试（状态层）：四阶段顺序与阶段标题（记录三个假件的调用次序与输出内容）、空构建/空发布跳过、构建失败不上传、上传失败不发布、停止当前阶段并标记已停止、远端目录为空拒绝、本地内容不存在 / 不是目录拒绝、删除确认（拒绝则不跑、确认则跑并带 `--delete`）、重复部署忽略、`Flush` 停止部署
- 验证：`go test ./ui/...`

## 步骤 4：服务器页签部署区 UI

文件：`ui/shell/servertab.go`、`ui/shell/servertab_test.go`

- 部署行：服务器名之后加「部署」块：`[一键部署] [停止] [参数 ▾]` 与部署状态；进行中时按钮显示为「停止」
- 参数区（`showDeploy` 控制折叠）：构建命令、上传内容、排除规则（多行，`parseEnvLines` 解析）、`ui.Checkbox` 删除远端多余文件、发布后命令；就地写入引用并 `persist`
- 输出区分段切换：`ui.Segmented(&s.outView, "命令输出", "部署输出")`，两部分各自复用 `outputPanel`
- 测试（`ui.NewTester`）：一键部署从界面触发（假件被调用、输出出现阶段标题）、进行中显示停止、参数编辑落盘、排除规则按行解析、删除确认从界面触发、分段切换与自动切到部署输出
- 验证：`go test ./ui/...`；`go tool mygo dev` 目视

## 步骤 5：收尾

- 错误处理逐条对照设计 §6（阶段失败即停、目录未设、内容非法、确认取消、重复部署、停止、非 Unix、退出）
- `go vet ./...`、`go test ./...`、`go test -race ./ui/shell`、`CGO_ENABLED=0 GOOS=linux/windows go build ./...`
- 提交并请用户按设计 §8 真机验收（需要一台已配免密且装了 rsync 的服务器）

## 风险与回退

- 步骤 1 是重构（`execRemote` → `execTool`）：只改名字与调用点，5a 的 ssh 测试是安全网；出现非预期差异先回退该步
- rsync 远端路径的 `~/` 由远端 shell 展开（设计 §9 已说明）；真机验收若遇到路径问题，改动只在 `core/sync.go`
- 流水线的阶段推进依赖 `postMain`：测试路径（`win == nil`）同步执行，生产是回主线程；若出现「阶段不推进」，先查退出回调是否被假件调用
- 本机没有可用的远端机器时，步骤 1 的测试用假脚本，真机验收留给用户