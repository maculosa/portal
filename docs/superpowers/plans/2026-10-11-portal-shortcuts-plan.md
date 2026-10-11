# Portal 全页快捷键体系 实现计划

依据：[2026-10-11-portal-shortcuts-design.md](../specs/2026-10-11-portal-shortcuts-design.md)

## 约定

- 沿用账号页既有模式：**每帧无条件注册、只对动作设条件**（`c.Shortcut` 的命中结果先取出，再判断）
- 快捷键注册集中在新的 `ui/shell/shortcuts.go`：页签 ⌘1–6、任务页、Git 页、文档页、服务器页各一函数；账号页沿用 `accountShortcuts`
- 提示文案由 `shortcutHint(tab)` 单一来源派生（键位与文案不漂移）
- 每步跑 `go test ./ui/shell`；测试用 `tt.Key(ui.Cmd, ui.KeyX)` 注入

## 步骤 1：页签切换 + 提示骨架（§1 §3 §4）

文件：`ui/shell/shortcuts.go`（新）、`ui/shell/pages.go`、`ui/shell/shell_test.go`

- `pageShortcuts(c, p, tab)`：`ui.Key1…Key6` 数组 + `tabNames` 下标，命中且不同于当前页签时 `router.Push`
- `tabBar` 改 `Row[Tabs, Spacer, 提示]`；`shortcutHint(tab)` 按设计表返回文案（概览空串不显示）
- `projectPage` 调 `pageShortcuts`
- 测试：⌘2 到任务、⌘6 到账号、当前页签再按为空操作；任务页提示文案在场
- 验证：`go test ./ui/shell`

## 步骤 2：任务页（§1 §2）

文件：`ui/shell/shortcuts.go`、`ui/shell/taskpage.go`、`ui/shell/taskpage_test.go`

- `taskShortcuts(c, p, s)`：⌘N 新建 / ⌘E 编辑 / ⌘R 运行·停止 / ⌘K 清空 / Esc 取消编辑；编辑态忽略前四者
- `taskPage` 接入
- 测试：⌘N 进新建、⌘E 进编辑、Esc 退出、⌘R 运行（fakeRunner 输出断言）、⌘K 清空、编辑态 ⌘N 被忽略
- 验证：`go test ./ui/shell`

## 步骤 3：Git 页（§1 §2）

文件：`ui/shell/shortcuts.go`、`ui/shell/gitpage.go`、`ui/shell/git_test.go`

- `gitToolbar` 返回搜索输入框元素；`gitPage` 在工具栏后调 `gitShortcuts(c, id, s, search)`
- `gitShortcuts`：⌘R 刷新、⌘F `search.Focus()`
- 测试：⌘R 触发重载（fakeGit 计数）、⌘F 后 `tt.Focused("搜索提交")`
- 验证：`go test ./ui/shell -run TestGit`

## 步骤 4：文档页（§1 §2）

文件：`ui/shell/shortcuts.go`、`ui/shell/docpage.go`、`ui/shell/docpage_test.go`

- `docShortcuts(c, id, s)`：⌘E 切换编辑 / 预览、⌘R `askReloadDocs`
- 测试：⌘E 两态往复、⌘R 在脏时仍走确认（注入 confirm）
- 验证：`go test ./ui/shell -run TestDocPage`

## 步骤 5：服务器页（§1 §2）

文件：`ui/shell/shortcuts.go`、`ui/shell/servertab.go`、`ui/shell/servertab_test.go`

- `serverTabShortcuts(c, p, s)`：无按键时直接返回（注册已无条件完成）；⌘R 运行 / 停止（cmd 非空）、⌘D 一键部署 / 停止部署（有选中引用时）
- 测试：⌘R 运行（fakeRemote 断言）、⌘D 部署（fakeSync 断言）
- 验证：`go test ./ui/shell -run TestServerTab`

## 步骤 6：账号页提示迁移（§4）

文件：`ui/shell/accountpage.go`、`ui/shell/accountpage_test.go`

- 左列底部两行快捷键提示移除；`shortcutHint` 的账号文案承接（页签行显示）
- 测试：`HasText("⌘N 新建 · ⌘E 编辑")` 等断言保持（文案不变、位置变化，断言仍成立）；确认左列不再有第二行提示
- 验证：`go test ./ui/shell -run TestAccount`

## 步骤 7：收尾

- `go vet ./...`、`go test ./...`、`go test -race ./ui/shell`、交叉编译
- headless 导图抽查：任务页（页签行右侧提示）、Git 页、账号页（左列更紧凑）
- 提交并汇报

## 风险

- `ui.Tabs` 放进 `Row` 的宽度行为：若 Tabs 占满整行会挤压提示，改为 `Tabs` 外包 `Shrink(0)` 或提示前置 `Spacer`（实现时按渲染结果定）
- `Focus()` 在构建帧内调用，下一帧生效；测试里 `tt.Key` 后需再 `settle`（Tester 自动处理）
- ⌘R / ⌘E 在输入框内按下：⌘+字母不产生输入文本，安全；弹窗打开时框架的 `insideModal` 已拦截
- 页签行提示在最小窗口宽度（960）下需容纳 6 个页签 + 提示：文案已控制在 20–30 字符