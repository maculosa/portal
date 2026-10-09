package shell

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"portal/store"
)

// serverNewRoute 是「新建服务器」的路由路径（与 /s/{id} 共用处理分支）。
const serverNewRoute = "/s/new"

// serverRoute 返回全局服务器页的路由路径。
func serverRoute(id string) string { return "/s/" + id }

// serverDraft 是全局服务器页的表单草稿。
// 端口与密码保持字符串便于输入：端口保存时解析，密码只在内存里、随「保存」写入钥匙串。
type serverDraft struct {
	forID string // 草稿所属：服务器 ID 或 "new"
	Name  string
	Host  string
	Port  string
	User  string
	Dir   string
	// Notes 是备注草稿（Markdown），随「保存」落盘。
	Notes string
	// SSHPassword 是 SSH 密码草稿：非空时随「保存」写入钥匙串。
	SSHPassword string
	// Panels 是面板草稿；面板的增删改（含删除）都随「保存」生效。
	Panels []panelDraft
}

// panelDraft 是面板卡片的编辑草稿；密码只在内存里，不进数据文件。
type panelDraft struct {
	ID      string // 稳定标识：与钥匙串引用名绑定，不再变化
	Kind    string // 类型：下拉的显示名（保存时转回代码）
	Label   string // 显示名（可空，界面按类型取默认名）
	URL     string
	Account string
	// Password 是密码草稿：非空时随「保存」写入钥匙串。
	Password string
}

// serverDraftFor 返回指定服务器的表单草稿，必要时按已存数据装载。
// 服务器不存在时返回 nil（新建除外）。
func (a *App) serverDraftFor(id string) *serverDraft {
	if d := a.serverDraft; d != nil && d.forID == id {
		return d
	}
	d := &serverDraft{forID: id}
	if id != "new" {
		srv, ok := a.store.ServerByID(id)
		if !ok {
			return nil
		}
		d.Name, d.Host, d.User, d.Dir = srv.Name, srv.Host, srv.User, srv.Dir
		d.Notes = srv.Notes
		if srv.Port > 0 {
			d.Port = strconv.Itoa(srv.Port)
		}
		for _, p := range srv.Panels {
			d.Panels = append(d.Panels, panelDraft{
				ID: p.ID, Kind: panelKindName(p.Kind), Label: p.Label, URL: p.URL, Account: p.Account,
			})
		}
	}
	a.serverDraft = d
	return d
}

// 面板类型的下拉显示名与存储代码一一对应。
var (
	panelKindNames = []string{"宝塔", "1Panel", "其他"}
	panelKindCodes = []string{store.PanelKindBT, store.PanelKind1Panel, store.PanelKindOther}
)

// panelKindName 返回类型代码在界面上的显示名；未知代码回落为「其他」。
func panelKindName(kind string) string {
	if i := slices.Index(panelKindCodes, kind); i >= 0 {
		return panelKindNames[i]
	}
	return panelKindNames[len(panelKindNames)-1]
}

// panelKindCode 返回显示名对应的类型代码；未知显示名回落为「其他」。
func panelKindCode(name string) string {
	if i := slices.Index(panelKindNames, name); i >= 0 {
		return panelKindCodes[i]
	}
	return store.PanelKindOther
}

// panelKindDefaultName 返回类型代码的默认显示名（显示名留空时使用）。
func panelKindDefaultName(kind string) string {
	switch kind {
	case store.PanelKindBT:
		return "宝塔面板"
	case store.PanelKind1Panel:
		return "1Panel"
	default:
		return "面板"
	}
}

// panelName 返回面板草稿的显示名：留空时按类型取默认名。
func panelName(p panelDraft) string {
	if p.Label != "" {
		return p.Label
	}
	return panelKindDefaultName(panelKindCode(p.Kind))
}

// normalizePanelURL 规范化面板地址：去掉首尾空白，无 scheme 时补 http://。
func normalizePanelURL(url string) string {
	url = strings.TrimSpace(url)
	if url == "" || strings.Contains(url, "://") {
		return url
	}
	return "http://" + url
}

