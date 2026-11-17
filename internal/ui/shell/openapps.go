package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/platform/dock"
	"cc.banmao.portal/portal/internal/ui/shell/apps"
)

// appChooser 实现 dock.AppChooser：每次打开时读最新设置并经候选表解析，
// 因此设置页的切换立即生效。
type appChooser struct {
	settings func() domain.Settings // 读当前设置（domain.Settings 的方法值）
	apps     *apps.Controller
}

// Terminal 返回当前应使用的终端；未设置时自动取候选表第一项。
func (c appChooser) Terminal() dock.AppChoice {
	return c.apps.Current(c.settings(), dock.AppTerminal)
}

// Editor 返回当前应使用的编辑器；未设置时自动取候选表第一项。
func (c appChooser) Editor() dock.AppChoice {
	return c.apps.Current(c.settings(), dock.AppEditor)
}

// appNames 提取候选的显示名作为选择器选项。
func appNames(list []dock.AppChoice) []string {
	names := make([]string, 0, len(list))
	for _, choice := range list {
		names = append(names, choice.Name)
	}
	return names
}

// kindAppLabel 返回类别的界面用词。
func kindAppLabel(kind dock.AppKind) string {
	if kind == dock.AppEditor {
		return "编辑器"
	}
	return "终端"
}
