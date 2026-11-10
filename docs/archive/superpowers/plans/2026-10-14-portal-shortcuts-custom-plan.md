# Portal 快捷键自定义设置 —— 实现计划

- 日期：2026-10-14
- 设计：[2026-10-14-portal-shortcuts-custom-design.md](../specs/2026-10-14-portal-shortcuts-custom-design.md)
- 约定：每步 `gofmt -w` + `go build ./... && go test ./...` 通过后小步提交（中文提交信息）；
  界面与注释用中文；不动 `core`，不改既有键位的默认值。

## 步骤 1：store 支持键位覆盖

文件：`store/model.go`、`store/store.go`、`store/store_test.go`

- `Settings` 加 `Shortcuts map[string]string`（`json:"shortcuts,omitempty"`）
- `Store.ShortcutOf(id) string`：无自定义返回空串（写入前先惰性建 map）
- `Store.SetShortcut(id, binding string)`：binding 为空删除该项（恢复默认）；
  删除后 map 空时置 nil，保持 `portal.json` 干净
- 测试：写入 / 读取 / 空值恢复默认 / `Save` 后重载仍在 / 键名是 `shortcuts`

## 步骤 2：动作注册表与键位编解码（`ui/shell/keymap.go`）

- `shortcutAction{id, group, label, mods, key}` + `shortcutActions()`（§4 的 27 项，按序）
- 动作 ID 常量（`actTaskNew` 等）与分组常量（`groupGlobal` 等），供注册点与设置页引用
- 键表 `keyNames map[ui.Key]keyName{token, label}`（§5 列出的键；表外用零值表示不可录制）
- `formatBinding` / `parseBinding` / `bindingLabel`（纯函数，便于单测）
- `keyBinding{mods, key}`、`a.keymap()`（默认叠加 store 覆盖，惰性缓存 +
  `a.invalidateKeymap()` 在 `SetShortcut` 后调用）、`a.binding(id)`、`a.menuShortcut(id)`
- `a.shortcut(c, id)`（录制期间恒 false）、`a.withKey(id, text)`、`a.hint(tab)`
- 测试：编解码往返 / 非法串 / 展示符号与修饰键顺序 / 默认绑定与现状一致 /
  覆盖后 `binding`、`withKey` 变化

## 步骤 3：注册点与提示改造（8 处注册 + 17 处文案 + 菜单 13 项）

文件：`ui/shell/shortcuts.go`、`taskpage.go`、`gitpage.go`、`docpage.go`、`servertab.go`、
`accountpage.go`、`accountlib.go`、`sidebar.go`、`pages.go`（Esc 关窗条件）、`shell.go`（新字段）

- 每个 `c.Shortcut(...)` 改为 `a.shortcut(c, actXxx)`；多键判定的 `switch` 结构保持不变
- 按钮文案改 `a.withKey(actXxx, "运行")` 等；页签行提示改 `a.hint(tab)`
- 右键菜单 `.Shortcut(ui.Cmd|ui.Shift, ui.KeyO)` 全改 `a.menuShortcut(actAccountOpenURL)`
- `App` 新增字段：`shortcutRecord string`（正在录制的动作 ID）、
  `keymapCache map[string]keyBinding`
- 验收：`grep -n "⌘" ui/shell/*.go`（非测试）只命中 `keymap.go` 的符号表与注释
- 测试：既有快捷键用例应全部保持通过（默认键位不变）；新增「自定义后旧键失效、
  新键生效」的行为用例

## 步骤 4：设置页「快捷键」分类

文件：`ui/shell/shortcutsview.go`（新）、`ui/shell/settingspage.go`、
`ui/shell/icons/keyboard.svg`（新）、`ui/shell/icons.go`

- 分类表新增 `{id: "keys", label: "快捷键", icon: keyboardIcon}`（放在「关于 Portal」之前）
- 右侧内容：说明 + 「全部恢复默认」（有自定义时）+ 每个分组一个小节，
  每行 `动作名（固定宽）| 键位按钮 | 重置`（有自定义才显示）
- 键位按钮：点击 → `a.shortcutRecord = id` + `btn.Focus()`；录制中显示「按下组合键…」；
  用 `.HandleInput` 捕获按键（`InputKeyDown`），走 §7 的五条校验；
  合法 → `SetShortcut` + 提示；非法 → 保留录制并提示原因；Esc → 取消
- 提示统一走 `a.notifyInSettings`；自定义项的「重置」走中性色（不是危险动作）
- 测试：26 行都在 / 显示当前键位 / 录制成功与失败各例 / Esc 取消 / 重置 /
  全部恢复默认 / 录制期间不触发旧快捷键

## 步骤 5：全量验证与文档回写

- `gofmt -l` / `go vet ./...` / `go test ./...` / `go test -race ./ui/shell ./store` /
  三平台交叉编译（linux、windows、darwin）
- 渲染抽查：设置窗口 900×600 的「快捷键」分类（默认态 + 某动作自定义后的态）
- 文档回写：本设计文档补「实现记录」（含取舍落实与遗留），
  并在 `2026-10-12-portal-open-apps-design.md` 的分类清单里加上「快捷键」分类

## 实现记录（实现后回填）

- 五步都按计划落地。新增文件：`ui/shell/keymap.go`（动作注册表 / 键位编解码 / 生效键位 /
  录制校验）、`ui/shell/shortcutsview.go`（设置页的快捷键分类与录制）、
  `ui/shell/icons/keyboard.svg`；`store/model.go` 的 `Settings.Shortcuts` 与
  `Store.ShortcutOf` / `SetShortcut`；`App` 新增 `shortcutRecord` 与 `keymapCache`。
- 步骤 3 的验收标准达成（`grep "⌘"` 只命中 keymap.go 与测试）；其余文件里残留的 ⌘ 是注释，
  已改为「键位见 keymap.go」的说法，避免默认键位改了以后注释过期。
- 一处实现细节与设计不同：录制结束的三条出口是 Esc、切到别的设置分类 / 关窗口
  （以及点另一行的键位按钮改录那一行），不做「点击别处取消」——需要全局点击监听。
- 顺带修正：页签动作名用 `tabLabels`（界面名）而不是 `tabNames`（路由名）。
- 验证：gofmt / `go vet` / 全量测试 / `-race`（ui/shell、store）/ 三平台交叉编译通过；
  渲染抽查设置窗口 900×600 的「快捷键」分类。
