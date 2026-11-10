# Portal Phase 4 设计：文档管理（Markdown 浏览 / 编辑 / 预览）

日期：2026-10-08
状态：已确认（待实现计划）
上游：`2026-10-07-portal-phase1-design.md`

## 1. 背景与目标

Phase 1 交付骨架与项目维护，Phase 2 交付只读 Git 视图，Phase 3 交付任务页。项目里的文档（README、CHANGELOG、`docs/` 下的设计文档）目前只能切到编辑器看，Portal 里没有任何落点。

本期目标：新增第五个页签「文档」——把项目里的 Markdown 文件列出来，能读、能改、能看渲染效果，改动直接写回项目里的真实文件。

## 2. 范围

### 本期包含

- `core/docs.go`：扫描项目里的 Markdown 文件、读取与写入（带磁盘指纹与冲突判定）
- `core/markdown.go`：极简 Markdown 解析（块模型 + 行内片段），零第三方依赖
- 文档页：文件列表（按目录分组、可过滤、可拖拽宽度）+ 工具行 + 编辑/预览切换 + 自动保存与冲突处理
- `store`：`Settings.DocPaneWidth`（记住文件列表宽度）

### 本期不包含

- 新建 / 删除 / 重命名文档：在 Portal 外完成（工具行提供「在编辑器中打开」）
- 目录树折叠展开、全文搜索、搜索命中高亮：只按目录分组的平铺列表 + 路径过滤
- 图片、表格、任务列表、脚注、内联 HTML 的渲染：按纯文本呈现（见 §4 的解析子集）
- 文件监听：外部改动靠工具行的「重新加载」与保存前的冲突检测发现
- 把概览页「备注」导出为项目里的文件；备注继续存在 `portal.json`，与文档页互不影响
- 多文档对比、历史版本、只读预览窗口

## 3. 领域层（core/docs.go）

```go
// Doc 是项目里的一个 Markdown 文件（扫描结果，不含内容）。
type Doc struct {
    Rel     string    // 相对项目根的路径，斜杠分隔，如 docs/phase1-design.md
    Name    string    // 文件名，如 phase1-design.md
    Dir     string    // 相对目录，根目录为空串
    Size    int64     // 字节数
    ModTime time.Time // 最后修改时间
}

// DocStamp 是文件在磁盘上的指纹，用作保存前的冲突基线。
type DocStamp struct {
    Size    int64
    ModTime time.Time
}

// DocFile 是读到的文件内容与它的指纹。
type DocFile struct {
    Content string
    Stamp   DocStamp
}

// DocReader 扫描与读写项目里的 Markdown 文件。
type DocReader interface {
    // List 递归扫描 root 下的 .md/.markdown，按相对路径升序返回。
    // 忽略隐藏目录与常见构建/依赖目录；不跟随目录符号链接；最多返回 docScanLimit 个。
    List(root string) ([]Doc, error)
    // Read 读取 root/rel：文件不存在时返回 os.ErrNotExist，
    // 超过 docSizeLimit 时返回 ErrDocTooLarge。
    Read(root, rel string) (DocFile, error)
    // Write 在 base 与磁盘当前指纹一致时写入 text，并返回写入后的新指纹
    // （供调用方刷新基线，避免连续保存被误判为冲突）；
    // 不一致返回 ErrDocChanged；写入是原子的（临时文件 + 改名），失败时磁盘保持原样。
    Write(root, rel, text string, base DocStamp) (DocStamp, error)
    // WriteForce 忽略冲突直接写入（用户在冲突提示中选择「覆盖」），
    // 同样返回写入后的新指纹。
    WriteForce(root, rel, text string) (DocStamp, error)
}

func NewDocs() DocReader
```

常量：

| 常量 | 值 | 说明 |
|------|----|------|
| `docSizeLimit` | 1 MiB | 单个文件可读写的上限，超出只提示走编辑器 |
| `docScanLimit` | 2000 | 单次扫描返回的文件数上限 |
| `docIgnoreDirs` | `.git`、`node_modules`、`vendor`、`dist`、`build`、`target`、`Pods`、`DerivedData`、`__pycache__` | 扫描时跳过的目录名；另有「以 `.` 开头」的统一规则 |

要点：