// serverPage 构建全局服务器页（/s/{id} 与 /s/new）：
// 编辑表单、测试连接 / 在终端中打开、被引用项目与连接状态。
func (a *App) serverPage(c *ui.Context, r *ui.Route, id string) {
	draft := a.serverDraftFor(id)
	if draft == nil {
		a.missingServer(c, r)
		return
	}
	creating := id == "new"
	if creating {
		r.Title("新建服务器")
	} else if srv, ok := a.store.ServerByID(id); ok {
		r.Title(srv.Name)
	}
	ui.Scroll(c).Grow(1).Padding(20, 28, 24).Gap(16).Children(func() {
		a.serverHeader(c, draft, creating)
		a.serverForm(c, draft)
		if !creating {
			a.serverRefs(c, draft.forID)
			a.serverStatus(c, draft.forID)
		}
		a.serverActions(c, draft, creating)
	})
}

// missingServer 构建「服务器不存在」页，用于路由指向已删除的服务器。
func (a *App) missingServer(c *ui.Context, r *ui.Route) {
	r.Title("服务器不存在")
	ui.Column(c).Grow(1).Center().Gap(12).Children(func() {
		ui.Text(c, "服务器不存在或已被移除").FontSize(18).Bold()
		ui.Row(c).Gap(8).Children(func() {
			if ui.PrimaryButton(c, "新建服务器").Clicked() {
				a.router.Replace(serverNewRoute)
			}
			if ui.Button(c, "返回首页").Clicked() {
				a.router.Replace(pathWelcome)
			}
		})
	})
}

// serverHeader 构建标题行：名称与「测试连接」「在终端中打开」。
func (a *App) serverHeader(c *ui.Context, d *serverDraft, creating bool) {
	title := "新建服务器"
	if !creating {
		title = d.Name
	}
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, title).FontSize(20).Bold().Grow(1)
		if creating {
			return
		}
		if ui.Button(c, "测试连接").Clicked() {
			a.testConnection(d.forID)
		}
		if ui.Button(c, "在终端中打开").Clicked() {
			a.openServerTerminal(d.forID)
		}
	})
}

// serverForm 构建编辑表单：名称、目标（含端口与用户）与远端目录。
func (a *App) serverForm(c *ui.Context, d *serverDraft) {
	ui.Form(c, func() {
		ui.Field(c, "名称", func() {
			ui.TextInput(c, &d.Name).Placeholder("如「生产 web 1」").Label("服务器名称").Width(360)
		})
		ui.Field(c, "目标", func() {
			ui.Row(c).Gap(8).Children(func() {
				ui.TextInput(c, &d.Host).Placeholder("~/.ssh/config 别名或 user@host").Label("服务器目标").Width(300)
				ui.TextInput(c, &d.Port).Placeholder("端口").Label("服务器端口").Width(90)
				ui.TextInput(c, &d.User).Placeholder("用户（可空）").Label("服务器用户").Width(170)
			})
		})
		ui.Field(c, "远端目录", func() {
			ui.TextInput(c, &d.Dir).Placeholder("留空用登录目录，如 ~/apps/portal").Label("远端目录").Font("monospace").Width(420)
		})
	})
}

// serverRefs 构建「被引用」区：引用这台服务器的项目，点击进入该项目。
func (a *App) serverRefs(c *ui.Context, serverID string) {
	t := c.Theme()
	ui.Text(c, "被引用").FontSize(12).TextColor(t.TextMuted)
	refs := a.referringProjects(serverID)
	if len(refs) == 0 {
		ui.Text(c, "还没有项目引用这台服务器").FontSize(12).TextColor(t.TextMuted)
		return
	}
	ui.Row(c).Gap(8).Children(func() {
		for _, p := range refs {
			ref, _ := projectRefOf(&p, serverID)
			label := p.Name
			if ref.Dir != "" {
				label += "（" + ref.Dir + "）"
			}
			if ui.Button(c, label).Label("进入项目 " + p.Name).Clicked() {
				a.openProject(p.ID)
			}
		}
	})
}

// serverStatus 构建连接状态行：最近一次测试的时间与耗时，或失败原因。
func (a *App) serverStatus(c *ui.Context, serverID string) {
	t := c.Theme()
	color := t.TextMuted
	if r := a.remoteTests[serverID]; r != nil && r.err != "" {
		color = t.Danger
	}
	ui.Text(c, "连接状态").FontSize(12).TextColor(t.TextMuted)
	ui.Text(c, a.remoteTestText(serverID)).TextColor(color).SingleLine()
}

