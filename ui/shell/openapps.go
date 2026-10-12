package shell

import (
	"portal/core"
	"portal/store"
)

// appChooser 实现 core.AppChooser：每次打开时读最新设置并经候选表解析，
// 因此设置页的切换立即生效。
type appChooser struct {
	settings func() store.Settings // 读当前设置（store.Settings 的方法值）
	terms    []core.AppChoice      // 终端候选（启动时探测）
	editors  []core.AppChoice      // 编辑器候选
}

// Terminal 返回当前应使用的终端；未设置时自动取候选表第一项。
func (c appChooser) Terminal() core.AppChoice {
	return core.ResolveApp(c.settings().Terminal, c.terms)
}

// Editor 返回当前应使用的编辑器；未设置时自动取候选表第一项。
func (c appChooser) Editor() core.AppChoice {
	return core.ResolveApp(c.settings().Editor, c.editors)
}

// appList 返回某类的候选列表。
func (a *App) appList(kind core.AppKind) []core.AppChoice {
	if kind == core.AppEditor {
		return a.editorApps
	}
	return a.termApps
}

// currentAppChoice 返回某类当前生效的应用（设置页说明行与默认解析共用）。
func (a *App) currentAppChoice(kind core.AppKind) core.AppChoice {
	if kind == core.AppEditor {
		return core.ResolveApp(a.store.Settings().Editor, a.editorApps)
	}
	return core.ResolveApp(a.store.Settings().Terminal, a.termApps)
}

// appNames 提取候选的显示名作为选择器选项。
func appNames(list []core.AppChoice) []string {
	names := make([]string, 0, len(list))
	for _, choice := range list {
		names = append(names, choice.Name)
	}
	return names
}

// kindAppLabel 返回类别的界面用词。
func kindAppLabel(kind core.AppKind) string {
	if kind == core.AppEditor {
		return "编辑器"
	}
	return "终端"
}