- 扩展名匹配大小写不敏感（`.md`、`.markdown`、`.MD` 都算）
- `ErrDocTooLarge`、`ErrDocChanged` 是两个具名错误，供界面区分提示
- 写入是原子写（临时文件 + 改名）并保持原文件权限；写入返回新指纹，界面据此刷新基线
- 截断判断：`List` 返回的数量等于 `docScanLimit` 即视为被截断，界面据此提示
- 路径一律用相对路径 + 斜杠：界面显示与 `Doc.Rel` 一致，落到 `filepath.Join(root, filepath.FromSlash(rel))`

## 4. 解析（core/markdown.go）

解析是纯函数：输入 Markdown 文本，输出块列表；不读文件、不碰界面。

```go
// BlockKind 是块的类型。
type BlockKind uint8

// 块类型。
const (
    BlockParagraph BlockKind = iota // 段落
    BlockHeading                    // 标题
    BlockListItem                   // 列表项
    BlockQuote                      // 引用
    BlockCode                       // 围栏代码块
    BlockRule                       // 分隔线
)

// InlineKind 是行内片段的类型。
type InlineKind uint8

// 行内片段类型。
const (
    InlineText     InlineKind = iota // 普通文本
    InlineCode                       // 行内代码
    InlineEmphasis                   // 斜体
    InlineStrong                     // 粗体
    InlineLink                       // 链接，URL 仅 http/https/mailto
)

// Inline 是行内的一个片段。
type Inline struct {
    Kind InlineKind
    Text string // 文本；链接为链接文字
    URL  string // 仅链接使用
}

// Block 是解析出的一个块。一个列表项即一个块，便于按行懒渲染。
type Block struct {
    Kind    BlockKind
    Level   int      // Heading：标题层级 1-6
    Inlines []Inline // Paragraph / Heading / ListItem / Quote 的行内片段
    Text    string   // Code：代码块原文（含内部空行）
    Marker  string   // ListItem：渲染标记，无序为 "•"，有序为 "3."
}

// ParseMarkdown 把 Markdown 文本解析为块列表。
func ParseMarkdown(src string) []Block
```

解析子集（简化是有意的，不追求 CommonMark 完整）：

| 语法 | 处理 |
|------|------|
| `#` 到 `######` + 空格 | 标题，层级 1-6；`#` 后没有空格按段落 |
| 连续非空行 | 合并为一个段落（行内换行按空格连接） |
| `-` / `*` / `+` + 空格 | 无序列表项，标记 `•`；每行一项，缩进的续行并入同一项 |
| `1.` / `1)` + 空格 | 有序列表项，标记为序号（`3.`）；序号按实际数字显示，不重新编号 |
| 嵌套列表 | 平铺为同级项（缩进不改变层级） |
| `- [ ]` / `- [x]` | 按普通列表项，文本保留 `[ ]` |
| `>` 开头，连续行 | 合并为一个引用块，内部行内解析 |
| ``` 或 ~~~ 围栏 | 代码块，内容原样保留；未闭合时一直到文本末尾 |
| `---` / `***` / `___`（≥3 个，整行） | 分隔线 |
| 空行 | 分隔块 |
| `**粗**`、`*斜*`、`_斜_` | 行内粗体/斜体；不支持嵌套强调 |
| `` `代码` `` | 行内代码 |
| `[文字](url)` | `http`/`https`/`mailto` 渲染为链接，其余协议按普通文本 |
| `![alt](url)` | 按文本 `alt` 呈现（不渲染图片） |
| 表格、HTML、脚注 | 按普通文本，不解析 |

## 5. 界面（文档页）

页签顺序变为：概览 / 任务 / Git / **文档** / 服务器（`tabNames` 在 `git` 与 `servers` 之间插入 `docs`）。

```
文档(280，可拖拽)                │ 工具行：docs/phase3-tasks-design.md  已保存  [编辑|预览]  [重新加载] [在编辑器中打开]
  搜索文档…                       │
  ── 根 ──                        │ （编辑）等宽 TextArea 撑满；停止输入或失焦自动保存
   README.md                      │
  ── docs ──                      │ （预览）原生渲染：标题 / 段落 / 列表 / 代码块 / 引用 / 分隔线
   phase1-design.md               │
   phase2-git-design.md           │
   phase3-tasks-design.md         │
  ── 共 12 个文件 ──              │
