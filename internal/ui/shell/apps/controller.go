// 文件：controller.go
// 功能：终端 / 编辑器候选表：启动时探测一次，供默认解析与设置页选择器共用。
// 作者：Portal
// 日期：2026-11-10

package apps

import (
	"slices"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/platform/dock"
)

// Controller 持有应用候选表。候选在启动时探测，会话期间不变。
type Controller struct {
	terms   []dock.AppChoice // 终端候选
	editors []dock.AppChoice // 编辑器候选
}

// NewController 创建控制器。
//
// 参数：
//   - terms：终端候选；
//   - editors：编辑器候选。
//
// 返回：初始化完成的控制器。
func NewController(terms, editors []dock.AppChoice) *Controller {
	return &Controller{terms: terms, editors: editors}
}

// List 返回某类的候选列表。
//
// 参数：
//   - kind：应用类别（终端 / 编辑器）。
//
// 返回：该类别的候选列表。
func (c *Controller) List(settings domain.Settings, kind dock.AppKind) []dock.AppChoice {
	detected, custom, hidden := c.terms, settings.CustomTerminals, settings.HiddenTerminals
	if kind == dock.AppEditor {
		detected, custom, hidden = c.editors, settings.CustomEditors, settings.HiddenEditors
	}
	out := make([]dock.AppChoice, 0, len(detected)+len(custom))
	for _, choice := range detected {
		if !slices.Contains(hidden, choice.ID) {
			out = append(out, choice)
		}
	}
	for _, app := range custom {
		out = append(out, dock.AppChoice{ID: app.ID, Name: app.Name, Custom: &app})
	}
	return out
}

// Current 返回某类当前生效的应用：按设置解析，未设置时取候选表第一项。
//
// 参数：
//   - settings：当前设置；
//   - kind：应用类别（终端 / 编辑器）。
//
// 返回：当前生效的应用。
func (c *Controller) Current(settings domain.Settings, kind dock.AppKind) dock.AppChoice {
	if kind == dock.AppEditor {
		return dock.ResolveApp(settings.Editor, c.List(settings, kind))
	}
	return dock.ResolveApp(settings.Terminal, c.List(settings, kind))
}

// Set 替换候选表（测试注入固定列表时使用）。
//
// 参数：
//   - terms：终端候选；
//   - editors：编辑器候选。
func (c *Controller) Set(terms, editors []dock.AppChoice) {
	c.terms, c.editors = terms, editors
}
