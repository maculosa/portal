package shell

import (
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"portal/core"
	"portal/store"
)

// notesDebounce 是备注停止输入后自动保存的等待时间。
const notesDebounce = 500 * time.Millisecond

// openActions 是快捷打开的三个入口，按显示顺序排列。
var openActions = []struct {
	kind  core.OpenKind
	label string
}{
	{core.KindFinder, "在 Finder 中显示"},
	{core.KindTerminal, "在终端中打开"},
	{core.KindEditor, "用编辑器打开"},
}

// overview 构建项目概览页：标题、探测状态、快捷操作、描述、标签与备注。
func (a *App) overview(c *ui.Context, p *store.Project) {
	if _, found, probing := a.probeState(p.ID); !found && !probing {
		a.startProbe(p.ID) // 首次进入该项目时自动探测
	}
	info, found, probing := a.probeState(p.ID)

	ui.Column(c).Gap(20).Children(func() {
		a.projectHeader(c, p)
		if found && !info.PathExists {
			a.missingBanner(c, p)
		}
		a.probeCard(c, p, info, found, probing)
		a.projectMeta(c, p)
		a.notesEditor(c, p)
		a.removeAction(c, p)
	})
}

// removeAction 构建页面底部的「从清单中移除」入口，移除前二次确认。
func (a *App) removeAction(c *ui.Context, p *store.Project) {
	t := c.Theme()
	ui.Divider(c)
	ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Shrink(1).Children(func() {
			ui.Text(c, "从 Portal 的清单移除，不会删除磁盘上的文件").FontSize(11).TextColor(t.TextMuted)
		})
		ui.Spacer(c)
		if ui.Button(c, "从清单中移除").TextColor(t.Danger).Clicked() {
			a.askRemove(p)
		}
	})
}

// projectHeader 构建标题区：名称可就地修改，路径弱化显示，复制路径收在右侧。
func (a *App) projectHeader(c *ui.Context, p *store.Project) {
	t := c.Theme()
	ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
		name := ui.TextInput(c, &p.Name).Placeholder("项目名称").Label("项目名称").
			FontSize(20).FontWeight(600).Width(380).
			Background(ui.Transparent).BorderWidth(0, 0, 1, 0).BorderColor(t.Border)
		if name.Changed() {
			a.bumpAndSave(p.ID)
		}
		ui.Spacer(c)
		if ui.Button(c, "复制路径").Clicked() {
			c.WriteClipboard(p.Path)
			a.notify("路径已复制到剪贴板")
		}
	})
	ui.Text(c, p.Path).FontSize(11).TextColor(t.TextMuted).SingleLine()
}

// missingBanner 构建路径失效的警示条，并提供从清单中移除的入口。
func (a *App) missingBanner(c *ui.Context, p *store.Project) {
	t := c.Theme()
	glassTile(ui.Row(c).Gap(12).AlignItems(ui.Center).Padding(10), t, glassCardRadius).
		Border(1, t.Danger).Children(func() {
		ui.Text(c, "目录不存在，可能已被移动或删除").TextColor(t.Danger).Grow(1)
		if ui.Button(c, "从清单中移除").TextColor(t.Danger).Clicked() {
			a.askRemove(p)
		}
	})
}

// probeCard 构建状态卡片：git 状态、技术栈、刷新按钮，以及同一张卡里的快捷打开入口。
func (a *App) probeCard(c *ui.Context, p *store.Project, info core.Info, found, probing bool) {
	t := c.Theme()
	glassCard(ui.Column(c).Gap(8).Padding(14), t).Children(func() {
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "项目状态").FontSize(12).FontWeight(600).TextColor(t.TextMuted)
			if probing {
				ui.Text(c, "探测中…").FontSize(12).TextColor(t.TextMuted)
			}
			ui.Spacer(c)
			if ui.Button(c, "刷新").Clicked() {
				a.startProbe(p.ID)
			}
		})
		if !found {
			ui.Text(c, "尚未探测").FontSize(12).TextColor(t.TextMuted)
		} else {
			ui.Text(c, gitSummary(info))
			ui.Text(c, stacksSummary(info))
			if info.Err != "" {
				ui.Text(c, info.Err).TextColor(t.Warning)
			}
		}
		ui.Divider(c)
		a.quickActions(c, p)
	})
}