```

- 左侧：过滤输入框（按相对路径子串，大小写不敏感）+ `ui.List`；目录分组用 `ListState.Header` 的分节标题行（复用 Git 页分支面板的做法），根目录一组标题为「根」；每行显示文件名与二级信息（大小 · 最后修改时间，时间复用 `relativeTime`）
- 右侧：工具行 + 内容区
  - 工具行：相对路径（等宽）、保存状态（已保存 / 未保存 / 磁盘已被修改 / 保存失败）、`ui.Segmented` 的「编辑 | 预览」、重新加载、在编辑器中打开
  - 冲突时工具行下方多一行说明「磁盘上的文件已被外部修改」+「覆盖」按钮（读磁盘版本的「重新加载」就在工具行上，不重复放）
  - 编辑：`ui.TextArea` + `.Font("monospace")`，撑满内容区，`.Label("文档编辑区")`
  - 预览：`ui.List` 懒渲染（每行一个块，与任务页输出面板同一模式）
- 块渲染：
  - 标题：层级映射字号（1→22、2→18、3→16、4-6→14）并加粗
  - 段落 / 列表项 / 引用：`ui.RichText` 混排行内片段；列表项前缀 `Marker`（有序项右对齐到固定宽度）
  - 行内代码：等宽 + `Surface` 背景；粗体用 `Weight 700`；斜体用 `Italic`；链接用 `ui.Link`（在 RichText 内），点击由宿主用浏览器打开
  - 代码块：等宽、`Surface` 背景、圆角，整块内边距
  - 引用：左侧 2 DIP 竖线（用一个细 Box 模拟）+ 灰字
  - 分隔线：一条横向细线
  - 空文档：提示「这个文件是空的」

## 6. 状态与并发（ui/shell）

```go
// docsState 是一个项目在文档页的状态。
type docsState struct {
    docs     []core.Doc    // 扫描结果
    truncated bool         // 扫描达到上限被截断
    loaded   bool          // 是否已扫描过
    listErr  string        // 扫描失败说明
    filter   string        // 文件过滤词
    selected string        // 当前文件的相对路径
    file     core.DocFile  // 打开的文件内容与指纹
    draft    string        // 编辑草稿
    seen     string        // 上一帧的草稿，用于判断输入是否停止
    dirty    bool          // 有未保存改动
    conflict bool          // 磁盘已被外部修改
    openErr  string        // 打开失败说明（不存在 / 过大）
    saveErr  string        // 最近一次保存失败说明
    mode     int           // 0 编辑 / 1 预览
    at       time.Time     // 草稿最近一次变化的时间（防抖基准）
    list     ui.ListState  // 文件列表
    listRow  int           // 列表选中行（每帧由 selected 推出）
}
```

`App` 另增：`docs core.DocReader`（经 `config.docs` 注入，测试用假实现）、`docStates map[string]*docsState`、`docSeq map[string]int`、`docPaneW float32`（退出时写回 `settings.docPaneWidth`）。过滤词只影响展示，不改动 `docs` 本身。

- 扫描、读取、写入都在 `asyncRun` 的后台协程执行，结果回主线程写状态；`docSeq` 用于丢弃过期结果（切换项目或文件后回来的旧结果）
- 首次进入文档页时扫描一次（与任务页建议同样的「只探一次」策略）；工具行的「重新加载」重新扫描并重读当前文件
- 编辑防抖：草稿与上一帧不同即记录时间，静置 `docSaveDebounce`（500ms，与备注一致）或编辑器失焦时保存
- 退出应用（`Flush`）：无冲突时把未保存草稿落盘；冲突时不动磁盘（不覆盖外部改动）

## 7. 保存与冲突

保存走 `Write(root, rel, draft, 打开或上次保存时的指纹)`：

| 情况 | 行为 |
|------|------|
| 指纹一致 | 写入成功，刷新基线指纹，状态「已保存」 |
| 指纹不一致 | 返回 `ErrDocChanged`，不写盘，状态「磁盘已被修改」，工具行给出「覆盖 / 重新加载」 |
| 其他失败 | 保留草稿与未保存状态，toast 提示原因 |

- 「覆盖」→ `WriteForce`，成功后刷新指纹并清冲突
- 「重新加载」→ 重读文件，丢弃草稿，清冲突；文件已被删除时提示不存在并刷新列表
- 切换文件或项目时：有未保存改动且无冲突 → 先落盘；有冲突 → 丢弃草稿并提示「已放弃未保存的改动（磁盘版本较新）」，避免静默覆盖外部改动

工具行的保存状态徽标按优先级取一个：保存失败（`saveErr` 非空）> 磁盘已被修改（`conflict`）> 未保存（`dirty`）> 已保存；一次成功保存会清掉 `saveErr` 与 `conflict`。

## 8. 错误处理

| 场景 | 行为 |
|------|------|
| 项目目录不存在 | 整页提示（与 Git 页的 `gitNotice` 一致） |
| 扫描失败（权限等） | 列表区显示一行错误，不影响其他页面 |
| 扫描达到上限 | 列表底部一行「已达上限 2000 个文件，仅显示前 2000 个」 |
| 没有 Markdown 文件 | 列表空态「这个项目里没有 Markdown 文件」 |
| 读取失败 | 右侧提示原因，保留工具行以便「在编辑器中打开」 |
| 文件过大（>1 MiB） | 提示「文件过大，建议用编辑器打开」 |
| 保存冲突 | 见 §7，绝不静默覆盖 |
| 保存失败（只读、磁盘满） | toast + 状态「保存失败」，草稿保留 |
| 预览遇到不支持的语法 | 按文本呈现，不报错 |

## 9. 测试策略

| 层 | 覆盖 |
|----|------|
| `core/docs.go` | 临时目录构造：嵌套目录、`.git`/`node_modules`/隐藏目录被忽略、`.MD` 大小写、排序、目录符号链接不跟随、扫描上限截断；`Read`/`Write` 往返、`ErrDocTooLarge`、外部改动后 `Write` 返回 `ErrDocChanged`、`WriteForce` 覆盖成功 |
| `core/markdown.go` | 标题 1-6 与「`#` 后无空格」；段落合并与空行分隔；无序/有序列表（缩进续行、嵌套平铺、`- [ ]`）；引用多行合并；围栏代码块（未闭合、含空行、`~~~`）；分隔线；行内粗/斜/代码/链接（非 http 协议按文本）；图片按 alt 文本；空输入 |
| `ui/shell` | 假 `DocReader`：列表渲染与目录分组、过滤、点选打开预览出现标题与代码块、切到编辑、停止输入自动保存（断言写入的相对路径与内容）、冲突提示与「覆盖 / 重新加载」、读取失败与过大提示、页签接线 |

