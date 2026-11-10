# Portal Phase 5a 设计：服务器库与远端执行

日期：2026-10-09
状态：已确认（待实现计划）
上游：`2026-10-07-portal-phase1-design.md`（Phase 5 拆分为 5a/5b/5c）

## 1. 背景与目标

Phase 1 的路线图把「服务器管理」列为第 5 个子项目，范围待定。经确认，Phase 5 分三步走：

| 子阶段 | 内容 | 状态 |
|--------|------|------|
| **5a** | 全局服务器库 + 项目引用 + SSH 执行与实时输出 | **本文档** |
| 5b | 一键部署发布（rsync/scp + 构建与远端重启命令） | 后续 |
| 5c | 远端状态看板（uptime / 磁盘 / 服务状态等只读信息） | 后续 |

选这个顺序是因为 5b、5c 都建立在「能连上、能跑命令、能看输出」之上：部署是「命令管线 + 上传」，看板是「只读命令 + 卡片渲染」，两者都复用 5a 的执行层。

5a 的目标：登记服务器（全局库）→ 在项目里引用 → 一键连、跑命令、看实时输出。凭据一律交给系统 `ssh`，Portal 不存任何密码或密钥。

## 2. 范围

### 本期包含

- `store`：全局 `Server` 清单挂在 `Document.Servers`；项目引用 `Project.Servers`（含该项目在这台服务器上的远端目录）
- `core/run.go` 小重构：抽出「启动 argv → 合并输出逐行流 → 进程组停止」的执行引擎，本地 shell 与远端 ssh 共用
- `core/remote.go`：构造 `ssh` 调用并在远端执行命令，非交互（`BatchMode=yes`）、带连接超时
- 侧边栏新增「服务器」分区 + 全局服务器页（新建 / 编辑 / 删除 / 测试连接 / 在终端中打开 / 查看引用关系）
- 项目页「服务器」页签：本项目引用的服务器列表 + 命令输入（带最近 10 条历史）+ 运行 / 停止 / 清空 / 复制 + 实时输出
- 危险命令执行前二次确认
- 共用组件抽出：输出缓冲、运行状态、输出面板由任务页与服务器页共用

### 本期不包含

- 部署发布（5b）、远端状态看板（5c）
- 凭据存储（框架没有钥匙串 API；见 §9）
- 跳板机 / 代理 / 多跳、SFTP 文件浏览、远端文件编辑
- 服务器分组标签、批量操作（一次在多台上执行）
- 远端命令的持久化清单（本期是「手输 + 历史」，不是像本地任务那样的可维护清单）
- Windows / Linux 特化（沿用现有 Unix 语义）

## 3. 数据层（store）

```go
// Server 是一台可执行远端命令的服务器；凭据不在这里，全部交给系统 ssh。
type Server struct {
    ID   string `json:"id"`              // 稳定标识（NewID 生成）
    Name string `json:"name"`            // 显示名，如「生产 web 1」
    Host string `json:"host"`            // ssh 目标：~/.ssh/config 别名，或 user@host
    Port int    `json:"port,omitempty"`  // 0 表示由 ssh 决定（含配置里的 Port）
    User string `json:"user,omitempty"`  // 空表示由 Host 或 ssh 配置决定
    Dir  string `json:"dir,omitempty"`   // 默认远端工作目录，可空
}

// ProjectServer 是项目对某台服务器的引用。
type ProjectServer struct {
    ServerID string `json:"serverId"`        // 指向全局库里的服务器
    Dir      string `json:"dir,omitempty"`   // 本项目在这台服务器上的远端目录，覆盖 Server.Dir
}

// Document 增：Servers []Server `json:"servers,omitempty"`
// Project  增：Servers []ProjectServer `json:"servers,omitempty"`
// Settings 增：RemotePaneWidth float32 `json:"remotePaneWidth,omitzero"`（服务器页列表宽度）
```

`Store` 新增方法（与项目的方法风格一致）：

| 方法 | 说明 |
|------|------|
| `Servers() []Server` | 全局清单（只读切片） |
| `ServerByID(id string) (*Server, bool)` | 取一台服务器 |
| `AddServer(s Server)` | 追加到全局清单（校验留给界面：Host 为空时不允许保存） |
| `UpdateServer(id string, fn func(*Server)) bool` | 就地改字段 |
| `RemoveServer(id string) bool` | 删除，并同步清理所有项目里对它的引用 |

