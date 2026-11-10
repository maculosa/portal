# Portal Phase 4 实现计划

依据：[2026-10-08-portal-phase4-docs-design.md](../specs/2026-10-08-portal-phase4-docs-design.md)（已确认）

## 约定

- 每步 `go build ./... && go test ./...` 通过后小步提交；手工运行 `go tool mygo dev`
- 沿用既有注入模式：`core` 用接口 + 假实现（测试注入），界面用 `ui.NewTester`
- 界面文案、代码注释用中文；`core` 不依赖 `ui`，解析是纯函数
- 每步完成后 `gofmt -w` 涉及文件

## 步骤 1：core/docs.go 扫描与列表

文件：`core/docs.go`、`core/docs_test.go`

- `Doc{Rel, Name, Dir, Size, ModTime}`、`DocStamp{Size, ModTime}`、`DocFile{Content, Stamp}`
- `DocReader` 接口 + `NewDocs()`；常量 `docSizeLimit`（1 MiB）、`docScanLimit`（2000）、`docIgnoreDirs`
- `List(root)`：递归（`filepath.WalkDir`），跳过隐藏目录与忽略目录、不跟随目录符号链接、扩展名大小写不敏感（`.md`/`.markdown`）、按 `Rel` 升序、达上限即停
- 验证：`go test ./core`

## 步骤 2：core/docs.go 读取、写入与冲突

文件：`core/docs.go`、`core/docs_test.go`

- `Read(root, rel)`：不存在返回 `os.ErrNotExist`，超过 `docSizeLimit` 返回 `ErrDocTooLarge`
- `Write(root, rel, text, base)`：`stat` 比对 `base`，不一致返回 `ErrDocChanged`；一致则原子写（临时文件 + 改名）
- `WriteForce(root, rel, text)`：忽略冲突直接原子写
- 验证：`go test ./core`

## 步骤 3：core/markdown.go 解析

文件：`core/markdown.go`、`core/markdown_test.go`

- `BlockKind`/`Block`、`InlineKind`/`Inline`、`ParseMarkdown(src) []Block`
- 块：标题 1-6（`#` 后必须有空格）、段落（连续非空行合并）、列表项（无序 `•` / 有序取实际序号，缩进续行并入、嵌套平铺、`- [ ]` 按普通项）、引用（连续 `>` 合并）、围栏代码块（``` / ~~~，未闭合到末尾）、分隔线、空行分隔
- 行内：`**粗**`、`*斜*`/`_斜_`、`` `代码` ``、`[文字](url)`（仅 http/https/mailto）；图片按 alt 文本；其余按文本
- 验证：`go test ./core`

## 步骤 4：文档页状态与读写流程

文件：`ui/shell/docs.go`（新建）、`ui/shell/shell.go`、`ui/shell/actions.go`、`ui/shell/shell_test.go`

- `docsState`（见设计 §6，含 `saveErr`）、`App.docs/docStates/docSeq/docPaneW`、`config.docs`
- `testApp` 注入 `fakeDocs`（脚本化列表/内容/写入记录/冲突）
- `ensureDocsLoaded`、`reloadDocs`、`openDoc`、`flushDocDraft`（防抖 + 失焦保存）、`overwriteDoc`、`reloadDoc`、`pickDoc`（切文件先处理草稿）、`stopDocs`（Flush 时落盘；冲突不动盘）
- 过期结果丢弃（`docSeq`）；保存状态徽标推导（§7 优先级）
- 测试：扫描只跑一次、点选读取、防抖保存写对路径与内容、冲突后不写盘且标 `conflict`、覆盖与重新加载、切文件先落盘、Flush 落盘、读取失败/过大
- 验证：`go test ./ui/...`

## 步骤 5：文档页（列表 + 工具行 + 编辑/预览）

文件：`ui/shell/docpage.go`（新建）、`ui/shell/pages.go`、`store/model.go`、`store/store.go`

- `ui.Split`（默认 280，写回 `settings.docPaneWidth`）：左 = 过滤框 + 分组列表（`ListState.Header` 吸顶标题、每行文件名 + 大小 · 修改时间）；右 = 工具行（相对路径、状态徽标、`ui.Segmented` 编辑/预览、重新加载、在编辑器中打开）+ 内容区
- 编辑：等宽 `ui.TextArea` 撑满；预览：`ui.List` 按块懒渲染（标题分级字号、`ui.RichText` 混排行内片段、代码块等宽 + 背景、引用竖线 + 灰字、分隔线）
- `tabNames`/`tabLabels` 在 `git` 与 `servers` 之间插入 `docs`；`pages.go` 接线
- 测试：分组与过滤、点选打开预览出现标题与代码块、切编辑、冲突行与「覆盖」、空态与错误态、面板宽度写回
- 验证：`go test ./ui/...`；`go tool mygo dev` 目视

## 步骤 6：收尾

- 错误处理逐条对照设计 §8；上限提示（扫描截断、文件过大）
- `Flush` 落盘未保存草稿（冲突时不动磁盘）
- `go vet ./...`、`go test ./...`、`CGO_ENABLED=0 GOOS=linux/windows go build ./...`
- 提交并请用户按设计 §10 的 7 条验收

## 风险与回退

- 极简解析的边界（未闭合围栏、`#` 无空格、嵌套列表）先在单测里钉死，后续扩展块类型不影响界面（渲染按块类型分发）
- 预览懒渲染依赖 `ui.List` 的虚拟化；若发现长文档仍卡，先降文件上限再考虑分块
- 冲突检测用 `size+mtime`，同一秒的改动可能漏检，属预期
- 若 `ui.Link` 在 `RichText` 内的用法与预期不符，链接降级为强调色文本（预览其余部分不受影响）