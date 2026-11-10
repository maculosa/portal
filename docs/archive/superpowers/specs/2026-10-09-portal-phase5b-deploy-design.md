# Portal Phase 5b 设计：一键部署发布

日期：2026-10-09
状态：已确认（待实现计划）
上游：`2026-10-09-portal-phase5a-servers-design.md`

## 1. 背景与目标

5a 解决了「能连上、能跑命令、能看实时输出」。接下来最常用的动作是**把本地构建产物发布到服务器**：本地构建 → 上传 → 远端重启服务。

5b 把这套动作做成一条**一键部署流水线**：在项目页「服务器」页签里选中一台服务器，点一次「一键部署」，按 **构建 → 准备 → 上传 → 发布** 四个阶段依次执行，任一阶段失败即停，全部输出汇到一个面板。上传用系统 `rsync`（增量、可排除、可选删除远端多余文件），走 5a 的免密 ssh 链路；部署参数挂在「项目引用」上（与 5a 约定的「`Dir` 放引用上是为 5b 的部署目标目录」一致）。

## 2. 范围

### 本期包含

- `store`：`ProjectServer` 增部署参数（构建命令、上传内容、排除规则、删除远端多余文件的开关、发布后命令）
- `core`：新增 `SyncEngine`（构造 rsync argv + 复用 5a 的执行引擎）；把平台助手 `execRemote` 收口为 `execTool`（ssh 与 rsync 共用，行为不变）
- 界面：「服务器」页签里新增部署区（参数折叠编辑、一键部署 / 停止、阶段状态），输出区用分段控件在「命令输出 / 部署输出」间切换
- 勾选「删除远端多余文件」时，部署前二次确认（复用 5a 的确认机制）
- 退出应用时终止进行中的部署

### 本期不包含

- 远端构建（构建只在本地；远端构建属于「远程开发」，另做设计）
- 部署历史、一键回滚、备份旧版本（失败/停止后重试即可，rsync 是增量的）
- 多台服务器一次批量部署（服务器分组与批量操作仍留待后续）
- 上传进度条（rsync 输出逐行进面板；`--info=progress2` 需要较新的 rsync，不用）
- 部署参数模板 / 继承（每台服务器各自一套；服务器级默认值留待需要时再加）
- 非 Unix 平台（沿用 `ErrUnsupported`）

## 3. 数据层（store）

```go
// ProjectServer 增部署参数：四个阶段的可选配置，留空即跳过该阶段。
type ProjectServer struct {
    ServerID string `json:"serverId"`
    Dir      string `json:"dir,omitempty"` // 远端目录：既是命令的工作目录，也是上传目标
    // Build 是本地构建命令（在项目根执行），空表示跳过构建。
    Build string `json:"build,omitempty"`
    // Source 是上传内容的本地相对路径（相对项目根），空表示项目根。
    Source string `json:"source,omitempty"`
    // Excludes 是 rsync 排除规则，每项一条（--exclude），空表示不排除。
    Excludes []string `json:"excludes,omitempty"`
    // DeleteExtraneous 为真时上传阶段删除远端目录里多余的文件（rsync --delete），默认关闭。
    DeleteExtraneous bool `json:"deleteExtraneous,omitempty"`
    // Post 是远端发布后命令（在远端目录内执行），空表示跳过发布。
    Post string `json:"post,omitempty"`
}
```

- 不加新的 `Store` 方法：参数随现有的 `UpdateServer`/项目 `Update` 就地修改
- 排除规则在界面上是「每行一条」的多行文本，解析复用任务页已有的 `parseEnvLines`（忽略空行）

## 4. 执行层（core）

### 4.1 平台助手收口（小重构）

5a 的 `execRemote`（平台文件里的实现）改为 `execTool`：仍是「argv → 独立进程组 → 合并输出逐行 → 整组停止」，ssh 与 rsync 共用，`Runner` / `RemoteRunner` 行为不变（5a 的测试是安全网）。

### 4.2 上传（`core/sync.go`）

