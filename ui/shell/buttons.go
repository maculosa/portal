// 文件：buttons.go
// 功能：统一的按钮工厂。所有按钮通过这里生成，负责「Lucide 图标 + 文字 + 快捷键 + 气泡提示」
//       的一致形态；紧凑区域（工具栏、动作条）用纯图标形态，名称与快捷键交给气泡。
// 作者：Portal
// 日期：2026-11-08

package shell

import (
	"github.com/egoist/mygo/ui"

	"portal/internal/platform"
	"portal/internal/ui/design"
)

// buttonSpec 描述一个「图标 + 文字」按钮。
type buttonSpec struct {
	icon    *ui.SVG // 左侧图标，必填
	action  string  // 快捷键动作 ID，空字符串表示该按钮没有快捷键
	text    string  // 可见文字（不含快捷键）
	label   string  // 无障碍名，空时用 text；可见文字与读屏名不同时才需要
	meaning string  // 气泡里的含义说明，空时用 text
	primary bool    // 是否主色按钮
}

// actionIcons 是动作 ID 到图标的唯一映射表。
//
// 运行 / 停止、编辑 / 预览这类会随状态换图的动作只登记空闲态图标，
// 调用点在运行态直接传 stopIcon / eyeIcon。未知动作统一兜底为帮助图标。
var actionIcons = map[string]*ui.SVG{
	actAppSettings: gearIcon,
	actAppAccounts: personIcon,
	actAppPalette:  searchIcon,
	actAppSearch:   searchIcon,

	actNavTab1: folderIcon,
	actNavTab2: listChecksIcon,
	actNavTab3: branchIcon,
	actNavTab4: fileTextIcon,
	actNavTab5: serverIcon,
	actNavTab6: personIcon,

	actProjectPin:      pinIcon,
	actProjectCopyPath: copyIcon,
	actProjectFinder:   folderOpenIcon,
	actProjectTerminal: terminalIcon,
	actProjectEditor:   editIcon,
	actProjectRemove:   trashIcon,

	actTaskNew:   plusIcon,
	actTaskEdit:  editIcon,
	actTaskRun:   playIcon,
	actTaskClear: eraserIcon,

	actGitSearch:  searchIcon,
	actGitRefresh: refreshIcon,

	actDocToggle: editIcon,
	actDocReload: refreshIcon,

	actServerRun:      playIcon,
	actServerDeploy:   rocketIcon,
	actServerNew:      plusIcon,
	actServerSave:     saveIcon,
	actServerTerminal: terminalIcon,
	actServerTest:     plugIcon,
	actServerPin:      pinIcon,
	actServerRemove:   trashIcon,

	actAccountNew:       plusIcon,
	actAccountEdit:      editIcon,
	actAccountDuplicate: copyIcon,
	actAccountSave:      saveIcon,
	actAccountPin:       pinIcon,
	actAccountOpenURL:   externalIcon,
	actAccountCopyURL:   copyIcon,
	actAccountRemove:    trashIcon,
}

// actionIcon 返回动作 ID 对应的图标；未登记时返回帮助图标，避免调用点出现空图标。
//
// 参数：
//   - id：动作 ID。
//
// 返回该动作的图标资源。
func actionIcon(id string) *ui.SVG {
	if ic := actionIcons[id]; ic != nil {
		return ic
	}
	return helpIcon
}

// buttonTip 生成按钮气泡文案：含义 + 当前生效的快捷键（如「运行任务 · ⌘R」）。
//
// 参数：
//   - action：动作 ID，空字符串表示没有快捷键；
//   - meaning：动作含义，为空时退回动作注册表里的名称。
//
// 返回可直接交给 Element.Tooltip 的文案；动作未知时只返回含义。
func (a *App) buttonTip(action, meaning string) string {
	if meaning == "" {
		if act, ok := shortcutActionOf(action); ok {
			meaning = act.label
		}
	}
	if action == "" {
		return meaning
	}
	mods, key, ok := a.binding(action)
	if !ok {
		return meaning
	}
	if meaning == "" {
		return bindingLabel(mods, key)
	}
	return meaning + " · " + bindingLabel(mods, key)
}

// iconButton 构建「图标 + 文字 + 快捷键 + 气泡」按钮，用于表单、弹窗、空态、
// 卡片、侧栏底部等宽松区域。
//
// 参数：
//   - c：当前帧上下文；
//   - s：按钮描述，icon 必填。
//
// 返回值可直接链式调用 .Disabled / .Clicked；无障碍名固定为 s.text（不含快捷键），
// 因此测试与读屏都按纯动作名定位。
func (a *App) iconButton(c *ui.Context, s buttonSpec) *ui.Element {
	b := ui.Button(c, "")
	if s.primary {
		b = ui.PrimaryButton(c, "")
	}
	b.Label(s.name()).Gap(design.SpaceXXS)
	if tip := a.buttonTip(s.action, s.meaningOrText()); tip != "" {
		b.Tooltip(tip)
	}
	b.Children(func() {
		ui.Icon(c, s.icon).FontSize(design.IconInline).Shrink(0)
		ui.Text(c, a.withKey(s.action, s.text)).SingleLine()
	})
	return b
}

