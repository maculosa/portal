// 文件：library.go
// 功能：账号管理页的展示层结构：新建 / 编辑表单、账号详情与关联项目。
// 作者：Portal
// 日期：2026-11-15

package accounts

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/accountstate"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// LibraryPage 构建「账号管理」模块的一页：新建表单、编辑表单或账号详情。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力实现；
//   - id：账号 ID；"new" 表示新建。
func LibraryPage(c *ui.Context, h Host, id string) {
	h.LibraryShortcuts(c, id)
	ctl := h.AccountController()
	lib := ctl.Lib()
	if id == "new" {
		// 草稿为空（或残留着某个已存账号的草稿）时换一份新的，避免把旧内容当成新建；
		// 「复制为新账号」的来源在这里接管成预填草稿。
		if d := lib.Draft; d == nil || ctl.Exists(d.ID) {
			lib.Draft = ctl.TakeDuplicateDraft()
		}
		ui.Scroll(c).Grow(1).Padding(20, 28, 24).Gap(16).Children(func() {
			libraryForm(c, h, false, id)
		})
		return
	}
	acc, ok := h.AccountByID(id)
	if !ok {
		lib.Draft = nil
		Missing(c, h)
		return
	}
	if d := lib.Draft; d != nil && d.ID != acc.ID {
		lib.Draft = nil // 切到别的账号：丢弃过期草稿
	}
	ui.Scroll(c).Grow(1).Padding(20, 28, 24).Gap(16).Children(func() {
		header(c, h, *acc)
		if lib.Draft != nil {
			libraryForm(c, h, true, id)
			return
		}
		libraryDetail(c, h, *acc)
	})
}

// Missing 构建「账号不存在」页，用于路由指向已删除的账号。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力实现。
func Missing(c *ui.Context, h Host) {
	ui.Column(c).Grow(1).Center().Gap(12).Children(func() {
		ui.Text(c, "账号不存在或已被删除").FontSize(18).Bold()
		if h.AccountButton(c, Button{
			Icon: arrowLeftIcon, Text: "返回账号管理", Meaning: "回到账号管理列表",
		}).Clicked() {
			h.ShowLibrary()
		}
	})
}

// header 构建账号模块的标题行：账号名与 ⋯ 溢出菜单。
// 删除账号是该模块唯一的破坏性动作，固定放在 ⋯ 里的最后一段。
//
// 参数：
//   - c：当前帧上下文；
//   - h：宿主能力；
//   - acc：当前账号。
func header(c *ui.Context, h Host, acc domain.Account) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
		ui.Text(c, acc.Name).FontSize(20).Bold().SingleLine().Grow(1)
		h.AccountOverflowMenu(c, "更多账号操作", "更多账号操作", func(m *ui.Menu) {
			if m.Item("删除账号").
				Shortcut(h.AccountMenuShortcut(accountstate.ActionRemove)).Chosen() {
				h.AccountController().AskDeleteLib(acc.ID)
			}
		})
	})
}

// libraryForm 构建全局页的编辑/新建表单：共用字段 + 保存 / 取消。
// 删除账号收进页头 ⋯，编辑态不再出现删除，避免同一动作在两处。
func libraryForm(c *ui.Context, h Host, editing bool, id string) {
	ctl := h.AccountController()
	draft := ctl.Lib().Draft
	if draft == nil {
		return
	}
	title := "新建账号"
	if editing {
		title = "编辑账号"
	}
	ui.Column(c).Gap(12).Children(func() {
		ui.Text(c, title).FontSize(15).Bold()
		ui.Divider(c)
		formFields(c, h, draft, editing)
		ui.Row(c).Gap(8).Children(func() {
			// 动作行加固定 Key：条件按钮（保存）与邻帧布局变化不应让点击身份漂移。
			// 与项目页签一致：只有存在未保存改动时才出现「保存」，取消始终可点。
			if ctl.DraftDirty(draft) && h.AccountPrimaryIconButton(c, saveIcon,
				accountstate.ActionSave, "保存", "保存这个账号的改动").
				Key("lib-save").Clicked() {
				ctl.SaveLib(id)
			}
			if h.AccountIconButton(c, closeIcon, "", "取消", "放弃修改并退出编辑（Esc）").
				Key("lib-cancel").Clicked() {
				ctl.CancelLibEdit(id)
			}
		})
	})
}

