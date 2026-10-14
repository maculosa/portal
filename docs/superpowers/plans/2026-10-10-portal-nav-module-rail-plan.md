# Portal 导航重构 实现计划

依据：[2026-10-10-portal-nav-module-rail-design.md](../specs/2026-10-10-portal-nav-module-rail-design.md)（待确认）

## 约定

- 每步 `go build ./... && go test ./...` 通过后小步提交（中文提交信息）；手工运行 `go tool mygo dev` 目视
- 纯导航重排：不动 `store` 模型、不动 `core`、不改路由路径与页面内容
- 界面与代码注释用中文；每步完成后 `gofmt -w` 涉及文件
- 图标用内联 SVG 常量（`ui.MustParseSVG`），不新增图标文件与依赖；先渲染截图确认描边 / 填充可用，不可用则退回纯填充形状
- 后续修订：全部图标改为静态资源 `ui/shell/icons/*.svg` + `//go:embed`（见 `ui/shell/icons.go`），
  代码里只留具名变量（`folderIcon` 等），外观与渲染方式不变

## 步骤 1：模块图标栏骨架

文件：新增 `ui/shell/rail.go`；改 `ui/shell/shell.go`、`ui/shell/pages.go`、`ui/shell/sidebar.go`

- `shell.go`：新增常量 `railWidth = 56`；`App` 增 `module string`（粘性模块，用于欢迎页等非模块路由）、`modulePaths map[string]string`（模块 → 上次路由）、`serverQuery string`（服务器搜索草稿）
- `rail.go`：
  - `navModules` 表：`{id, label string, icon *ui.SVG}`，两项（projects / servers）；两个内联 SVG 常量（文件夹、机架），图标 18px
  - `moduleOf(path string) string`：`/p/` → projects、`/s/` → servers、其余 `""`
  - `a.currentModule() string`：`moduleOf(router.Path())` 非空时用它并写回 `a.module`，否则用 `a.module`
  - `a.rememberModulePath()`：`moduleOf` 非空时把当前路由记入 `modulePaths`（`View` 每帧调用）
  - `a.switchModule(id string)`：与当前模块相同则空操作；否则 `router.Replace(modulePaths[id])`，无记忆时用默认——projects 取最近打开项目概览（无项目回欢迎页），servers 取第一台服务器（无服务器去 `/s/new`），并 `a.invalidate()`
  - `a.moduleRail(c *ui.Context)`：`ui.Column` 宽 `railWidth`、`Surface` 底、顶部内边距与侧栏一致；每项用 `ui.Button(c, "").Column().Center().Label("切换到" + label)`，内容为图标 + 10px 文字；选中项底色 `SurfacePressed`、图标与文字 `Accent`，未选中 `TextMuted`；点击即 `switchModule`
- `pages.go`：`View` 改为 `Row[ moduleRail | sidebar | 内容区 ]`，并在构建前调用 `a.rememberModulePath()`
- `sidebar.go`：`sidebar` 暂保持现内容（下一步再分模块），仅确认在 rail 右侧渲染正常
- 验证：`go test ./ui/shell`（既有用例应全绿）；临时截图自检 rail 两态后删除临时测试

## 步骤 2：侧栏分模块

文件：`ui/shell/sidebar.go`、`ui/shell/rail.go`（或 sidebar.go 内）

- `sidebar(c)` 改为按 `a.currentModule()` 分派：`projectSidebar` / `serverSidebar`，两者共用同一列外壳（宽 `sidebarWidth`、`Surface` 底、`Padding(12)`、`Gap(10)`）
- `projectSidebar`：现内容平移——搜索框（`a.query`，「搜索项目」）+ `Sidebar`（分组、`!` 标记）+ 底部 `[添加项目]`
- `serverSidebar`：
  - 搜索框：`a.serverQuery`，占位符「搜索服务器」；匹配名称与 IP，大小写不敏感
  - 列表：`Sidebar`，「服务器」分区内列出全部服务器（`SidebarItem(serverRoute(id), nil, name)`），选中态沿用 `sidebarSelection`
  - 空态：库中没有服务器时显示「还没有服务器，点下方新建」；搜索无结果时显示「没有匹配的服务器」
  - 底部：`[＋ 新建服务器]`（主按钮）→ `router.Push(serverNewRoute)`
- `sidebarServers` 移除「＋ 新建服务器」列表项（与底部主按钮重复），函数随之下线或并入 `serverSidebar`
- 验证：`go test ./ui/shell`；截图自检两个模块侧栏

## 步骤 3：测试跟随与新增

文件：`ui/shell/serverpage_test.go`、`ui/shell/shell_test.go`、新增 `ui/shell/rail_test.go`

- 既有跟随：`TestSidebarShowsServers` 改为先点「切换到服务器」，再断言列表与点入
- 新增（`rail_test.go`）：
  - 图标栏渲染两项与选中态（`Label` 定位）
  - 默认落在项目模块（启动路由是项目页）+ 切到服务器模块落在第一台服务器页
  - 无服务器时切到服务器模块落在 `/s/new`
  - 切走再切回：项目 → 服务器 → 项目，回到切走前所在项目路径；服务器 → 项目 → 服务器同理
  - 服务器侧栏搜索：按名称、按 IP 过滤；无结果显示占位
  - 服务器侧栏底部「＋ 新建服务器」跳 `/s/new`
- 验证：`go test ./ui/shell`

## 步骤 4：收尾

- 全量搜索旧断言（侧栏「服务器」分区、`＋ 新建服务器` 列表项）确认全部跟随
- `go vet ./...`、`go test ./...`、`go test -race ./ui/shell`、`CGO_ENABLED=0 GOOS=linux/windows go build ./...`
- 渲染自检（亮 / 暗色、两模块、空态），提交并请用户按设计 §8 目视验收

## 风险与回退

- rail 项用 `ui.Button` 空标签 + Children 实现（`styleFn` 不导出，无法自定义悬停样式）：选中态用显式底色，未选中沿用按钮自身的悬停；若视觉不合适，退回 `ui.ButtonBase` + 自绘底色（放弃悬停反馈）
- 内联 SVG 若解析不了 `stroke` / 圆角矩形，图标退回纯填充路径（同尺寸重画）
- 模块切换用 `Replace` 不进历史，避免 Back 在模块间跳跃；若用户希望 Back 能回到上一个模块，改为 `Push`
- 边栏宽度 240 不变、rail 新增 56：窗口较窄时内容区被压缩，验收时确认服务器页签两栏仍可用