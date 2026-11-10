# Portal 快捷键自定义设置 —— 设计

- 日期：2026-10-14
- 状态：待确认（未实现）
- 相关：[设置窗口](2026-10-12-portal-open-apps-design.md)、[模块图标栏](2026-10-10-portal-nav-module-rail-design.md)

## 1. 目标与范围

把项目里写死的快捷键改为**用户可在设置里自定义**：设置窗口新增「快捷键」分类，
按分组列出全部动作，每个动作可**录制**新键位、可**重置**为默认，改动落盘并在
按钮 / 右键菜单 / 页签行的快捷键提示上立即生效。

范围与取舍（本次自定的默认，可再调）：

- **可改**：全部动作键（26 个，见 §4），含页签切换 ⌘1–⌘6、打开设置 ⌘,、打开账号 ⌘⇧A。
- **不可改**：`Esc`（「取消 / 关闭 / 退出编辑」语义，且与弹层、编辑态绑定）、
  窗口级系统键（⌘Q 退出、⌘W 关闭、⌘H 隐藏、⌘M 最小化）——它们不属于应用快捷键。
- **不做**：多键序列（如 ⌘K ⌘S）、为不同页面绑不同键位、导入导出键位表。

## 2. 现状

- 注册点分散在 8 处：`appShortcuts` / `pageShortcuts` / `projectShortcuts` /
  `taskShortcuts` / `gitShortcuts` / `docShortcuts` / `serverTabShortcuts`
  （`shortcuts.go`）、`accountShortcuts`（`accountpage.go`）、`libShortcuts`（`accountlib.go`），
  全部写成 `c.Shortcut(ui.Cmd, ui.KeyN)` 这样的字面量。
- 提示展示位 4 类：
  1. 按钮文案里写死：`"运行 ⌘R"`、`"＋ 新建任务 ⌘N"`、`"保存 ⌘S"` 等 17 处；
  2. 页签行右侧：`shortcutHint(tab)` 返回 `"⌘F 搜索"` / `"⌘E 编辑 / 预览"`；
  3. 右键菜单：已经结构化，`m.Item("打开域名").Shortcut(ui.Cmd|ui.Shift, ui.KeyO)`
     由框架渲染键位（项目页 6 项、账号页 7 项）；
  4. 文档注释（不参与运行）。
- 结论：注册与提示都要收敛到一张**动作注册表**上，注册与提示同一来源。

## 3. 数据模型

`store.Settings` 新增（只存与默认不同的项，空表示全用默认）：

```go
// Shortcuts 是用户自定义的快捷键绑定：动作 ID → 绑定文本（见 §5）。
Shortcuts map[string]string `json:"shortcuts,omitempty"`
```

`Store` 提供两个方法（`Settings()` 返回结构体副本、map 会被共享，所以不直接暴露它）：

```go
// ShortcutOf 返回该动作的自定义绑定文本；没有自定义时返回空串。
// SetShortcut 写入自定义绑定；binding 为空表示恢复默认（删除该项）。
```

写入后与其它设置一样随 `Save()` 落盘（`portal.json` 的 `settings.shortcuts`）。

## 4. 动作注册表（`ui/shell/keymap.go`）

```go
// shortcutAction 是一个可自定义的快捷键动作。
type shortcutAction struct {
	id    string       // 动作标识（持久化键）
	group string       // 设置页里的分组
	label string       // 动作名（设置页与冲突提示）
	mods  ui.Modifiers // 默认修饰键
	key   ui.Key       // 默认主键
}
```

动作清单（分组即设置页里的小节，顺序同下表）：

