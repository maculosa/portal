// 文件：internal/ui/pages/projsettings/groups.go
// 功能：项目设置的三类分组子分类（任务 / 服务器引用 / 账号引用）：新建、重命名、解散与成员指派。
// 作者：Portal
// 日期：2026-12-28

package projsettings

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/projsettingsstate"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// groupKindMeta 描述一类分组在面板里的文案与数据读取方式。
type groupKindMeta struct {
	kind        string
	title       string
	desc        string
	memberUnit  string // 任务 / 台服务器 / 个账号
	addLabel    string // 新建输入框的无障碍 Label
	memberLabel string // 成员行标签前缀，如「任务分组：」
}

// metaForKind 返回分组种类对应的展示配置。
func metaForKind(kind string) groupKindMeta {
	switch kind {
	case projsettingsstate.GroupKindServer:
		return groupKindMeta{
			kind: kind, title: "服务器分组",
			desc:       "整理本项目引用的服务器；分组只保存在项目内，不影响全局服务器库。",
			memberUnit: "台服务器", addLabel: "新建服务器分组名称", memberLabel: "服务器分组：",
		}
	case projsettingsstate.GroupKindAccount:
		return groupKindMeta{
			kind: kind, title: "账号分组",
			desc:       "项目内分组，不影响全局账号库的分组；这里只调整项目引用的归属分组。",
			memberUnit: "个账号", addLabel: "新建账号分组名称", memberLabel: "账号分组：",
		}
	default:
		return groupKindMeta{
			kind: kind, title: "任务分组",
			desc:       "给项目任务分组；新建的空分组也会保留，解散分组只清空标记、不删除任务。",
			memberUnit: "个任务", addLabel: "新建任务分组名称", memberLabel: "任务分组：",
		}
	}
}

// groupSection 构建分组子分类：新建栏 + 各命名分组卡片 + 未分组卡片。
func groupSection(c *ui.Context, h Host, st *projsettingsstate.Controller, p *domain.Project, kind string) {
	meta := metaForKind(kind)
	sectionHead(c, meta.title, meta.desc)
	createGroupBar(c, h, st, p, meta)

	names := groupNamesFor(p, kind)
	options := projsettingsstate.GroupOptions(names)
	for _, name := range names {
		name := name
		members := membersInGroup(h, p, kind, name)
		groupCard(c, h, st, p, meta, groupCardArgs{
			name: name, count: len(members), options: options, members: members, ungrouped: false,
		})
	}
	ungrouped := membersInGroup(h, p, kind, "")
	if len(ungrouped) > 0 {
		groupCard(c, h, st, p, meta, groupCardArgs{
			name: domain.UngroupedTitle, count: len(ungrouped), options: options,
			members: ungrouped, ungrouped: true,
		})
	}
	if len(names) == 0 && len(ungrouped) == 0 {
		ui.Text(c, "还没有"+meta.memberUnit+"，可以先新建空分组备用。").
			FontSize(design.FontSmall).TextColor(c.Theme().TextMuted)
	}
}

// createGroupBar 构建顶部的「新建分组」输入框、添加按钮与错误提示。
func createGroupBar(c *ui.Context, h Host, st *projsettingsstate.Controller, p *domain.Project, meta groupKindMeta) {
	t := c.Theme()
	draft := st.GroupDraft(meta.kind)
	errp := st.GroupErrPtr(meta.kind)
	widget.Card(ui.Column(c).FillWidth().Gap(design.SpaceSM).Padding(design.SpaceMD), t).Children(func() {
		ui.Row(c).FillWidth().Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
			// 三类分组同屏各绑各的独立草稿地址，避免打字或报错串到另外两组。
			input := ui.TextInput(c, draft).Placeholder("输入新分组名称，回车或点「添加」").
				Label(meta.addLabel).Grow(1)
			if input.Changed() {
				*errp = ""
			}
			add := h.ProjSettingsButton(c, Button{
				Icon: plusIcon, Text: "添加", Label: "添加" + meta.title, Meaning: "新建一个分组",
			})
			if input.Submitted() || add.Clicked() {
				st.AddGroup(h, p.ID, meta.kind)
			}
		})
		if *errp != "" {
			ui.Text(c, *errp).FontSize(design.FontSmall).TextColor(t.Danger)
		}
	})
}

// groupCardArgs 汇总渲染一个分组卡片需要的参数。
type groupCardArgs struct {
	name      string
	count     int
	options   []string
	members   []groupMemberRow
	ungrouped bool
}

