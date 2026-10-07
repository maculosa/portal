# Portal Phase 1 设计：应用骨架 + 项目注册/维护 + 备注

日期：2026-10-07
状态：已确认（待实现计划）

## 1. 背景与目标

Portal 是一个本地项目管理工具（Go + mygo 原生 UI，窗口自绘、无 webview）。完整能力覆盖 8 个功能域：项目维护、备注、执行开发、构建、Markdown 文档、git 日志、分支查看、服务器管理。

体量放不进一份实现计划，按依赖关系拆为 5 个子项目，各自独立走「设计 → 计划 → 实现」：

| # | 子项目 | 内容 | 状态 |
|---|--------|------|------|
| 1 | 应用骨架 + 项目注册/维护 | 侧边栏、页面路由、项目清单与元数据、持久化、备注 | **本文档** |
| 2 | Git 集成 | 提交日志、分支查看 | 后续 |
| 3 | 命令执行 | 开发运行、构建，实时输出 | 后续 |
| 4 | 文档管理 | Markdown 浏览/编辑/预览 | 后续 |
| 5 | 服务器管理 | 范围由其独立设计确定 | 后续 |

Phase 1 目标：一个可日常使用的骨架——能登记本地项目、维护元信息与备注、看到项目的探测状态，并为后续四个阶段留好扩展点。

## 2. 范围

### 本期包含

- 应用骨架：侧边栏 + Router 导航 + 四个页面（概览/任务/Git/服务器，后三个为占位）
- 项目注册：文件夹选择器添加、从 Finder 拖入文件夹添加、移除项目
- 项目维护：名称/描述/标签编辑；路径展示与失效检测
- 自动探测：git 状态（是否仓库、当前分支、有无未提交变更）、技术栈、路径有效性
- 快捷打开：Finder / 终端 / 编辑器
- 备注：每个项目一块 Markdown 文本区，失焦自动保存
- 侧边栏：搜索过滤 + 按标签分组
- 持久化：中心化 JSON、原子写、损坏恢复

### 本期不包含

- Git 日志与分支查看（Phase 2）
- 命令执行与构建（Phase 3）
- Markdown 文档管理（Phase 4）
- 服务器管理（Phase 5）
- 文件监听（探测只在选中时与手动刷新时执行）
- 设置界面（编辑器命令先以配置文件默认值支撑）
- 多窗口、全局搜索索引

## 3. 架构

### 3.1 分层与依赖方向

```
ui ──▶ core ──▶ store
```

- `store/`：数据模型与 JSON 持久化，无外部依赖，可纯单测
- `core/`：领域服务——项目探测（git/技术栈/路径）、外部打开（Finder/终端/编辑器）、文件夹选择抽象；不 import `ui`
- `ui/`：视图层——每帧重建的 view 函数，只读 app 状态、发起动作；不直接执行系统命令
- `main.go`：装配（加载 store、构造 app 状态、创建窗口与菜单）

`core/store` 不依赖 UI，是视图可测的前提。

### 3.2 目录结构

```
main.go                装配：加载 store、构造状态、窗口与菜单
store/
  model.go             Document / Project / Settings 数据结构
  store.go             Load / Save / 增删改查（原子写）
core/
  probe.go             Probe(path) Info：路径有效性、git 状态、技术栈
  open.go              Open(kind, path)：Finder / 终端 / 编辑器
  env.go               窄接口定义（Picker / Opener / Prober）+ 生产实现
ui/
  app.go               根视图：Sidebar + Router 装配
  sidebar/sidebar.go   项目列表 + 搜索 + 标签分组 + 添加按钮
  overview/overview.go 概览页（本期唯一完整页）
  tasks/tasks.go       占位页（执行开发/构建的落点）
  gitview/gitview.go   占位页（日志/分支的落点）
  servers/servers.go   占位页
```

