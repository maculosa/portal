# Portal Phase 2 设计：Git 日志与分支（只读）

日期：2026-10-07
状态：已确认（待实现计划）
上游：`2026-10-07-portal-phase1-design.md`

## 1. 背景与目标

Phase 1 已交付应用骨架、项目注册/维护与备注；Git 页目前是占位页（`ui/shell/placeholders.go` 的 `gitPage`）。Phase 1 的探测已经会读当前分支与工作区是否脏，本期把它扩展成完整的只读 Git 视图。

本期目标：在 Git 页看到提交日志、分支列表，以及选中提交的完整信息与变更文件；支持本地搜索、增量加载与复制哈希。

## 2. 范围

### 本期包含

- `core/git.go`：只读 `GitReader`（Log / Branches / Detail）与命令解析，附单测
- Git 页：分支面板 + 日志表（搜索、刷新、增量加载）+ 提交详情面板
- 复制完整哈希
- 空态与错误处理（非仓库、空仓库、命令失败、超时）

### 本期不包含

- 任何写操作：切换/新建/删除分支、fetch/pull/push、commit、stash
- diff 正文（unified diff 着色）
- 提交图（分支拓扑/graph）、blame、文件历史
- 跨项目聚合视图

## 3. 数据层设计（core/git.go）

```go
// Commit 一条提交记录。
type Commit struct {
    Hash    string    // 完整哈希
    Short   string    // 短哈希
    Subject string    // 标题（首行）
    Author  string    // 作者名
    Email   string    // 作者邮箱
    Date    time.Time // 作者时间
    Refs    []string  // 装饰：如 "HEAD -> main"、"tag: v1.0"
}

// Branch 一个分支。
type Branch struct {
    Name     string    // 本地为 main，远程为 origin/main
    Local    bool      // true 本地，false 远程
    Current  bool      // 是否为当前 HEAD 所在分支
    Upstream string    // 上游分支名，空表示未设置
    Ahead    int       // 相对上游领先的提交数
    Behind   int       // 相对上游落后的提交数
    Date     time.Time // 最后一个提交的时间
}

// FileChange 提交中的一个文件变更。
type FileChange struct {
    Status string // A / M / D
    Path   string
    Adds   int    // 新增行数（二进制为 0）
    Dels   int    // 删除行数（二进制为 0）
    Binary bool   // 是否为二进制文件
}

// CommitDetail 提交详情。
type CommitDetail struct {
    Commit
    Body  string       // 提交正文（不含标题行）
    Files []FileChange
}

// GitReader 只读的 git 查询。所有方法都不改变仓库状态。
type GitReader interface {
    Log(path, branch string, skip, limit int) ([]Commit, error) // branch 为空时用 HEAD
    Branches(path string) ([]Branch, error)
    Detail(path, hash string) (CommitDetail, error)
}

// ErrNotRepository 表示目录不在 git 仓库中（界面据此显示空态而非报错）。
var ErrNotRepository = errors.New("core: not a git repository")
```

生产实现 `NewGit()` 复用 `core` 现有的 `runner` 注入点，测试注入记录器即可断言命令与参数。

### 命令与解析（已在真实仓库验证）