// groupCard 构建单个分组卡片：名称与计数、重命名/解散按钮、成员行及其分组下拉。
func groupCard(c *ui.Context, h Host, st *projsettingsstate.Controller, p *domain.Project,
	meta groupKindMeta, args groupCardArgs) {
	t := c.Theme()
	widget.Card(ui.Column(c).FillWidth().Gap(design.SpaceSM).Padding(design.SpaceLG), t).Children(func() {
		ui.Row(c).FillWidth().Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, folderIcon).FontSize(design.FontBody).TextColor(t.TextMuted).Shrink(0)
			ui.Text(c, args.name).FontSize(design.FontTitle).FontWeight(600).TextColor(t.Text).SingleLine()
			ui.Text(c, countText(args.count, meta.memberUnit)).
				FontSize(design.FontSmall).TextColor(t.TextMuted).Shrink(0)
			ui.Spacer(c)
			if !args.ungrouped {
				if h.ProjSettingsButton(c, Button{
					Icon: editIcon, Text: "重命名", Label: "重命名分组：" + args.name,
					Meaning: "重命名分组并同步成员",
				}).Clicked() {
					st.OpenRename(meta.kind, args.name)
				}
				if h.ProjSettingsButton(c, Button{
					Icon: trashIcon, Text: "解散", Label: "解散分组：" + args.name,
					Meaning: "解散分组（不删除成员）",
				}).Clicked() {
					st.AskDissolveGroup(h, p.ID, meta.kind, args.name, args.count)
				}
			}
		})
		if args.count == 0 {
			ui.Text(c, "空分组，还没有成员指派到这里").FontSize(design.FontSmall).TextColor(t.TextMuted)
			return
		}
		for _, m := range args.members {
			m := m
			ui.Row(c).Key(m.key).FillWidth().Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
				ui.Text(c, m.title).FontSize(design.FontBody).TextColor(t.Text).
					SingleLine().Ellipsis("…").Grow(1)
				if m.subtitle != "" {
					ui.Text(c, m.subtitle).FontSize(design.FontCaption).TextColor(t.TextMuted).
						SingleLine().Ellipsis("…").Shrink(0).MaxWidth(180)
				}
				label := projsettingsstate.GroupSelectLabel(m.group)
				sel := ui.Select(c, &label, args.options).Width(140).
					Label(meta.memberLabel + m.title)
				if sel.Changed() {
					st.AssignGroup(h, p.ID, meta.kind, m.id, projsettingsstate.GroupFromOption(label))
				}
			})
		}
	})
}

// groupMemberRow 是分组卡片里一个成员的视图模型。
type groupMemberRow struct {
	key      string
	id       string
	title    string
	subtitle string
	group    string
}

// membersInGroup 返回指定分组（空串表示未分组）的成员视图行。
func membersInGroup(h Host, p *domain.Project, kind, group string) []groupMemberRow {
	var out []groupMemberRow
	switch kind {
	case projsettingsstate.GroupKindTask:
		for _, t := range p.Tasks {
			if domain.NormalizeProjectGroup(t.Group) == group {
				out = append(out, groupMemberRow{
					key: "task-" + t.ID, id: t.ID, title: t.Name, subtitle: t.Command, group: t.Group,
				})
			}
		}
	case projsettingsstate.GroupKindServer:
		for _, ref := range p.Servers {
			if domain.NormalizeProjectGroup(ref.Group) != group {
				continue
			}
			name, ok := h.ProjSettingsServerName(ref.ServerID)
			if !ok || strings.TrimSpace(name) == "" {
				name = "已移除的服务器"
			}
			out = append(out, groupMemberRow{
				key: "srv-" + ref.ServerID, id: ref.ServerID, title: name, subtitle: ref.Dir, group: ref.Group,
			})
		}
	case projsettingsstate.GroupKindAccount:
		for _, ref := range p.Accounts {
			if domain.NormalizeProjectGroup(ref.Group) != group {
				continue
			}
			name, ok := h.ProjSettingsAccountName(ref.AccountID)
			if !ok || strings.TrimSpace(name) == "" {
				name = "已移除的账号"
			}
			out = append(out, groupMemberRow{
				key: "acc-" + ref.AccountID, id: ref.AccountID, title: name, subtitle: ref.Dir, group: ref.Group,
			})
		}
	}
	return out
}

// groupNamesFor 返回项目对应种类的分组名列表（注册表 ∪ 使用中分组，升序）。
func groupNamesFor(p *domain.Project, kind string) []string {
	switch kind {
	case projsettingsstate.GroupKindServer:
		return p.ServerGroupNames()
	case projsettingsstate.GroupKindAccount:
		return p.AccountGroupNames()
	default:
		return p.TaskGroupNames()
	}
}

// countText 格式化分组计数文本。
func countText(n int, unit string) string {
	return strconv.Itoa(n) + " " + unit
}