```go
// SyncOptions 是一次上传的选项。
type SyncOptions struct {
    // Excludes 是 rsync 排除规则，每项一条（--exclude）。
    Excludes []string
    // DeleteExtraneous 为真时删除远端目录里多余的文件（--delete）。
    DeleteExtraneous bool
}

// SyncEngine 用系统 rsync 把本地目录的内容同步到远端目录（经系统 ssh）。
type SyncEngine interface {
    // Start 把 local 目录（绝对路径）的内容同步到 target 的远端目录：
    // 每读到一行输出调用 onLine（rsync 的 stdout 与 stderr 合并，\r 进度已清洗），
    // 进程结束时调用 onExit（退出码；被主动停止时 code 为 -1 且 stopped 为 true）。
    Start(target RemoteTarget, local string, opts SyncOptions,
        onLine func(line string), onExit func(code int, stopped bool)) (Session, error)
}

func NewSync() SyncEngine
```

argv：

```
rsync -avz --human-readable [--delete] [--exclude <规则> ...]
      -e "ssh [-p <port>] -o BatchMode=yes -o ConnectTimeout=10 -o ServerAliveInterval=30"
      <local>/ <user@host>:<远端目录>/
```

- 只用 rsync 2.6.9 时代就有的参数（`-avz`、`--human-readable`、`--delete`、`--exclude`、`-e`），本机新旧 rsync 都能跑
- ssh 选项串与 5a 共用同一段构造（`sshArgv` 与这里都从 `sshArgs(target)` 取），保证端口、BatchMode、超时一致
- 本地路径一律补尾斜杠（同步「目录的内容」），远端路径同样补尾斜杠；`~/` 交给远端 shell 展开（与在终端里敲 rsync 的行为一致）
- 停止 = 杀掉本地 rsync 进程组（`Session.Stop`），语义是「中断传输」
- 非 Unix 平台返回 `ErrUnsupported`（平台文件里实现）

## 5. 界面与状态（ui/shell）

### 5.1 部署区（「服务器」页签右侧）

```
工具行：生产 web 1   deploy@10.0.0.8:22          [测试连接] [在终端中打开] [移除引用]
状态：未运行                                        ← 5a 的命令执行状态，与部署无关
远端目录 [~/apps/portal                                 ]
部署  [一键部署]  [停止]  [参数 ▾]   未部署（或「部署中：上传…」「部署成功 · 12s」…）
  参数（折叠，展开后）：
    构建命令  [npm run build                        ]
    上传内容  [dist                                 ]  ← 项目内相对目录，空 = 项目根
    排除规则  [每行一条，如 node_modules、*.log       ]  ← 多行
    [x] 删除远端多余文件（rsync --delete，会删远端不在本地内容中的文件）
    发布后命令 [systemctl --user restart portal      ]
命令 [远端命令，回车即运行                             ] [运行] [停止] [清空] [复制]
最近 ▾ …历史下拉…
输出  [ 命令输出 | 部署输出 ]        ← 分段控件切换
$ npm run build
…（等宽、自动跟随末尾、上限 5000 行）
```

- 参数**就地编辑并落盘**（`Changed()` 即 `persist`），与远端目录同一做法，不加草稿/保存按钮
- 「一键部署」在参数折叠时也可见；「参数 ▾」只控制参数区展开（状态记在 `remoteState` 里，不落盘）
- 命令执行状态（5a 的 `statusText`）与部署状态互相独立：前者只反映手动命令，后者在部署行里
- 点「一键部署」时若勾了「删除远端多余文件」→ 先二次确认（标题「部署到 <服务器>？」，正文含远端目录与「会删除远端多余文件」）
- 部署开始时输出区自动切到「部署输出」
- 状态文案：未部署 / 部署中：构建… / 部署中：准备远端目录… / 部署中：上传… / 部署中：执行发布命令… / 部署成功 · 耗时 / 部署失败：<阶段>（退出码 N）· 耗时 / 已停止 · 耗时

