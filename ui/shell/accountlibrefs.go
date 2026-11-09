// 文件：accountlibrefs.go
// 功能：账号关联项目的列表与候选。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"slices"

	"github.com/egoist/mygo/ui"

	"portal/internal/storage"
	"portal/internal/ui/widget"
)

// accountRefsBlock 构建「关联项目」块：每个引用一行——项目名、子目录（改动即落盘）与
// 移除关联；「＋ 关联项目」展开候选面板（未被引用的项目，点击即关联）。
func (a *App) accountRefsBlock(c *ui.Context, acc storage.Account) {
	t := c.Theme()
	refs := a.accountRefViews(acc.ID)
	ui.Column(c).Gap(6).Children(func() {
		ui.Text(c, "关联项目").FontSize(12).TextColor(t.TextMuted)
		if len(refs) == 0 {
			ui.Text(c, "未被任何项目引用").FontSize(13).TextColor(t.TextMuted)
		}
		for _, v := range refs {
			ref, ok := a.store.AccountRef(v.project.ID, acc.ID)
			if !ok {
				continue
			}
			ui.Row(c).Key(v.project.ID).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, v.project.Name).FontSize(13).SingleLine().Width(180)
				// 绑定引用上的子目录：与项目页的「子目录」是同一份数据，改动即落盘。
				input := ui.TextInput(c, &ref.Dir).Placeholder("子目录，留空为项目根").
					Label("关联项目子目录 " + v.project.Name).Font("monospace").Width(240)
				if input.Changed() {
					a.persist()
				}
				ui.Spacer(c)
				overflowMenu(c, "更多关联操作 "+v.project.Name, "更多关联操作", func(m *ui.Menu) {
					if m.Item("移除关联").Chosen() {
						a.askRemoveAccountRef(v.project.ID, acc, v.ref)
					}
				})
			})
		}
		// 按钮包在 Row 里：Column 的按钮会被拉成整宽，这里保持自然宽度、左对齐。
		ui.Row(c).Children(func() {
			if a.iconButton(c, buttonSpec{
				icon: plusIcon, text: "关联项目", label: "添加关联项目",
				meaning: "把账号关联到一个项目",
			}).Clicked() {
				a.accountLib.refAdding = !a.accountLib.refAdding
			}
		})
		if a.accountLib.refAdding {
			a.accountRefCandidates(c, acc)
		}
	})
}

// accountRefViews 返回引用了某账号的项目与引用，保持项目清单顺序。
func (a *App) accountRefViews(accountID string) []accountRefView {
	var out []accountRefView
	for _, p := range a.store.Projects() {
		for _, ref := range p.Accounts {
			if ref.AccountID == accountID {
				out = append(out, accountRefView{project: p, ref: ref})
			}
		}
	}
	return out
}

// accountRefCandidates 构建候选项目面板：点击即把账号关联到该项目。
func (a *App) accountRefCandidates(c *ui.Context, acc storage.Account) {
	t := c.Theme()
	cands := a.projectsWithoutRef(acc.ID)
	widget.Card(ui.Column(c).Gap(4).Padding(8), t).Children(func() {
		if len(a.store.Projects()) == 0 {
			ui.Text(c, "还没有项目，先到「项目」模块添加").FontSize(12).TextColor(t.TextMuted)
			return
		}
		if len(cands) == 0 {
			ui.Text(c, "所有项目都已关联").FontSize(12).TextColor(t.TextMuted)
			return
		}
		ui.Text(c, "选择要关联的项目").FontSize(12).TextColor(t.TextMuted)
		for _, p := range cands {
			if a.iconButton(c, buttonSpec{
				icon: folderIcon, text: p.Name, label: "关联 " + p.Name,
				meaning: "把账号关联到项目 " + p.Name,
			}).Clicked() {
				if a.addAccountRef(p.ID, acc.ID) != "" {
					a.accountLib.refAdding = false
				}
			}
		}
	})
}

// projectsWithoutRef 返回还没有引用某账号的项目。
func (a *App) projectsWithoutRef(accountID string) []storage.Project {
	var out []storage.Project
	for _, p := range a.store.Projects() {
		if !slices.ContainsFunc(p.Accounts, func(r storage.ProjectAccount) bool { return r.AccountID == accountID }) {
			out = append(out, p)
		}
	}
	return out
}