// iconOnlyButton 构建纯图标按钮，用于页内工具栏、动作条等紧凑区域：
// 按钮上只有图标，含义与快捷键全部放在气泡里。
//
// 参数：
//   - c：当前帧上下文；
//   - ic：按钮图标；
//   - action：快捷键动作 ID，空字符串表示没有快捷键；
//   - label：无障碍名（读屏与测试定位用，保持纯动作名）；
//   - meaning：气泡里的含义说明，空时用 label。
//
// 返回值是按钮本身，调用方继续链式 .Disabled / .Clicked。不再额外包一层容器：
// 容器若与按钮并列，会空占父行的一个间距位，把按钮间距撑成两倍。
// 禁用态的按钮由框架决定不显示自身气泡，此时只剩无障碍名。
func (a *App) iconOnlyButton(c *ui.Context, ic *ui.SVG, action, label, meaning string) *ui.Element {
	return a.iconOnlyButtonWith(c, ic, action, label, meaning, false)
}

// primaryIconOnlyButton 与 iconOnlyButton 相同，但用主色样式（工具栏里唯一的主操作）。
//
// 参数与返回值同 iconOnlyButton，额外使用主色底。
func (a *App) primaryIconOnlyButton(c *ui.Context, ic *ui.SVG, action, label, meaning string) *ui.Element {
	return a.iconOnlyButtonWith(c, ic, action, label, meaning, true)
}

// iconOnlyButtonWith 是纯图标按钮的实际构建函数，primary 决定是否用主色样式。
//
// 参数：
//   - c：当前帧上下文；
//   - ic：按钮图标；
//   - action：快捷键动作 ID，空字符串表示没有快捷键；
//   - label：无障碍名；
//   - meaning：气泡说明；
//   - primary：是否主色按钮。
//
// 返回按钮本身，气泡挂在按钮上。
func (a *App) iconOnlyButtonWith(c *ui.Context, ic *ui.SVG, action, label, meaning string,
	primary bool) *ui.Element {
	tip := a.buttonTip(action, meaning)
	if tip == "" {
		tip = label
	}
	b := ui.Button(c, "")
	if primary {
		b = ui.PrimaryButton(c, "")
	}
	b.Label(label).Padding(design.SpaceXS, design.SpaceSM).Radius(design.RadiusMD).Gap(design.SpaceXXS).Tooltip(tip)
	b.Children(func() {
		ui.Icon(c, ic).FontSize(design.IconInline).Shrink(0)
	})
	return b
}

// paletteCategoryIcon 返回命令面板分组对应的图标。
//
// 参数：
//   - category：分组标题（见 paletteGroup* 常量）。
//
// 返回该分组的图标；未知分组用帮助图标兜底。
func paletteCategoryIcon(category string) *ui.SVG {
	switch category {
	case paletteGroupProject:
		return folderIcon
	case paletteGroupServer:
		return serverIcon
	case paletteGroupAccount:
		return personIcon
	case paletteGroupAction:
		return playIcon
	}
	return helpIcon
}

// plainIconButton 构建没有快捷键的「图标 + 文字」按钮，供空态、错误态等
// 拿不到 App 的通用组件使用。
//
// 参数：
//   - c：当前帧上下文；
//   - ic：左侧图标；
//   - text：可见文字，同时是无障碍名；
//   - tip：气泡说明，空时用 text；
//   - primary：是否主色按钮。
//
// 返回可直接链式 .Clicked 的按钮。
func plainIconButton(c *ui.Context, ic *ui.SVG, text, tip string, primary bool) *ui.Element {
	if tip == "" {
		tip = text
	}
	b := ui.Button(c, "")
	if primary {
		b = ui.PrimaryButton(c, "")
	}
	b.Label(text).Gap(design.SpaceXXS).Tooltip(tip)
	b.Children(func() {
		ui.Icon(c, ic).FontSize(design.IconInline).Shrink(0)
		ui.Text(c, text).SingleLine()
	})
	return b
}

// openKindIcon 返回「用某个外部程序打开」动作对应的图标。
//
// 参数：
//   - kind：打开方式（访达 / 终端 / 编辑器 / URL）。
//
// 返回对应图标；未知方式兜底为外部打开图标。
func openKindIcon(kind platform.OpenKind) *ui.SVG {
	switch kind {
	case platform.KindFinder:
		return folderOpenIcon
	case platform.KindTerminal:
		return terminalIcon
	case platform.KindEditor:
		return editIcon
	case platform.KindURL:
		return externalIcon
	}
	return externalIcon
}

// meaningOrText 返回气泡含义：优先用描述里的 meaning，为空时用可见文字。
//
// 返回非空的气泡说明。
func (s buttonSpec) meaningOrText() string {
	if s.meaning != "" {
		return s.meaning
	}
	return s.text
}

// name 返回按钮的无障碍名：优先用 label，为空时用可见文字。
//
// 返回非空的无障碍名。
func (s buttonSpec) name() string {
	if s.label != "" {
		return s.label
	}
	return s.text
}