删除服务器时同步清理引用，避免留下悬空引用；界面在删除前会提示「有 N 个项目正在引用」。

## 4. 执行层（core）

### 4.1 抽出共用执行引擎（`core/run.go` 重构）

Phase 3 的 `shellRunner` 已经包含全部需要的机制：`Setpgid` 独立进程组、合并 stdout/stderr 逐行回调、`cleanLine` 清洗、`Stop()` 先 SIGTERM 整组再 2 秒 SIGKILL、平台判断（非 Unix 返回 `ErrUnsupported`）。

本期把它抽成以 **argv** 为输入的内部执行引擎（如 `procRunner.start(argv []string, dir string, env []string, onLine, onExit)`），`shellRunner` 变成「拼 `/bin/sh -lc <command>` 后交给引擎」的薄壳，`sshRunner`（§4.2）同样交给引擎。行为与测试断言不变——这是纯重构，Phase 3 的 core 测试是这次重构的安全网。

### 4.2 远端执行（`core/remote.go`）

```go
// RemoteTarget 描述一次远端执行的目标。
type RemoteTarget struct {
    Host string // 必填：ssh 目标（别名或 user@host）
    Port int    // 0 表示默认
    User string // 空表示由 Host 决定
    Dir  string // 非空时先 cd 到该目录
}

// RemoteRunner 通过系统 ssh 在远端执行命令。
type RemoteRunner interface {
    // Start 在 target 上执行 command：每读到一行输出调用 onLine（stdout 与 stderr 合并），
    // 进程结束时调用 onExit（退出码；被主动停止时 code 为 -1 且 stopped 为 true）。
    Start(target RemoteTarget, command string, onLine func(string),
        onExit func(code int, stopped bool)) (Session, error)
}

func NewRemote() RemoteRunner
```

要点：

- **argv 直接构造，不经本地 shell**：
  `ssh [-p <port>] [-o BatchMode=yes] [-o ConnectTimeout=10] [-o ServerAliveInterval=30] [<user>@]<host> -- <远程命令行>`
  - `--` 之后整条命令作为**单个参数**传给 ssh，由远端登录 shell 解析；不经过本地 shell，避免二次转义
  - `BatchMode=yes` 是硬要求：需要密码或口令时立刻失败，而不是把界面挂在密码提示上
  - `ConnectTimeout=10` 保证主机不可达时快速失败；命令本身不设总超时（长任务由用户停止）
- **远端工作目录**：`Dir` 非空时把远程命令前置 `cd <目录> && `。目录转义规则：单引号包裹并把目录内的 `'` 转义为 `'\''`；以 `~/` 开头时保留 `~/` 在引号外（否则 `~` 不会被远端 shell 展开）
- **停止**：杀掉本地 ssh 进程组。语义是「断开连接」，远端进程是否随之结束取决于 ssh 自身行为（默认不加 `-tt`，见 §9）
- **输出清洗**：复用 `cleanLine`（剥离 ANSI、`\r` 只留最后一次覆盖）
- 非 Unix 平台沿用 `ErrUnsupported`

## 5. 界面与状态（ui/shell）

### 5.1 共用组件抽出

任务页已有的运行/输出组件（`outputBuffer`、`runStatus`、单次运行的 `taskRun`、状态标记与文案、输出面板渲染）抽到共用文件，由任务页与服务器页共用；任务页行为不变（Phase 3 的界面测试是安全网）。

### 5.2 侧边栏「服务器」分区

```
项目                     服务器
  portal-demo            ● 生产 web 1
  banmao/ui-lib            测试机 2
  …                      ＋ 新建服务器
```

- 分区与「项目」并列，列出全局库里的全部服务器；点击进入全局服务器页
- 「＋ 新建服务器」进入编辑表单（与项目/任务的编辑态同一套交互：保存 / 删除 / 取消）

### 5.3 全局服务器页（路由 `/s/{id}`）

```
生产 web 1                        [测试连接] [在终端中打开]
  名称     [生产 web 1        ]
  目标     [deploy@10.0.0.8   ]  端口 [22]  用户 [（空则用目标里的）]
  远端目录 [~/apps/portal     ]
  被引用   portal-demo（docs/… 目录：/srv/app）→ 点击进入该项目
  连接状态 最近一次测试：11:20:31 · 耗时 180ms（或「未测试」/「失败：…」）
  [删除服务器]（确认框提示「有 N 个项目正在引用」）
```