// libraryDetail 构建账号详情：定义式清单、关联项目、凭据清单与动作行。
// 账号名与删除入口在页头（见 header），这里不再重复。
func libraryDetail(c *ui.Context, h Host, acc domain.Account) {
	ctl := h.AccountController()
	ui.Column(c).Gap(10).Children(func() {
		ui.Column(c).Gap(6).Children(func() {
			field(c, "域名", acc.URL, "未填域名")
			serverRow(c, h, acc)
		})
		refsBlock(c, h, acc)
		credentialsBlock(c, h, acc)
		ui.Row(c).Gap(8).Children(func() {
			if h.AccountButton(c, Button{
				Icon: externalIcon, Text: "打开域名", Meaning: "在浏览器中打开账号对应的域名",
			}).Disabled(strings.TrimSpace(acc.URL) == "").Clicked() {
				ctl.OpenURL(acc.ID)
			}
			if h.AccountButton(c, Button{
				Icon: editIcon, Action: accountstate.ActionEdit, Text: "编辑",
				Meaning: "编辑这个账号",
			}).Clicked() {
				ctl.BeginLibEdit(acc.ID)
			}
		})
	})
}

// refsBlock 构建「关联项目」块：每个引用一行——项目名、子目录（改动即落盘）与
// 移除关联；「＋ 关联项目」展开候选面板（未被引用的项目，点击即关联）。
func refsBlock(c *ui.Context, h Host, acc domain.Account) {
	t := c.Theme()
	ctl := h.AccountController()
	refs := ctl.RefViews(acc.ID)
	lib := ctl.Lib()
	ui.Column(c).Gap(6).Children(func() {
		ui.Text(c, "关联项目").FontSize(12).TextColor(t.TextMuted)
		if len(refs) == 0 {
			ui.Text(c, "未被任何项目引用").FontSize(13).TextColor(t.TextMuted)
		}
		for _, v := range refs {
			ref, ok := h.AccountRef(v.Project.ID, acc.ID)
			if !ok {
				continue
			}
			ui.Row(c).Key(v.Project.ID).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, v.Project.Name).FontSize(13).SingleLine().Width(180)
				// 绑定引用上的子目录：与项目页的「子目录」是同一份数据，改动即落盘。
				input := ui.TextInput(c, &ref.Dir).Placeholder("子目录，留空为项目根").
					Label("关联项目子目录 " + v.Project.Name).Font("monospace").Width(240)
				if input.Changed() {
					h.Persist()
				}
				ui.Spacer(c)
				h.AccountOverflowMenu(c, "更多关联操作 "+v.Project.Name, "更多关联操作", func(m *ui.Menu) {
					if m.Item("移除关联").Chosen() {
						ctl.AskRemoveRef(v.Project.ID, acc, v.Ref)
					}
				})
			})
		}
		// 按钮包在 Row 里：Column 的按钮会被拉成整宽，这里保持自然宽度、左对齐。
		ui.Row(c).Children(func() {
			if h.AccountButton(c, Button{
				Icon: plusIcon, Text: "关联项目", Label: "添加关联项目",
				Meaning: "把账号关联到一个项目",
			}).Clicked() {
				lib.RefAdding = !lib.RefAdding
			}
		})
		if lib.RefAdding {
			refCandidates(c, h, acc)
		}
	})
}

// refCandidates 构建候选项目面板：点击即把账号关联到该项目。
func refCandidates(c *ui.Context, h Host, acc domain.Account) {
	t := c.Theme()
	ctl := h.AccountController()
	cands := ctl.ProjectsWithoutRef(acc.ID)
	widget.Card(ui.Column(c).Gap(4).Padding(8), t).Children(func() {
		if len(h.Projects()) == 0 {
			ui.Text(c, "还没有项目，先到「项目」模块添加").FontSize(12).TextColor(t.TextMuted)
			return
		}
		if len(cands) == 0 {
			ui.Text(c, "所有项目都已关联").FontSize(12).TextColor(t.TextMuted)
			return
		}
		ui.Text(c, "选择要关联的项目").FontSize(12).TextColor(t.TextMuted)
		for _, p := range cands {
			if h.AccountButton(c, Button{
				Icon: folderIcon, Text: p.Name, Label: "关联 " + p.Name,
				Meaning: "把账号关联到项目 " + p.Name,
			}).Clicked() {
				if ctl.AddRef(p.ID, acc.ID) != "" {
					ctl.Lib().RefAdding = false
				}
			}
		}
	})
}
