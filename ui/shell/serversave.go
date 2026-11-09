// 文件：serversave.go
// 功能：服务器草稿的保存、校验、删除、置顶与引用查询。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"portal/internal/storage"
)

// serverActions 构建常驻底部的动作条：右侧未保存指示与保存 / 取消；
// 顶部细分线铺满窗宽，把它与限宽居中的滚动内容分隔开。删除服务器已收进页头 ⋯，
// 底栏不再放破坏性按钮。只有存在未保存改动（或正在新建）时才出现「未保存指示 + 保存」
// 这一簇：干净状态下不占位、不暗示「还有东西没保存」，取消入口始终保留。
func (a *App) serverActions(c *ui.Context, d *serverDraft, creating bool) {
	t := c.Theme()
	dirty := creating || a.serverDraftDirty(d)
	ui.Row(c).FillWidth().Padding(12, 28).Gap(8).AlignItems(ui.Center).Shrink(0).
		BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Background(t.Surface).Children(func() {
		ui.Spacer(c)
		if dirty {
			if !creating {
				ui.Text(c, "● 有未保存的更改").FontSize(12).TextColor(t.Danger).Shrink(0)
			}
			if a.primaryIconOnlyButton(c, saveIcon, actServerSave, "保存",
				"保存这台服务器的配置").Key("server-save").Clicked() {
				a.saveServer(d)
			}
		}
		if a.iconOnlyButton(c, closeIcon, "", "取消", "放弃修改并返回服务器列表").
			Key("server-cancel").Clicked() {
			a.cancelServerEdit(creating)
		}
	})
}

// serverDraftDirty 报告编辑中的草稿是否与已存数据不一致；仅编辑已有服务器时判定。
// 比较名称 / IP / 端口 / 用户 / 远端目录 / 备注与面板集合；密码草稿非空也算改动
// （它随「保存」写入钥匙串，未保存就丢弃）。
func (a *App) serverDraftDirty(d *serverDraft) bool {
	if d.forID == "new" {
		return false
	}
	srv, ok := a.store.ServerByID(d.forID)
	if !ok {
		return false
	}
	if d.SSHPassword != "" {
		return true
	}
	for i := range d.Panels {
		if d.Panels[i].Password != "" {
			return true
		}
	}
	if strings.TrimSpace(d.Name) != srv.Name || strings.TrimSpace(d.Host) != srv.Host ||
		strings.TrimSpace(d.User) != srv.User || strings.TrimSpace(d.Dir) != srv.Dir ||
		strings.TrimSpace(d.Notes) != srv.Notes {
		return true
	}
	if port, err := parsePort(d.Port); err != nil || port != srv.Port {
		return true
	}
	if strings.TrimSpace(d.Vendor) != srv.Vendor || strings.TrimSpace(d.Region) != srv.Region ||
		strings.TrimSpace(d.Company) != srv.Company {
		return true
	}
	if !slices.Equal(normalizeServerTags(d.Tags), srv.Tags) ||
		normalizeServerSpec(d.Spec) != srv.Spec {
		return true
	}
	if serverStatusCode(d.Status) != normalizeServerStatus(srv.Status) {
		return true
	}
	return !samePanelDrafts(d.Panels, srv.Panels)
}

// removeServerHint 返回删除服务器的后果说明：没有引用时只说明钥匙串。
func (a *App) removeServerHint(serverID string) string {
	refs := len(a.referringProjects(serverID))
	if refs == 0 {
		return "会清理钥匙串里的密码"
	}
	return fmt.Sprintf("会清理 %d 个项目的引用与钥匙串里的密码", refs)
}