- 「测试连接」= 在远端跑 `echo portal-ok`，成功后显示往返耗时；失败显示可读原因。耗时只存在内存里，重启后回到「未测试」
- 「在终端中打开」= wezterm 新窗口执行 `ssh [-p port] [user@]host`（分离启动，可输密码、可交互）

### 5.4 项目页「服务器」页签

替换现有占位页；页签顺序不变（概览 / 任务 / Git / 文档 / 服务器）。

```
本项目引用的服务器(240，可拖拽)   │ 工具行：生产 web 1   deploy@10.0.0.8:22   [测试连接] [在终端中打开] [移除引用]
  生产 web 1          ● 运行中   │ 命令：[ git pull && systemctl --user restart portal   ]  [运行] [停止] [清空] [复制]
  测试机 2                       │ 最近： ▾ 最近执行的 10 条（按 项目 × 服务器 记，选中即填入命令）
  ＋ 引用服务器                  │ $ git pull && systemctl --user restart portal
                                │ Already up to date.
                                │ …（等宽、自动跟随末尾、上限 5000 行）
```

- 左列：本项目引用的服务器（每行显示名称与状态标记：○ 未运行 / ● 运行中 / ✓ 成功 / ✗ 非 0 退出 / ■ 已停止 / ! 连接失败），选中即可执行
- 「＋ 引用服务器」弹出全局库里尚未引用的服务器清单，选中即加入引用（可顺带填该项目在这台机上的远端目录）
- 生效的远端工作目录：项目引用的 `Dir` → 服务器的 `Dir` → 都为空时用远端登录目录
- 命令区：单行输入（回车即运行）、运行↔停止、清空、复制整段输出、历史下拉
- 输出面板：与任务页同款（等宽、`FollowEnd`、5000 行上限、按 100ms 节流重绘）
- 危险命令（`rm -rf`、`mkfs`、`dd`、`shutdown`、`reboot`、`systemctl stop/restart/disable`、`kill -9`、`truncate` 等模式命中）执行前弹确认，标题「在 <服务器名> 上执行危险命令？」，正文含命令原文；机制与「移除项目」的二次确认一致：`a.confirm` 注入时同步执行（便于测试），生产走后台协程弹系统对话框，确认后回主线程再启动，取消则不执行也不写入历史

### 5.5 状态

```go
// remoteState 是一个项目在「服务器」页签的状态。
type remoteState struct {
    selected string              // 当前选中的服务器 ID
    cmd      string              // 命令输入
    history  map[string][]string // 服务器 ID → 最近执行的命令（各 10 条，只在内存里）
    runs     map[string]*execRun // 服务器 ID → 运行状态（含输出缓冲）
    list     ui.ListState        // 引用列表
    listRow  int                 // 列表选中行（每帧由 selected 推出）
}
```

- 运行状态按「项目 × 服务器」区分：同一项目里两台服务器可以并行跑（互不干扰），同一台重复运行被忽略
- 并发上限：每个项目最多 4 个远端执行同时进行（与任务页一致），超出时提示并拒绝
- 「测试连接」复用同一执行管线，只是命令固定为 `echo portal-ok` 并记录耗时；测试结果也按服务器存在内存里
- 列表宽度记在 `App.remotePaneW`（默认 240），退出时写回 `settings.remotePaneWidth`（`store` 相应加字段，做法与 Git / 任务 / 文档页一致）
- 退出应用（`Flush`）终止所有远端连接，不留 ssh 进程

## 6. 错误处理

| 场景 | 行为 |
|------|------|
| Host 为空 | 保存时拒绝（「目标不能为空」）；运行按钮禁用 |
| 命令为空 | 运行按钮禁用，回车无效 |
| 连接失败（无密钥 / 主机不可达 / 端口不通） | ssh 的 stderr 原样进输出，状态「连接失败」，并提示「确认 ssh 免密可用，或用『在终端中打开』输密码」 |
| 需要密码（BatchMode 拒绝） | 同上，快速失败不卡界面 |
| 同一台服务器重复运行 | 忽略（按钮显示为「停止」） |
| 并发超限 | 提示「同时执行的远端命令已达上限 4」，不启动 |
| 停止 | 杀本地 ssh 进程组，状态「已停止」；提示「已断开连接，远端进程可能仍在运行」 |
| 危险命令 | 二次确认，取消则不执行、不写入历史 |
| 服务器已删除但项目仍引用 | 列表里显示「已移除」的占位行，提供「清理引用」 |
| 引用服务器时目录非法（含 `'`） | 允许保存（转义处理），执行时按 §4.2 规则处理 |
| 退出应用 | 终止所有远端连接 |
| 历史为空 | 历史下拉不可用（禁用） |