| 用途 | 命令 | 解析要点 |
|------|------|----------|
| 确认是仓库 | `git -C <path> rev-parse --is-inside-work-tree` | 失败 → `ErrNotRepository` |
| 提交日志 | `git -C <path> log <branch> --max-count=N --skip=M --date=iso-strict --pretty=format:%H%x1f%h%x1f%an%x1f%ae%x1f%aI%x1f%D%x1f%s%x1f%b%x1e` | 按 `\x1e`（0x1e）切记录、`\x1f` 切字段；第 8 段是正文（可含换行），按 8 段上限切分；`%D` 以逗号分隔装饰 |
| 分支列表 | `git -C <path> for-each-ref --sort=-committerdate --format=%(refname)%1f%(refname:short)%1f%(committerdate:iso-strict)%1f%(HEAD)%1f%(upstream:short)%1f%(upstream:track) refs/heads refs/remotes` | `refs/heads/` 为本地、`refs/remotes/` 为远程；跳过 `*/HEAD` 符号引用；`%(HEAD)` 为 `*` 表示当前分支；track 形如 `ahead 1, behind 2` / `gone` / 空 |
| 详情·元信息与行数 | `git -C <path> show --first-parent --no-renames --numstat --pretty=format:<同上 8 段格式> <hash>` | 首行为元信息；随后 `新增\t删除\t路径`，二进制为 `-\t-\t路径` |
| 详情·状态字 | `git -C <path> show --first-parent --no-renames --name-status --pretty=format: <hash>` | `状态\t路径`，与上一条按路径合并 |

要点：`--numstat` 与 `--name-status` 同时给出时只有后者生效（已实测），因此详情用两条命令按路径合并；`--no-renames` 让重命名呈现为 D+A，路径在提交内唯一，合并无歧义；合并提交按第一父提交展示（`--first-parent`），无变更文件时界面明示。

超时：每次查询单独计时，`Log` 15s，`Branches`/`Detail` 10s；失败返回 error（英文，供程序处理），界面映射为中文提示。

## 4. 状态与异步（ui/shell/git.go）

```go
// gitState 是一个项目在 Git 页的加载状态，随项目各自保留。
type gitState struct {
    branch   string                     // 正在查看的分支（空 = 当前 HEAD）
    commits  []core.Commit              // 已加载的提交，按时间倒序
    branches []core.Branch              // 分支列表
    detail   map[string]core.CommitDetail // 详情缓存：哈希 → 详情
    selected string                     // 选中的提交哈希
    loading  bool                       // 正在加载日志/分支
    more     bool                       // 还有更早的提交可加载
    err      string                     // 最近一次失败的中文描述
    query    string                     // 搜索词（仅本地过滤）
    list     ui.ListState               // 日志表状态（选中、滚动位置）
    branchList ui.ListState             // 分支列表状态
}

// App 新增字段：git map[string]*gitState（项目 ID → 状态），gitSeq map[string]int（丢弃过期结果）
```

- **加载时机**：进入 Git 页且无数据 → 自动加载；「刷新」→ 清空该项目的状态并重载；点击分支 → 以该分支重载日志；切项目各自保留
- **加载内容**：`loadGit(id)` 并发拉取 `Log(branch, 0, 200)` 与 `Branches()`，结果经 `win.Update` 回写主线程
- **增量**：每批 200 条，最多 5000 条；达到上限后停止加载并提示
- **详情**：按需加载（选中提交时），命中 `detail` 缓存则直接用
- **并发**：与探测一致的 seq 序号机制；`loading` 期间不重复触发同一请求

## 5. 页面与交互

```
分支面板(280，可拖拽)         │ 工具行：[搜索提交……]  当前分支：main   [刷新]
[本地]                        │ 提交表：短哈希 | 提交信息 | 作者 | 时间
  ● main         2 小时前     │   a1b2c3d  修复登录态  lqf   2 小时前
  feature  ↑1 ↓2             │   …（虚拟化，滚到底自动加载）
[远程]                        │
  origin/main    2 小时前     │ 提交详情
                             │   a1b2c3d [复制]  lqf  2026-10-07 14:59  HEAD -> main
                             │   提交正文（等宽，保留换行）
                             │   共 3 个文件 +58 −6
                             │   M | ui/shell/git.go | +40 −2
```