### 5.2 流水线与状态

```go
// deployStep 是部署流水线的阶段。
type deployStep int

const (
    deployIdle    deployStep = iota // 未开始
    deployBuild                     // 本地构建（命令为空则跳过）
    deployPrepare                   // 远端 mkdir -p 部署目录
    deploySync                      // rsync 上传
    deployPost                      // 远端发布后命令（命令为空则跳过）
    deployDone                      // 四个阶段都完成
)

// deployRun 是一次部署的状态。
type deployRun struct {
    step    deployStep    // 当前阶段
    out     outputBuffer  // 全部阶段的输出（阶段标题分隔）
    list    ui.ListState  // 输出列表（跟随末尾）
    status  runStatus     // 复用共用的运行状态（running / exited / stopped / failed）
    code    int           // 结束阶段的退出码
    started time.Time
    ended   time.Time
    runErr  string        // 启动失败或阶段错误说明
    session core.Session  // 当前阶段的会话（用于停止）
}
```

- 状态放在 `remoteState.deploys map[string]*deployRun`（键为服务器 ID）：同一「项目 × 服务器」同时只允许一次部署；与 5a 的命令执行互不影响（各自一条连接）
- 每阶段开始时输出一行阶段标题（`== 构建 ==`、`== 准备远端目录 ==`、`== 上传 ==`、`== 发布 ==`）与命令回显（`$ …`）
- 阶段间推进用「退出回调 → 回主线程 → 启动下一阶段」，与 5a 的 `postMain` 一致；失败（退出码非 0 或启动错误）即停，状态记下失败阶段
- 启动前检查：远端目录为空（项目引用与服务器默认都为空）→ 拒绝并提示；
  上传前检查：本地内容不是存在的目录 → 失败即停并提示（构建命令常会生成它，所以不能提前检查）
- 停止：停止当前阶段（本地构建杀进程组、rsync 杀进程组、远端命令断 ssh），流水线不再推进
- 输出切换：`remoteState.outView int`（0 命令输出 / 1 部署输出），部署启动时置 1
- `Flush` 增 `stopDeploys`：退出应用时终止所有进行中的部署

## 6. 错误处理

| 场景 | 行为 |
|------|------|
| 构建命令为空 | 跳过构建阶段（输出里不出现该阶段标题） |
| 发布后命令为空 | 跳过发布阶段 |
| 远端目录未设置（引用与服务器都空） | 拒绝启动，提示「先在「远端目录」里设置部署目标目录」 |
| 上传内容不是目录（文件、写错路径） | 构建与准备照常执行（构建命令常会生成上传内容），上传前检查，失败即停并提示「本地内容必须是存在的目录：<路径>」 |
| 远端没装 rsync | rsync 报 `command not found`，原样进输出面板，状态为失败（退出码） |
| 构建失败 | 输出保留，状态「部署失败：构建（退出码 N）」，不再上传 |
| 准备失败（mkdir 权限/连不上） | 同上，阶段为「准备远端目录」 |
| 上传失败（磁盘满、权限、中断） | 同上，阶段为「上传」 |
| 发布失败 | 同上，阶段为「发布」 |
| 勾了「删除远端多余文件」 | 部署前二次确认；取消则什么都不跑 |
| 同一「项目 × 服务器」重复部署 | 忽略（按钮显示为「停止」） |
| 停止 | 停止当前阶段，状态「已停止」；已上传的文件不回滚，重试即可（增量） |
| 非 Unix 平台 | 启动失败：`ErrUnsupported`，提示原因（与 5a 的远端命令一致） |
| 退出应用 | 终止进行中的部署 |

## 7. 测试策略