// remoteTestText 返回连接状态的显示文案。
func (a *App) remoteTestText(serverID string) string {
	r := a.remoteTests[serverID]
	switch {
	case r == nil:
		return "未测试"
	case r.running:
		return "正在测试…"
	case r.err != "":
		return "失败：" + r.err
	default:
		return "最近一次测试：" + r.at.Format("15:04:05") + " · 耗时 " + remoteElapsedText(r.elapsed)
	}
}

// remoteElapsedText 把往返耗时格式化为毫秒或秒。
func remoteElapsedText(d time.Duration) string {
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	return elapsedText(d)
}

// serverActions 构建底部操作：保存、删除（仅编辑已有服务器）与取消。
func (a *App) serverActions(c *ui.Context, d *serverDraft, creating bool) {
	t := c.Theme()
	ui.Row(c).Gap(8).Children(func() {
		if ui.PrimaryButton(c, "保存").Clicked() {
			a.saveServer(d)
		}
		if !creating && ui.Button(c, "删除服务器").TextColor(t.Danger).Clicked() {
			a.askRemoveServer(d.forID)
		}
		if ui.Button(c, "取消").Clicked() {
			a.cancelServerEdit(creating)
		}
	})
}

// saveServer 校验并把草稿写入全局库，随后把非空的密码写入钥匙串；
// 新建成功后跳到该服务器的页面，被删掉的面板会同步清理它的钥匙串项。
func (a *App) saveServer(d *serverDraft) {
	d.Name = strings.TrimSpace(d.Name)
	d.Host = strings.TrimSpace(d.Host)
	d.User = strings.TrimSpace(d.User)
	d.Dir = strings.TrimSpace(d.Dir)
	d.Notes = strings.TrimSpace(d.Notes)
	if d.Host == "" {
		a.notify("目标不能为空")
		return
	}
	port, err := parsePort(d.Port)
	if err != nil {
		a.notify(err.Error())
		return
	}
	if d.Name == "" {
		d.Name = d.Host
	}
	panels := normalizePanels(d)

	if d.forID == "new" {
		srv := a.store.AddServer(store.Server{
			Name: d.Name, Host: d.Host, Port: port, User: d.User, Dir: d.Dir,
			Notes: d.Notes, Panels: panels,
		})
		id := srv.ID
		a.persist()
		a.serverDraft = nil // 按已存数据重新装载，草稿归属新 ID
		a.router.Replace(serverRoute(id))
		a.writeSecretUpdates(d, id, nil)
		return
	}

	removed := a.removedPanelIDs(d)
	a.store.UpdateServer(d.forID, func(srv *store.Server) {
		srv.Name, srv.Host, srv.Port, srv.User, srv.Dir = d.Name, d.Host, port, d.User, d.Dir
		srv.Notes, srv.Panels = d.Notes, panels
	})
	a.persist()
	a.writeSecretUpdates(d, d.forID, removed)
}

// normalizePanels 把面板草稿整理成存储结构：去空白、地址补 scheme、类型转回代码。
func normalizePanels(d *serverDraft) []store.Panel {
	if len(d.Panels) == 0 {
		return nil
	}
	panels := make([]store.Panel, 0, len(d.Panels))
	for i := range d.Panels {
		p := &d.Panels[i]
		p.Label = strings.TrimSpace(p.Label)
		p.URL = normalizePanelURL(p.URL)
		p.Account = strings.TrimSpace(p.Account)
		panels = append(panels, store.Panel{
			ID: p.ID, Kind: panelKindCode(p.Kind), Label: p.Label, URL: p.URL, Account: p.Account,
		})
	}
	return panels
}

// removedPanelIDs 返回已存面板里在草稿中消失的 ID（保存后要清理它们的钥匙串项）。
func (a *App) removedPanelIDs(d *serverDraft) []string {
	srv, ok := a.store.ServerByID(d.forID)
	if !ok {
		return nil
	}
	var removed []string
	for _, p := range srv.Panels {
		if !slices.ContainsFunc(d.Panels, func(pd panelDraft) bool { return pd.ID == p.ID }) {
			removed = append(removed, p.ID)
		}
	}
	return removed
}