## 7. 测试策略

| 层 | 覆盖 |
|----|------|
| `store` | Server 与 ProjectServer 随文档往返、空字段 `omitempty`、`RemoveServer` 清理所有项目引用 |
| `core` | 执行引擎重构后本地执行的既有测试全绿（行为不变）；ssh argv 构造（别名 / user@host / port / dir 各组合、目录含空格与单引号、`~/` 保留）、参数含 `BatchMode=yes` 与 `ConnectTimeout`、停止杀进程组（用假 ssh 脚本）、输出清洗与退出码、错误向上传递 |
| `ui/shell` | 假 `RemoteRunner`：执行 → 输出逐行 → 状态与退出码、停止、清空与复制、历史写入与重跑、危险命令确认（注入拒绝时不执行）、并发上限拒绝、引用列表增删、已删除服务器的占位行与清理、全局页新建/编辑/删除与引用提示、侧边栏分区渲染 |
| 手工 | 真机 ssh（本机 `localhost` 或一台已配免密的机器）验收 §8 |

## 8. 验收标准

1. 侧边栏出现「服务器」分区，可新建 / 编辑 / 删除服务器；`Host` 支持 `~/.ssh/config` 别名与 `user@host`
2. 项目页「服务器」页签可引用 / 移除服务器，引用关系在全局页可见
3. 在一台已配免密的服务器上跑 `uname -a`：输出实时出现、可停止、可复制；重复运行被忽略
4. 未配免密的服务器：命令快速失败并给出可读原因（不卡在密码提示），「在终端中打开」可用 wezterm 起一个能输密码的 ssh 会话
5. 危险命令（如 `rm -rf /tmp/x`）执行前弹确认，取消则不执行
6. 删除服务器时提示引用它的项目数，删除后项目里的引用显示为已移除并可一键清理
7. 退出应用后没有遗留的 ssh 进程
8. `go test ./...` 通过

## 9. 假设与风险

- **不存凭据**：完全依赖系统 ssh（`~/.ssh/config`、密钥、agent）。框架没有钥匙串 API，若将来要存凭据需要另做设计（例如调用 `security` 命令）
- **停止的语义是「断开连接」**：`ssh` 客户端被杀后远端进程可能继续运行。默认不加 `-tt`（TTY 会引入 `\r` 回显与交互语义，输出不如现在干净）；将来可加「强制 TTY」开关
- **远端命令由远端登录 shell 解析**：引号、变量、管道都按远端 shell 的规则；Portal 只负责转义 `cd` 的目录
- **`~` 只在目录开头展开**：`~/sub` 正常，`/home/x/~/y` 不展开，属预期
- **执行是「每次一条命令」**：不存在远端任务清单，历史（每台服务器最近 10 条）与「测试连接」结果都只在内存里，重启后清空；落盘的是服务器定义与项目引用
- 并发上限 4 / 项目、输出上限 5000 行 / 次：与任务页保持一致的理由相同（防资源失控）
- 5b、5c 会复用本期的执行管线与 `ProjectServer.Dir`（5b 的部署目标目录），因此 `Dir` 放在「项目引用」上而不是只在服务器上

## 10. 实现顺序（供实现计划展开）

1. `store`：Server 模型、全局清单增删改查、项目引用、删除时清理引用 + 测试
2. `core`：抽出 argv 执行引擎（本地行为不变，既有测试保持绿）
3. `core/remote.go`：ssh argv、BatchMode / ConnectTimeout、目录转义、RemoteRunner + 测试
4. `ui/shell`：抽出共用的运行/输出组件（任务页改用共用件，测试保持绿）
5. `ui/shell`：remoteState 与执行流程（历史、危险确认、并发上限、停止、退出断开）+ 测试
6. 侧边栏「服务器」分区 + 全局服务器页（含测试连接与在终端中打开）+ 测试
7. 项目页「服务器」页签（引用列表、命令区、输出面板）+ 测试
8. 收尾：错误处理逐条对照 §6、`Flush` 断开连接、真机验收 §8