| 层 | 覆盖 |
|----|------|
| `core` | 假 `rsync` 脚本：argv（`-avz --human-readable`、`-e` 串含端口/BatchMode/ConnectTimeout、`--delete`、多条 `--exclude`、本地与远端路径补尾斜杠）、输出与退出码、停止杀进程组、错误传递；`execTool` 收口后 5a 的 ssh 测试保持绿 |
| `store` | 部署参数随文档往返、空字段与空列表 `omitempty` |
| `ui/shell` | 假 `SyncEngine` / 假本地 `Runner` / 假 `RemoteRunner`：四阶段顺序与跳过（空构建、空发布）、阶段标题、构建失败不上传、上传失败不发布、退出码与状态文案、停止当前阶段、删除确认（拒绝则不跑）、远端目录为空拒绝、本地路径不存在拒绝、输出汇入同一缓冲、输出切换、参数就地落盘、退出时停止部署 |
| 手工 | 真机部署一次：观察增量（第二次只传变更文件）、`--delete` 确认、停止中断、远端重启生效 |

## 8. 验收标准

1. 「服务器」页签可编辑并落盘部署参数（构建命令 / 上传内容 / 排除规则 / 删除远端多余文件 / 发布后命令）
2. 一键部署按 构建 → 准备 → 上传 → 发布 执行，输出实时出现且带阶段标题；空步骤被跳过
3. 任一阶段失败即停，状态显示失败阶段与退出码；输出保留现场
4. 勾选「删除远端多余文件」时执行前弹确认，取消则什么都不跑
5. 上传是增量的：第二次部署 rsync 只传变更文件（真机观察输出）
6. 停止能中断当前阶段（进程被杀 / ssh 断开），状态「已停止」；再次部署可继续
7. 远端目录未设置或本地内容不存在时拒绝启动并给出可读提示
8. `go vet ./...`、`go test ./...`、`go test -race ./ui/shell`、linux/windows 交叉编译通过

## 9. 假设与风险

- **远端必须装有 rsync**：macOS / 主流 Linux 一般自带；没有时 rsync 的 `command not found` 会原样出现在输出里，用户可据此安装
- **上传不做备份与回滚**：失败或停止时远端可能处于「半新半旧」状态；rsync 增量使重试成本低，但「一键回滚」不在本期
- **`~/` 的展开**：远端路径交由 rsync 处理（默认会把路径给远端 shell 展开），与在终端里敲 rsync 一致；若远端目录含空格且以 `~/` 开头，rsync 的引号可能压住 `~` 展开，此时改用绝对路径（5a 对 `cd` 的说明同理）
- **`--delete` 的破坏性**：会删掉远端目录里不在本地内容中的文件（例如远端生成的日志、用户上传目录）；默认关闭，且勾选后每次部署都要确认。被「排除规则」排除的文件同时受保护（rsync 默认不删被排除的文件）
- **构建只在本地**：远端构建（在服务器上拉代码编译）不在本期；需要时写成 `ssh host '…'` 的发布后命令
- **构建命令的工作目录固定为项目根**：需要进子目录时自己写 `cd web && npm run build`（与任务页的 `Dir` 字段不同，避免参数膨胀）
- **`-z` 与慢网络**：压缩省流量但吃 CPU；本期固定 `-z`，将来可按服务器配置
- **部署期间的并发**：同一「项目 × 服务器」只允许一个部署；命令行区仍可独立执行（不同连接），互不干扰
- **上传内容必须是目录**：rsync 同步的是「目录的内容」；要传单个文件时放进一个目录（本期不做文件级上传）

## 10. 实现顺序（供实现计划展开）

1. `core`：`execRemote` 收口为 `execTool`（重构，测试保持绿）+ `SyncEngine`（argv、假 rsync 测试）
2. `store`：`ProjectServer` 增部署参数 + 往返与 `omitempty` 测试
3. `ui/shell`：`deployRun` 状态机与流水线（假 Sync/Runner/Remote 注入、阶段推进、失败即停、停止）+ 测试
4. `ui/shell`：服务器页签部署区 UI（参数折叠编辑、按钮、状态、输出分段切换、删除确认）+ 测试
5. 收尾：`Flush` 停止部署、错误处理逐条对照 §6、`go vet` / `go test` / `-race` / 交叉编译，然后按 §8 真机验收