- **分支面板**：`ui.Split` 分隔条可拖拽调整宽度（默认 280，退出时写回设置 `settings.gitBranchWidth`，下次启动恢复）；面板内用 `ui.List` + `ListState.Header` 分「本地」「远程」两节；`Label` 为分支名（可键入首字母选择）；分支名占满整行，第二行显示上游状态与最后提交的相对时间；当前分支名前加 `●`；`Ahead/Behind` 非零时显示 `↑n ↓n`；上游 `gone` 时显示「上游已失效」
- **日志表**：`ui.Table`，列 `短哈希(90) | 提交信息(伸缩) | 作者(120) | 时间(150)`；`Selected` 单选，`Key` 为哈希、`Label` 为提交信息；时间显示为相对时间（如「2 小时前」）
- **工具行**：搜索框（过滤提交信息与作者，大小写不敏感；占位文案注明「过滤已加载的提交」）+ 当前分支名 + 刷新按钮 + 加载中指示
- **详情面板**（高 280，内部滚动）：元信息行含短哈希与「复制」按钮（复制完整哈希）、作者、绝对时间、`Refs` 标签；正文等宽展示；变更文件表 `状态 | 路径 | +N −N`，上方汇总「共 N 个文件 +X −Y」
- **空态与提示**：非仓库 →「该目录不在 git 仓库中」；空仓库 →「还没有提交」；加载中 →「正在读取…」；搜索无命中 → 列表内「没有匹配的提交」；达到加载上限 → 底部提示

## 6. 错误处理

| 场景 | 行为 |
|------|------|
| 非 git 仓库 | 空态提示，不重试（由 `ErrNotRepository` 判定） |
| 命令失败或超时 | 页面错误行 + toast，保留已加载数据，「刷新」可重试 |
| 详情加载失败 | 详情面板显示错误行，再次点选可重试 |
| 分支无上游 / 上游 gone | 不显示 `↑↓`，或显示「上游已失效」 |
| 加载上限 | 停止增量加载并在列表底部说明 |

## 7. 测试策略

| 层 | 覆盖 |
|----|------|
| `core` | 假 runner 断言命令与参数（`--max-count/--skip/--first-parent/--no-renames/分支参数`）；解析用例：常规提交、多行正文、装饰 `HEAD -> main`、空仓库、合并提交、二进制文件、upstream 三态（领先落后 / 无上游 / gone）、远程 `HEAD` 过滤、非仓库 → `ErrNotRepository` |
| `ui` | 假 `GitReader` + `ui.NewTester`：进入 Git 页自动加载 → 提交表出现；点选提交 → 详情与文件统计出现；搜索过滤生效；点分支 → 以该分支重载并高亮；非仓库 → 空态文案；刷新清缓存重载。复制哈希只断言点击不报错（剪贴板读取留给手工验收） |

## 8. 验收标准

1. 选中项目进入 Git 页，自动看到当前分支的最近提交与完整分支列表
2. 分支列表区分本地/远程、标记当前分支、显示最后提交时间与领先/落后
3. 点选提交看到完整信息与变更文件（状态、路径、增删行数）及汇总
4. 搜索框按提交信息与作者过滤已加载提交
5. 滚动到底部自动加载更早提交，界面不卡顿
6. 复制哈希可用；非仓库、空仓库、失败均有明确提示
7. `go test ./...` 通过

## 9. 假设与风险

- 合并提交按第一父提交展示；若与合并结果差异较大属预期行为，界面已注明「按第一父提交」
- 解析按 `\x1f` 分字段、第 8 段吞掉剩余内容：提交正文含 `\x1f` 的概率极低，可接受
- 搜索只覆盖已加载的提交（界面注明），不是全仓库搜索
- 已加载提交上限 5000 条，防止长时间滚动无限累积内存
- 时间显示为相对时间（依赖本机时区），详情面板同时给出绝对时间

## 10. 实现顺序（供实现计划展开）

1. `core/git.go`：类型、接口、命令与解析 + 单测
2. `ui/shell`：`gitState` 与加载流程（loadGit / loadMore / loadDetail）+ 测试
3. Git 页：分支面板 + 工具行 + 日志表
4. 提交详情面板 + 复制哈希
5. 空态、错误处理、增量加载与上限
6. 收尾：测试补全、`go vet`、验收