// saveServer 校验并把草稿写入全局库，随后把非空的密码写入钥匙串；
// 新建成功后跳到该服务器的页面，被删掉的面板会同步清理它的钥匙串项。
func (a *App) saveServer(d *serverDraft) {
	d.Name = strings.TrimSpace(d.Name)
	d.Host = strings.TrimSpace(d.Host)
	d.User = strings.TrimSpace(d.User)
	d.Dir = strings.TrimSpace(d.Dir)
	d.Notes = strings.TrimSpace(d.Notes)
	d.Vendor = strings.TrimSpace(d.Vendor)
	d.Region = strings.TrimSpace(d.Region)
	d.Company = strings.TrimSpace(d.Company)
	d.Tags = normalizeServerTags(d.Tags)
	d.Spec = normalizeServerSpec(d.Spec)
	d.Status = serverStatusName(serverStatusCode(d.Status)) // 显示名规范化后再转代码
	if d.Host == "" {
		a.notifyError("IP 不能为空")
		return
	}
	port, err := parsePort(d.Port)
	if err != nil {
		a.notifyError(err.Error())
		return
	}
	if d.Name == "" {
		d.Name = d.Host
	}
	panels := normalizePanels(d)

	// 带密码保存时受解锁门禁保护：锁定态先弹层，解锁后重新走一遍保存。
	if a.vaultLocked() && serverDraftHasPassword(d) {
		a.withUnlocked(vaultOriginMain, "保存服务器密码", func() { a.saveServer(d) })
		return
	}

	if d.forID == "new" {
		srv := a.store.AddServer(storage.Server{
			Name: d.Name, Host: d.Host, Port: port, User: d.User, Dir: d.Dir,
			Notes: d.Notes, Panels: panels,
			Vendor: d.Vendor, Region: d.Region, Company: d.Company,
			Tags: d.Tags, Spec: d.Spec, Status: serverStatusCode(d.Status),
		})
		id := srv.ID
		a.persist()
		a.serverDraft = nil // 按已存数据重新装载，草稿归属新 ID
		a.router.Replace(serverRoute(id))
		a.writeSecretUpdates(d, id, nil)
		return
	}

	removed := a.removedPanelIDs(d)
	a.store.UpdateServer(d.forID, func(srv *storage.Server) {
		srv.Name, srv.Host, srv.Port, srv.User, srv.Dir = d.Name, d.Host, port, d.User, d.Dir
		srv.Notes, srv.Panels = d.Notes, panels
		srv.Vendor, srv.Region, srv.Company = d.Vendor, d.Region, d.Company
		srv.Tags, srv.Spec, srv.Status = d.Tags, d.Spec, serverStatusCode(d.Status)
	})
	a.persist()
	a.writeSecretUpdates(d, d.forID, removed)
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
			ref: storage.SSHSecretRef(serverID), password: d.SSHPassword, what: sshSecretWhat,
			clear: func() { d.SSHPassword = "" },
		})
	}
	for i := range d.Panels {
		p := &d.Panels[i]
		if p.Password == "" {
			continue
		}
		writes = append(writes, secretWrite{
			ref: storage.PanelSecretRef(serverID, p.ID), password: p.Password,
			what:  panelSecretWhat(*p),
			clear: func() { p.Password = "" },
		})
	}
	if len(removedPanels) > 0 {
		refs := make([]string, 0, len(removedPanels))
		for _, id := range removedPanels {
			refs = append(refs, storage.PanelSecretRef(serverID, id))
		}
		a.deleteSecrets(refs)
	}
	a.saveSecrets(d, writes)
}

// serverDraftHasPassword 报告服务器草稿里是否有待写入的密码。
func serverDraftHasPassword(d *serverDraft) bool {
	if d.SSHPassword != "" {
		return true
	}
	for _, p := range d.Panels {
		if p.Password != "" {
			return true
		}
	}
	return false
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
func (a *App) referringProjects(serverID string) []storage.Project {
	var out []storage.Project
	projects := a.store.Projects()
	for i := range projects {
		if _, ok := projectRefOf(&projects[i], serverID); ok {
			out = append(out, projects[i])
		}
	}
	return out
}

// askRemoveServer 二次确认后删除服务器；确认框提示引用它的项目数。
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
	a.askConfirm("删除服务器", message, "删除", func() {
		a.removeServer(id)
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
	refs := []string{storage.SSHSecretRef(id)}
	for _, p := range srv.Panels {
		refs = append(refs, storage.PanelSecretRef(id, p.ID))
	}
	if !a.store.RemoveServer(id) {
		return
	}
	if a.store.RemoveServerDeploys(id) > 0 {
		a.saveDeployHistory() // 一并清理这台服务器的部署记录，避免留下孤儿数据
	}
	delete(a.remoteTests, id)
	if a.serverDraft != nil && a.serverDraft.forID == id {
		a.serverDraft = nil
	}
	a.persist()
	a.deleteSecrets(refs)
	a.router.Replace(pathWelcome)
	a.notifySuccess("已删除服务器")
}

// toggleServerPin 切换服务器的置顶状态并提示；置顶会把它排到列表最前（置顶区首位）。
func (a *App) toggleServerPin(id string) {
	srv, ok := a.store.ServerByID(id)
	if !ok {
		return
	}
	name := srv.Name
	if !srv.PinnedAt.IsZero() {
		if a.store.UnpinServer(id) {
			a.persist()
			a.notifySuccess("已取消置顶：" + name)
		}
		return
	}
	if a.store.PinServer(id) {
		a.persist()
		a.notifySuccess("已置顶：" + name)
	}
}