// gitSummary 把 git 探测结果归纳为一行中文描述。
func gitSummary(info core.Info) string {
	switch {
	case !info.IsGit:
		return "Git：不是仓库"
	case info.Branch == "":
		return "Git：仓库（分支未知）"
	case info.Dirty:
		return "Git：" + info.Branch + "（有未提交变更）"
	default:
		return "Git：" + info.Branch + "（工作区干净）"
	}
}

// stacksSummary 把技术栈归纳为一行中文描述。
func stacksSummary(info core.Info) string {
	if len(info.Stacks) == 0 {
		return "技术栈：未识别"
	}
	return "技术栈：" + strings.Join(info.Stacks, "、")
}

// quickActions 构建快捷打开入口：与状态同卡，标签和按钮排在一条基线上。
func (a *App) quickActions(c *ui.Context, p *store.Project) {
	t := c.Theme()
	ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "快捷操作").FontSize(12).FontWeight(600).TextColor(t.TextMuted).Width(64)
		for _, action := range openActions {
			if ui.Button(c, action.label).Clicked() {
				a.openIn(action.kind, p.Path)
			}
		}
		ui.Spacer(c)
	})
}

// openIn 在外部程序中打开路径；失败时提示原因。
// 链接类地址只放行 http/https：面板与账号地址可能来自导入或备份恢复的数据，
// 不能让 file://、smb:// 之类的协议直接交给系统处理程序。
func (a *App) openIn(kind core.OpenKind, path string) {
	if kind == core.KindURL && !isWebURL(path) {
		a.notify("只能打开 http/https 链接")
		return
	}
	if err := a.opener.Open(kind, path); err != nil {
		a.notify("打开失败：" + err.Error())
	}
}

// isWebURL 判断地址是否是可放行的网页链接（忽略大小写与首尾空白）。
func isWebURL(url string) bool {
	lower := strings.ToLower(strings.TrimSpace(url))
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
}

// projectMeta 构建项目信息：描述、所属与标签，收在一张卡片里，
// 让「身份信息」和上方的运行状态分开。
func (a *App) projectMeta(c *ui.Context, p *store.Project) {
	t := c.Theme()
	glassCard(ui.Column(c).Gap(12).Padding(14), t).Children(func() {
		ui.Text(c, "项目信息").FontSize(12).FontWeight(600).TextColor(t.TextMuted)
		if ui.TextInput(c, &p.Description).Placeholder("一句话描述这个项目").Label("项目描述").
			FillWidth().Changed() {
			a.bumpAndSave(p.ID)
		}

		ui.Row(c).Gap(24).AlignItems(ui.Start).Children(func() {
			ui.Column(c).Gap(6).Width(260).Shrink(0).Children(func() {
				ui.Text(c, "所属").FontSize(12).TextColor(t.TextMuted)
				choice := ownerChoiceLabel(p.Owner)
				sel := ui.Combobox(c, &choice, ownerOptions(a.store.Owners(), p.Owner)).Label("项目所属").Width(240)
				if sel.Changed() {
					if owner := ownerChoiceValue(choice); owner != p.Owner {
						a.store.Update(p.ID, func(q *store.Project) { q.Owner = owner })
						a.persist()
					}
				}
			})
			ui.Column(c).Gap(6).Grow(1).Children(func() {
				ui.Text(c, "标签").FontSize(12).TextColor(t.TextMuted)
				a.tagChips(c, p)
				if input := ui.TextInput(c, &a.tagDraft).Placeholder("输入标签后回车添加").Label("添加标签").Width(220); input.Submitted() {
					a.addTag(p, a.tagDraft)
				}
			})
		})
	})
}

// tagChips 构建标签列表，每枚标签右侧的 × 用于移除。
// 移除统一在遍历结束后执行，避免遍历期间改动切片。
func (a *App) tagChips(c *ui.Context, p *store.Project) {
	t := c.Theme()
	if len(p.Tags) == 0 {
		ui.Text(c, "暂无标签").FontSize(12).TextColor(t.TextMuted)
		return
	}
	remove := -1
	ui.Row(c).Gap(6).Children(func() {
		for i, tag := range p.Tags {
			ui.Row(c).Key(tag).Gap(6).AlignItems(ui.Center).Padding(3, 10).Radius(999).Background(t.Surface).Children(func() {
				ui.Text(c, tag).FontSize(12)
				if ui.ButtonBase(c).Children(func() {
					ui.Text(c, "×").FontSize(12).TextColor(t.TextMuted)
				}).Clicked() {
					remove = i
				}
			})
		}
	})
	if remove >= 0 {
		a.removeTag(p, remove)
	}
}