| 分组 | 动作 ID | 动作名 | 默认 |
| --- | --- | --- | --- |
| 全局 | `app.settings` | 打开设置 | ⌘, |
| 全局 | `app.accounts` | 打开账号管理 | ⌘⇧A |
| 导航 | `nav.tab1`…`nav.tab6` | 切换到「概览 / 任务 / Git / 文档 / 服务器 / 账号」页签 | ⌘1…⌘6 |
| 项目 | `project.pin` | 置顶 / 取消置顶 | ⌘P |
| 项目 | `project.copyPath` | 复制路径 | ⌘⇧C |
| 项目 | `project.finder` | 在访达中显示 | ⌘⇧F |
| 项目 | `project.terminal` | 在终端中打开 | ⌘⇧T |
| 项目 | `project.editor` | 用编辑器打开 | ⌘⇧E |
| 项目 | `project.remove` | 从清单中移除 | ⌘⌫ |
| 任务页 | `task.new` | 新建任务 | ⌘N |
| 任务页 | `task.edit` | 编辑任务 | ⌘E |
| 任务页 | `task.run` | 运行 / 停止任务 | ⌘R |
| 任务页 | `task.clear` | 清空任务输出 | ⌘K |
| Git 页 | `git.search` | 搜索提交 | ⌘F |
| Git 页 | `git.refresh` | 刷新提交 | ⌘R |
| 文档页 | `doc.toggle` | 编辑 / 预览切换 | ⌘E |
| 文档页 | `doc.reload` | 重新加载文档 | ⌘R |
| 服务器页 | `server.run` | 运行 / 停止远端命令 | ⌘R |
| 服务器页 | `server.deploy` | 一键部署 / 停止部署 | ⌘D |
| 账号 | `account.new` | 新建账号 | ⌘N |
| 账号 | `account.edit` | 编辑账号 | ⌘E |
| 账号 | `account.duplicate` | 复制为新账号 | ⌘D |
| 账号 | `account.save` | 保存账号 | ⌘S |
| 账号 | `account.pin` | 置顶 / 取消置顶 | ⌘P |
| 账号 | `account.openURL` | 打开域名 | ⌘⇧O |
| 账号 | `account.copyURL` | 复制域名 | ⌘⇧C |
| 账号 | `account.remove` | 删除账号 | ⌘⌫ |

说明：

- 「账号」组同时服务**账号页签**（项目详情内）与**账号管理模块**——两者是同一动作的不同入口，
  因此共用动作 ID（自定义一次，两处都变）；`account.new/edit/save` 即原 `accountpage.go`
  与 `accountlib.go` 的同名键。
- 「项目」组的 6 个键同时服务项目项的右键菜单与项目模块的全局快捷键，同一来源。
- 同一默认键位在**不同页**可重复（如 ⌘R 在任务 / Git / 文档 / 服务器页各一个），
  注册只在当前页发生，不冲突；冲突检测只在**同一页分组内**做（见 §7）。

## 5. 键位文本

持久化格式（`portal.json` 里可读）：修饰键按固定顺序 `cmd+alt+ctrl+shift` 用 `+` 连接，
再接主键名，例如 `cmd+shift+c`、`cmd+comma`、`cmd+backspace`。

- 主键名表：字母 `a`–`z`（显示 `A`–`Z`）、数字 `0`–`9`、符号
  `comma` `,` / `period` `.` / `slash` `/` / `semicolon` `;` / `quote` `'` /
  `bracketleft` `[` / `bracketright` `]` / `backslash` `\` / `backquote` `` ` `` /
  `minus` `-` / `equal` `=`，以及功能键 `enter` `↩` / `escape` `Esc` / `space` `空格` /
  `tab` `⇥` / `backspace` `⌫` / `delete` `⌦` / `left` `←` / `right` `→` / `up` `↑` /
  `down` `↓` / `home` `↖` / `end` `↘` / `pageup` `⇞` / `pagedown` `⇟` / `f1`–`f12`。
  表外的键（未知键、修饰键本身）不可录制。
- 显示格式：修饰键前缀 `⌘⌥⌃⇧`（按固定顺序）+ 主键显示名，如 `⌘⇧C`、`⌘,`、`⌘⌫`。

三段代码：`formatBinding` / `parseBinding`（解析失败返回 false）/ `bindingLabel`。

## 6. 生效键位与注册

