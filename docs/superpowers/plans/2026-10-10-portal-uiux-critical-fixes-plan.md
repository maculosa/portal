# Portal 项目管理 UI/UE 修正（第一批）实现计划

依据：[2026-10-10-portal-uiux-critical-fixes-design.md](../specs/2026-10-10-portal-uiux-critical-fixes-design.md)

## 约定

- 小步推进：每步单独跑测试，全绿再进下一步；接口与文案改动同步更新测试断言
- 界面与注释中文；`gofmt -w` 涉及文件；新增函数写函数级注释（含参数与返回值）
- 不改数据模型（仅 `core.Block` 扩展）；不改路由、布局框架与密钥存储

## 步骤 1：服务器页（§1 + §5）

文件：`ui/shell/servertab.go`、`ui/shell/servertab_test.go`

- `deployParams` 三处 `TextInput(...).Grow(1)` → `.FillWidth()`（构建命令 / 上传内容 / 发布后命令）；加注释说明「Field 内容列是垂直布局，Grow 会让宽度塌陷」
- `remoteCommandRow`：「运行」由 `ui.PrimaryButton` 改 `ui.Button`
- `deployBlock`：部署标题行下加灰字「构建 → 上传 → 发布，可在参数里配置」
- 测试（防回归的宽度断言）：
  - `r, _ := tt.Find("构建命令")`（Field 标签矩形）→ `ClickAt(r.X+r.W+60, r.Y+r.H/2)` → `tt.Type("echo hi")` → 断言引用的 `Build == "echo hi"`；对「上传内容」「发布后命令」同样处理
  - 修复前该点击落不进宽度为 0 的输入框、输入不生效，修复后生效——测试能区分两种状态
- 验证：`go test ./ui/shell`

## 步骤 2：危险动作规范（§2）

文件：`ui/shell/actions.go`、`accountpage.go`、`serverpage.go`、`taskpage.go`、`tasks.go`、`servertab.go`、`servers.go` 及各 `_test.go`

分小步：

1. `actions.go` 新增 `askConfirm(title, message string, onOK func())`（后台协程弹 `mygo.Dialog.Message`，`a.confirm` 注入优先；默认按钮 = 取消）；`askRemove`、`askRemoveServer` 改为调用它
   - 验证：`go test ./ui/shell -run TestRemoveProject`（既有确认测试保持全绿）
2. 账号页：编辑表单「删除」→「删除账号…」+ 确认（文案含凭据条数）；凭据「移除」去危险色 + toast「已从表单移除，保存后生效」
3. 密码行（`passwordRow`）：「复制」→「复制密码」、「清除」→「清除密码…」+ 确认；账号页/服务器页共用同一处改动
4. 任务页：编辑表单「删除」→「删除任务…」+ 确认（`deleteTask` 前挂 `askConfirm`）
5. 面板：「删除面板」→「移除面板」（中性色），保留「点「保存」后生效」提示；同步改 `serverpage_test.go` 的点击文本
6. 「移除引用」：引用有配置（`Dir/Build/Source/Excludes/DeleteExtraneous/Post` 任一非空）时「移除引用…」+ 确认；否则即时移除
7. 概览页路径失效横幅「移除项目」→「从清单中移除」（与页底动作一致）
- 验证：逐步 `go test ./ui/shell`；确认类测试均注入 `a.confirm`，断言「取消不删、确认才删」

## 步骤 3：侧栏分组去噪与折叠（§4）

文件：`ui/shell/sidebar.go`、`ui/shell/shell.go`（状态字段）、`ui/shell/rail_test.go`

- `App` 加 `collapsedGroups map[string]bool`（会话级，构造函数初始化）
- `projectSidebar`：先取 `projectGroups()`，把「项目数 ≤ 1」的组拆成平铺项（在分组之后按清单顺序展示）；其余分组用 `ui.SidebarSection(c, title, &open, ...)` 支持折叠，`open = !a.collapsedGroups[title]`
- 搜索态「搜索结果」、服务器侧栏不动
- 测试：单项目不出现分组标题；两项目分组出现标题且点击可折叠/展开；选中与路由不变
- 验证：`go test ./ui/shell`

## 步骤 4：Markdown 表格（§3）

文件：`core/markdown.go`、`core/markdown_test.go`、`ui/shell/docpage.go`、`ui/shell/docpage_test.go`

- 解析：新增 `BlockTable`；`Block` 增 `Header []Inline`、`Rows [][]Inline`；识别「含 `|` 的行 + 下一行是分隔行」，收集连续表格行；单元格切分后 `parseInlines`
- 渲染：`docBlock` 新增表格分支（表头行 + 数据行，列 `WidthPercent` 等分，行间 1px `Border`，单元格 `docRichText`）
- 测试：解析（标准表 / 无分隔行仍按段落 / 行内代码与粗体 / 空单元格与列数不齐）；渲染（`HasText` 表头与单元格）
- 验证：`go test ./core ./ui/shell`

## 步骤 5：收尾

- `go vet ./...`、`go test ./...`、`go test -race ./ui/shell`、`CGO_ENABLED=0 GOOS=linux/windows go build ./...`
- headless 导图抽查部署参数区（输入框可见）、侧栏（单项目不再分组）、文档表格渲染
- 提交并请用户按设计文档各节验收

## 风险

- 按钮文案改动会命中既有测试的点击文本（如「删除面板 宝塔面板」）：改文案时同步搜索测试中的旧文本
- `passwordRow` 为账号页与服务器页共用：改文案会同时影响两处的测试与文案预期，属预期行为
- 侧栏 `SidebarSection` 的 `open` 指针需每帧稳定（用 App 的 map 取地址），不要用局部变量
- 表格块作为一个元素进入预览的懒渲染列表：宽表恒等分列，超宽自然换行；不引入横向滚动