// addTag 添加标签：忽略空串与重复，成功后清空输入草稿并落盘。
func (a *App) addTag(p *store.Project, tag string) {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return
	}
	a.tagDraft = ""
	if slices.Contains(p.Tags, tag) {
		a.notify("标签已存在：" + tag)
		return
	}
	a.store.Update(p.ID, func(q *store.Project) { q.Tags = append(q.Tags, tag) })
	a.persist()
}

// removeTag 移除指定下标的标签并落盘。
func (a *App) removeTag(p *store.Project, index int) {
	a.store.Update(p.ID, func(q *store.Project) {
		if index >= 0 && index < len(q.Tags) {
			q.Tags = slices.Delete(q.Tags, index, index+1)
		}
	})
	a.persist()
}

// notesEditor 构建备注区：Markdown 文本，失焦或停止输入后自动保存。
func (a *App) notesEditor(c *ui.Context, p *store.Project) {
	t := c.Theme()
	a.syncNotes(p)
	ui.Row(c).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "备注").FontSize(12).FontWeight(600).TextColor(t.TextMuted)
		ui.Spacer(c)
		ui.Text(c, "停止输入后自动保存").FontSize(11).TextColor(t.TextMuted)
	})
	area := ui.TextArea(c, &a.notes.text).
		Placeholder("记录这个项目的维护要点、环境差异、待办（支持 Markdown）").
		Label("备注编辑区").FillWidth().Height(200)
	a.trackNotes(c, p, area)
}

// syncNotes 在切换到另一个项目时落盘旧草稿并装载新项目的备注。
func (a *App) syncNotes(p *store.Project) {
	if a.notes.id == p.ID {
		return
	}
	a.flushNotes()
	a.notes = notesDraft{id: p.ID, text: p.Notes, seen: p.Notes}
}

// trackNotes 维护备注草稿：记录输入停止时间，失焦或静置 notesDebounce 后落盘。
func (a *App) trackNotes(c *ui.Context, p *store.Project, area *ui.Element) {
	if a.notes.text != a.notes.seen {
		a.notes.seen = a.notes.text
		a.notes.at = time.Now()
	}
	focused := area.Focused()
	if a.notes.text == p.Notes { // 草稿与已保存内容一致，无需保存
		a.notes.edited = focused
		return
	}

	blurred := a.notes.edited && !focused
	a.notes.edited = focused
	switch {
	case blurred:
		a.saveNotes(p)
	case time.Since(a.notes.at) >= notesDebounce:
		a.saveNotes(p)
	default:
		c.After(notesDebounce) // 到点后再要一帧，触发上面的保存
	}
}

// saveNotes 把备注草稿写回项目并落盘。
func (a *App) saveNotes(p *store.Project) {
	text := a.notes.text
	a.store.Update(p.ID, func(q *store.Project) { q.Notes = text })
	a.notes.seen = text
	a.persist()
}

// flushNotes 立即落盘当前备注草稿（切换项目、离开概览页或退出前调用）。
// 草稿与已保存内容一致时不产生写入。
func (a *App) flushNotes() {
	if a.notes.id == "" {
		return
	}
	p, ok := a.store.ByID(a.notes.id)
	if !ok || p.Notes == a.notes.text {
		return
	}
	a.saveNotes(p)
}

// flushNotesIfHidden 在概览页不在前台时落盘备注草稿（切页签、切项目、回欢迎页）。
func (a *App) flushNotesIfHidden() {
	if a.notes.id == "" {
		return
	}
	if a.currentProjectID() == a.notes.id && a.currentTab() == tabNames[0] {
		return
	}
	a.flushNotes()
}

// bumpAndSave 记录项目内容刚被修改（界面控件已就地写入字段）并落盘。
func (a *App) bumpAndSave(id string) {
	a.store.Bump(id)
	a.persist()
}