```go
// keymap 返回生效键位表：注册表默认值叠加 store 里的自定义项（惰性缓存，
// SetShortcut 后失效重算，避免每帧重算 map）。
func (a *App) keymap() map[string]keyBinding

// binding 返回某动作当前生效的键位；未知动作返回 false。
func (a *App) binding(id string) (ui.Modifiers, ui.Key, bool)

// shortcut 是注册点唯一入口：a.shortcut(c, actTaskNew)。录制期间一律返回 false
// （见 §7），避免录到已有键位时旧动作被触发。
func (a *App) shortcut(c *ui.Context, id string) bool

// withKey 生成按钮文案里的键位后缀：「运行 ⌘R」；恢复默认后与改动前的文案一致。
func (a *App) withKey(id, text string) string
```

改造后：

- 8 处注册点全部改为 `if a.shortcut(c, actTaskNew) { … }`（动作常量集中在 `keymap.go`）。
- 17 处按钮文案改为 `ui.Button(c, a.withKey(actServerRun, "运行"))`。
- `shortcutHint(tab)` 改为 `a.hint(tab)`，键位由注册表生成
  （Git 页 `⌘F 搜索`、文档页 `⌘E 编辑 / 预览`，自定义后自动跟随）。
- 右键菜单的 `.Shortcut(...)` 改为 `.Shortcut(a.binding(id))`（新增小助手：
  `func (a *App) menuShortcut(id string) (ui.Modifiers, ui.Key)`）。
- `settingsView` 的 Esc 关窗注册加 `a.shortcutRecord == ""` 前置条件（录制时 Esc 归录制用）。

## 7. 录制交互与校验

**交互（macOS 系统设置的做法）**：设置页「快捷键」分类里每行是
`动作名 | 键位按钮 | 重置`。点键位按钮进入录制：按钮文案变「按下组合键…」，
聚焦到该按钮并用 `HandleInput` 捕获下一个按键：

- 按下合法键 → 落盘、退出录制、该行显示新键位、相关提示同步更新（下一帧起）。
- 按 `Esc` → 取消录制、不改动。
- 点别处 → 也取消（下次构建时若焦点已离开，清掉录制态）。

**合法性**（录制时逐条校验，不合法就保持录制并提示原因）：

1. 主键必须在 §5 的键表里（修饰键本身、未知键忽略，继续等）。
2. 至少一个修饰键，且修饰键里**必须含 ⌘ / ⌥ / ⌃ 之一**（不允许「只有 ⇧」与「无修饰键」，
   避免与输入冲突）。
3. 不在系统保留键位：`cmd+q` / `cmd+w` / `cmd+h` / `cmd+m`（提示「系统已占用」）。
4. **同组冲突**：与该组内其它动作的当前键位相同 → 拒绝并提示「与『<动作名>』冲突」。
   跨组不判冲突（不同页可共用键位，见 §4）。
5. 与默认值相同 → 视为恢复默认（清掉自定义项，不报冲突）。

**重置**：每行在有自定义项时显示「重置」（清该项）；分类顶部在有任意自定义时显示
「全部恢复默认」。

**录制期间抑制快捷键**：`a.shortcut()` 在 `a.shortcutRecord != ""` 时恒返回 false，
因此录 `⌘N` 时不会真的新建任务；`appShortcuts` / 页内快捷键 / 页签切换都走它，一并处生效。

## 8. 设置页界面（新分类「快捷键」）

- 左侧分类列表新增第 5 项「快捷键」（静态图标 `icons/keyboard.svg`）。
- 右侧：分类名 + 说明（「改动即时生效，提示会自动跟随；Esc 为取消语义，不参与自定义。」）
  + 「全部恢复默认」按钮（有自定义时）+ 按 §4 的 7 个分组各一个小节，
  每行 = 动作名（固定宽）+ 键位按钮 + 重置按钮。
- 提示走设置窗口自己的通道 `notifyInSettings`（与导出 / 备份一致）。
- 复用现有「分类 → 小节（`settingsSection{subs}`）」结构与 `openSettingsSection` 测试助手。

## 9. 测试计划