// writeSecretUpdates 组装本次保存要写入的密码（SSH 与各面板），
// 并清理被删面板的钥匙串项；落盘已完成，失败只提示。
func (a *App) writeSecretUpdates(d *serverDraft, serverID string, removedPanels []string) {
	writes := make([]secretWrite, 0, len(d.Panels)+1)
	if d.SSHPassword != "" {
		writes = append(writes, secretWrite{
			ref: sshSecretRef(serverID), password: d.SSHPassword, what: sshSecretWhat,
			clear: func() { d.SSHPassword = "" },
		})
	}
	for i := range d.Panels {
		p := &d.Panels[i]
		if p.Password == "" {
			continue
		}
		writes = append(writes, secretWrite{
			ref: panelSecretRef(serverID, p.ID), password: p.Password,
			what:  panelSecretWhat(*p),
			clear: func() { p.Password = "" },
		})
	}
	if len(removedPanels) > 0 {
		refs := make([]string, 0, len(removedPanels))
		for _, id := range removedPanels {
			refs = append(refs, panelSecretRef(serverID, id))
		}
		a.deleteSecrets(refs)
	}
	a.saveSecrets(d, writes)
}

// parsePort 解析端口输入：空表示由 ssh 决定，非法或越界返回可读错误。
func parsePort(text string) (int, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, nil
	}
	port, err := strconv.Atoi(text)
	if err != nil || port < 1 || port > 65535 {
		return 0, fmt.Errorf("端口需为 1-65535 的数字")
	}
	return port, nil
}

// cancelServerEdit 放弃草稿：新建时回到上一页（或欢迎页），
// 编辑已有服务器时重新装载已存数据。
func (a *App) cancelServerEdit(creating bool) {
	a.serverDraft = nil
	if creating {
		if a.router.CanGoBack() {
			a.router.Back()
		} else {
			a.router.Replace(pathWelcome)
		}
		return
	}
	a.invalidate()
}

// referringProjects 返回引用了该服务器的项目。
func (a *App) referringProjects(serverID string) []store.Project {
	var out []store.Project
	projects := a.store.Projects()
	for i := range projects {
		if _, ok := projectRefOf(&projects[i], serverID); ok {
			out = append(out, projects[i])
		}
	}
	return out
}

// askRemoveServer 二次确认后删除服务器；确认框提示引用它的项目数。
// 系统对话框会阻塞到用户作答，因此在后台协程里弹出；测试可注入 confirm 同步替换。
func (a *App) askRemoveServer(id string) {
	srv, ok := a.store.ServerByID(id)
	if !ok {
		return
	}
	name := srv.Name
	refs := len(a.referringProjects(id))
	message := "确定删除服务器「" + name + "」吗？"
	if refs > 0 {
		message = fmt.Sprintf("有 %d 个项目正在引用「%s」，删除后这些引用会被清理。", refs, name)
	}
	if a.confirm != nil {
		if a.confirm("删除服务器", message) {
			a.removeServer(id)
		}
		return
	}
	var confirmed bool
	a.asyncRun(func() error {
		result, err := mygo.Dialog.Message(mygo.MessageOptions{
			Parent:        a.win,
			Type:          mygo.MessageWarning,
			Title:         "删除服务器",
			Message:       message,
			Buttons:       []string{"删除", "取消"},
			DefaultButton: 1, // Enter 落在「取消」，默认不误删
			CancelButton:  1,
		})
		if err != nil {
			return err
		}
		confirmed = result.Button == 0
		return nil
	}, func(err error) {
		switch {
		case err != nil:
			a.notify("无法显示确认对话框：" + err.Error())
		case confirmed:
			a.removeServer(id)
		}
	})
}

// removeServer 删除服务器及其连接测试结果，并清理它的钥匙串密码；
// 项目引用由 store 同步清理。
func (a *App) removeServer(id string) {
	srv, ok := a.store.ServerByID(id)
	if !ok {
		return
	}
	// 删除记录前收集钥匙串引用：记录删掉后就找不到它的面板了。
	refs := []string{sshSecretRef(id)}
	for _, p := range srv.Panels {
		refs = append(refs, panelSecretRef(id, p.ID))
	}
	if !a.store.RemoveServer(id) {
		return
	}
	delete(a.remoteTests, id)
	if a.serverDraft != nil && a.serverDraft.forID == id {
		a.serverDraft = nil
	}
	a.persist()
	a.deleteSecrets(refs)
	a.router.Replace(pathWelcome)
	a.notify("已删除服务器")
}