现有 `core/` 下的四个占位视图（`project.go`/`git.go`/`runner.go`/`server.go`）迁入 `ui/` 对应目录；`core/` 只保留领域逻辑。顺带修复 [core/project.go](file:///Users/macmini/GolandProjects/my-app/core/project.go#L12) 的 `Porject` 拼写与 [core/server.go](file:///Users/macmini/GolandProjects/my-app/core/server.go#L9) 的接收者类型错误。`main.go` 的演示状态（name/count）与 `main_test.go` 的演示测试将被替换。

### 3.3 导航模型

使用框架原生 `ui.Router`，路由路径即状态：

| 路径 | 页面 |
|------|------|
| `/` | 空状态/欢迎页（无选中项目时） |
| `/p/{id}/overview` | 项目概览 |
| `/p/{id}/tasks` | 任务（占位） |
| `/p/{id}/git` | Git（占位） |
| `/p/{id}/servers` | 服务器（占位） |

- 侧边栏项 ID 为 `/p/{id}/overview`，点击即 push
- 内容区顶部页签在项目内切换 `/p/{id}/{tab}`，当前页签由路由推导
- 收益：后退/前进（⌘[ / ⌘]）、每页滚动与焦点状态保留、转场动画，全部由框架提供

### 3.4 异步与刷新

- 探测在后台 goroutine 执行，结果经 `Window.Update(func(){...})` 回主线程写入状态，随后自动重绘
- 探测结果只存内存（`map[id]Info`），不落盘；手动刷新或项目路径变更时失效
- 主线程纪律：视图与 `store` 的写操作只在主线程发生；探测 goroutine 只读路径、不回写 store

### 3.5 可测试性注入

`core` 定义三个窄接口，生产实现与测试 fake 分离：

```go
// Picker 选择本地文件夹（生产实现包装 mygo.Dialog.Open{Directory: true}）
type Picker interface{ PickFolder() (string, error) }

// Opener 在外部程序中打开路径
type Opener interface{ Open(kind OpenKind, path string) error }

// Prober 探测项目信息
type Prober interface{ Probe(path string) Info }

// OpenKind 外部打开目标
type OpenKind string // Finder / Terminal / Editor
```

视图测试通过注入 fake 的 Picker/Opener/Prober，用 `ui.NewTester` 走完整交互。

## 4. 数据模型与持久化

### 4.1 存储位置

`mygo.App.Path(mygo.PathUserData)`，macOS 下即 `~/Library/Application Support/Portal/portal.json`。

### 4.2 结构

```jsonc
{
  "version": 1,                      // 结构版本，预留演进
  "settings": {
    "editor": "code"                 // 编辑器命令，Phase 1 无设置 UI，可在文件中手改
  },
  "projects": [{
    "id": "a1b2c3d4e5f6",            // 首次添加时生成，随机 12 位十六进制，稳定标识
    "name": "my-app",                // 显示名，默认取目录名，可编辑
    "path": "/Users/macmini/GolandProjects/my-app",   // 绝对路径
    "description": "",               // 一句话描述
    "tags": ["go"],                  // 标签，用于侧边栏分组
    "notes": "",                     // Markdown 备注
    "createdAt": "2026-10-07T14:00:00+08:00",
    "updatedAt": "2026-10-07T14:00:00+08:00",
    "lastOpenedAt": "2026-10-07T14:30:00+08:00"
  }]
}
```

### 4.3 写入策略

- **原子写**：写临时文件 → rename 覆盖，避免半写损坏
- **保存时机**：增删项目、字段编辑提交、备注失焦、切换项目（更新 `lastOpenedAt`）
- **路径去重**：同一路径重复添加时选中已有项目并提示，不产生重复条目

### 4.4 探测信息（运行时，不落盘）

```go
type Info struct {
    PathExists bool     // 目录是否存在（失效检测）
    IsGit      bool     // 是否 git 仓库
    Branch     string   // 当前分支（detached 时为短 hash）
    Dirty      bool     // 有无未提交变更
    Stacks     []string // 技术栈：Go / Node / Flutter / Rust / Python / Swift …（按标志文件探测）
    Err        string   // 探测失败原因（空为成功）
}
```

技术栈标志文件：`go.mod`→Go、`package.json`→Node、`pubspec.yaml`→Flutter、`Cargo.toml`→Rust、`pyproject.toml`/`requirements.txt`→Python、`Package.swift`→Swift。

所有外部命令（git）都带超时（5s），失败不阻塞页面，显示"未知"。

## 5. 页面与交互

### 5.1 侧边栏（宽约 240）

- 顶部：搜索输入框，按名称/路径过滤（大小写不敏感）
- 中部：项目列表，按标签分组（`SidebarSection`），无标签的项目归入"未分组"；搜索结果命中时直接平铺展示
- 底部：「添加项目」按钮 → 打开文件夹选择器
- 整窗接受 Finder 拖入的文件夹（`OnFileDrop`），拖入即添加并选中
- 空库时仍显示侧边栏，内容区显示欢迎页

### 5.2 概览页

自上而下：

1. 标题区：项目名（可编辑）+ 路径（只读，可点击复制）
2. 失效警示条（仅当路径不存在）：提示 +「移除项目」
3. 探测卡片：路径状态、git 状态（仓库/分支/变更）、技术栈标签；「刷新」按钮；探测中显示占位状态
4. 快捷操作：「在 Finder 中显示」「在终端中打开」「用编辑器打开」
5. 描述：单行可编辑
6. 标签：可增删的标签编辑（回车添加，点 × 移除）
7. 备注：多行 Markdown 文本区，失焦保存；保存失败 toast 提示

### 5.3 占位页

任务（Runner）/ Git / 服务器（Server）三页沿用现有占位文案，统一追加「即将实现」说明与对应的后续阶段编号（Phase 3 / Phase 2 / Phase 5），避免误导。

### 5.4 菜单

- 文件 › 添加项目…（⌘O）
- 视图 › 刷新项目信息（⌘R）
- 其余保留框架默认

## 6. 错误处理

| 场景 | 行为 |
|------|------|
| `portal.json` 解析失败 | 备份为 `portal.json.bak`，以空库启动，toast 说明 |
| 写盘失败 | toast 报错，内存状态保留，下次保存重试 |
| 项目路径失效 | 概览页警示条 + 可从列表移除；侧边栏该项显示警告图标 |
| 打开外部程序失败 | toast 提示失败目标与命令名 |
| 探测命令超时/失败 | 该字段显示"未知"，页面其余部分正常，可手动刷新 |

## 7. 测试策略

| 层 | 测试 |
|----|------|
| `store` | JSON 往返；缺省/未知 version 的读取；损坏文件恢复（备份 + 空库）；Save→Load 幂等 |
| `core` | 技术栈探测（构造临时目录放置标志文件）；git 探测（临时 git 仓库，环境无 git 则 `t.Skip`）；Opener 经 fake exec 断言命令与参数 |
| `ui` | `ui.NewTester`：空状态 → 注入 fake Picker 添加项目 → 侧边栏出现 → 选中进概览 → 编辑名称/备注 → 切换页签；搜索过滤；标签分组；重复添加去重提示 |

## 8. 验收标准

1. 能通过选择器与拖拽添加项目，重启应用后清单与备注完整还原
2. 侧边栏支持搜索与标签分组，切换项目/页签有正确的路由与状态保留
3. 概览页正确展示探测结果（git 分支、变更状态、技术栈），刷新按钮生效
4. 备注失焦即保存；名称/描述/标签编辑可持久化
5. 三个快捷打开按钮可用，失败时有明确提示
6. 路径失效、文件损坏两类异常有可恢复的降级路径
7. `go test ./...` 通过

## 9. 假设与风险

- **任务页语义**：假定"任务"页是「执行开发/构建」的落点（Phase 3 落地）；若语义不同需在 Phase 3 设计时修正
- **框架 API 细节**：Tabs 与路由的同步、TextArea、Sidebar、菜单的具体用法以 mygo v0.2.15 的 `docs/ui` 为准，实现时核对
- **平台**：以 macOS 为第一目标（`open` / `open -a Terminal` / `code`），Linux/Windows 适配留到后续
- **ID 生成**：随机十六进制即可，不做路径哈希，避免重命名/移动后 ID 漂移

## 10. 实现顺序（供实现计划展开）

1. `store`：模型 + 持久化 + 测试
2. `core`：探测 + 打开器 + 接口与 fake + 测试
3. 骨架：Router + 侧边栏 + 占位页 + 空状态
4. 概览页：字段编辑 + 探测展示 + 快捷打开 + 备注
5. 添加流程：选择器 + 拖拽 + 去重 + 菜单
6. 收尾：错误处理、测试补全、手工验收