- `store`：`ShortcutOf` / `SetShortcut`（含空值恢复默认）、落盘与重载后仍在、JSON 字段名。
- `ui/shell`（键位编解码，纯函数）：`formatBinding` / `parseBinding` 往返、
  非法串（缺主键、未知名、重复修饰键）、`bindingLabel` 的符号与修饰键顺序。
- `ui/shell`（注册与提示）：默认下 `a.binding` 与现状一致；自定义后
  `withKey` 文案变化、`hint` 变化、菜单项键位变化。
- `ui/shell`（行为）：把 `task.new` 自定义为 ⌘⇧N 后——原 ⌘N 不再新建、⌘⇧N 生效；
  同一页分组内冲突被拒绝（提示含冲突动作名）且落盘不变；
  保留键（⌘Q）被拒绝；只有 ⇧ 的组合被拒绝；Esc 录制中取消不改动；
  重置后回到默认键位与默认文案；「全部恢复默认」清空自定义。
- `ui/shell`（设置页）：分类里 26 行都在、键位按钮显示当前键位、自定义项才显示「重置」。
- 全量：gofmt / vet / 全量测试 / `-race` / 三平台交叉编译 / 渲染抽查设置页快捷键分类。

## 10. 风险与取舍

- **提示文案要全覆盖**：自定义后若漏改某处提示，会出现「按钮写着 ⌘N、实际是 ⌘⇧N」的错位。
  实现时以「`⌘` 字面量在 `ui/shell` 里只剩 §5 的符号表与键位表」为验收标准
  （`grep "⌘"` 只应命中 `keymap.go` 与测试）。
- **录制焦点**：`HandleInput` 只在元素有键盘焦点时收到按键；实现时点击即 `Focus()`，
  并按既有教训给录制按钮加稳定 `Key`（避免条件渲染后点击命中上一帧元素）。
- **不做跨组冲突检测**：不同页共用键位是本项目既有事实（⌘R 出现在 4 个页），
  强行全局唯一会逼用户改掉多个键位。取舍：只保证「同页同组唯一」。
- **键位表有限**：不收录全部键（如小键盘、多媒体键），录到表外键继续等待并提示。

## 11. 实现记录（已落地）

- 与 §4/§5/§6 一致：`ui/shell/keymap.go` 集中动作注册表、键位编解码与生效键位；
  8 处注册点全部改走 `a.shortcut(c, id)`，17 处按钮文案改 `a.withKey(id, 文案)`，
  页签行提示改 `a.hint(tab)`，13 个右键菜单项改 `.Shortcut(a.menuShortcut(id))`。
  验收达成：`grep "⌘" ui/shell/*.go`（非测试）只剩 `keymap.go` 的符号表；
  其余文件里残留的 ⌘ 都是注释，已改成「见 keymap.go」的说法，避免键位改了注释过期。
- 一处修正：页签动作名用 `tabLabels`（界面名）而不是 `tabNames`（路由名），
  否则设置页里会写成「切换到 overview 页签」。
- 两处与设计的偏离：
  1. 录制不因「点击别处」结束（要挂全局点击监听，代价大于收益），改为三条明确出口——
     按 `Esc` 取消、切到别的设置分类或关窗口时自动结束、点另一行的键位按钮则改录那一行。
  2. 「快捷键」分类有 8 个分组，用 `settingsSection` 的 `subs` 承载（组名即小节名），
     分类标题右侧新增可选 `action` 槽位放「全部恢复默认」与录制中的醒目提示。
- 测试：`store/shortcuts_test.go`（写入 / 重载 / 恢复默认）、
  `ui/shell/keymap_test.go`（编解码与非法串、录制五条校验规则、自定义后旧键失效新键生效、
  录制期间抑制全部快捷键、设置页录制 / 取消 / 冲突 / 重置 / 全部恢复默认）。
  这一分类在默认窗口里装不下，用例用 1500 高的视口驱动——被滚动区裁掉的元素点不到（既有教训）。
- 验证：gofmt / `go vet` / 全量测试 / `-race`（ui/shell、store）/ 三平台交叉编译通过；
  渲染抽查设置窗口「快捷键」分类，确认分组标题、键位按钮与「全部恢复默认」的排布。