## 10. 验收标准

1. 打开一个真实项目，文档页列出根目录与 `docs/` 下的 `.md`，按目录分组，`node_modules` 等被忽略
2. 预览渲染正确：标题层级、段落、列表、代码块、引用、分隔线、行内粗斜体/行内代码/链接（链接点击由浏览器打开）
3. 切到编辑，改动停止输入后自动落盘；退出应用重进，内容与改动都在
4. 用外部编辑器改同一文件后回到 Portal 再改动保存：提示冲突，选「覆盖」写我的版本、选「重新加载」读磁盘版本，两者行为符合预期
5. 文件列表宽度可拖拽并记住（重启后保持）
6. 大文件（>1 MiB）、读取失败、扫描失败都有明确提示，界面不卡
7. `go test ./...` 通过

## 11. 假设与风险

- 极简解析是有意为之：表格、任务列表、图片、HTML 按文本呈现；将来要更完整的渲染，可在 `core/markdown.go` 内扩展块类型而不动界面（渲染层按块类型分发）
- 预览按块懒渲染，长文档不卡；但单文件仍限制 1 MiB，且 `TextArea` 编辑大文件可能偏慢，实测卡顿可下调上限
- 大目录：扫描上限 2000 个文件；超过时提示而非静默截断
- 冲突检测用 size + mtime：同一秒内的外部改动可能漏检，属可接受的低概率
- 不做文件监听：外部改动要等「重新加载」或一次保存才会发现
- 写盘是原子写（临时文件 + 改名），与 `store` 的做法一致；不引入第三方依赖，解析器自写

## 12. 实现顺序（供实现计划展开）

1. `core/docs.go`：扫描与列表（忽略规则、上限、排序）+ 测试
2. `core/docs.go`：读取、写入、冲突与强制覆盖 + 测试
3. `core/markdown.go`：块解析与行内解析 + 测试
4. `ui/shell`：`docsState`、扫描/读取/写入流程、防抖保存与冲突处理 + 测试
5. 文档页：文件列表 + 工具行 + 编辑/预览 + 页签接线 + `Settings.DocPaneWidth` + 测试
6. 收尾：错误处理逐条对照 §8、`Flush` 落盘、上限提示、验收