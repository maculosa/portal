// 文件：ui/serverstate/controller.go
// 功能：服务器模块的处理器：表单草稿装载、保存 / 删除 / 置顶 / 面板增删，
//       以及连接测试与终端打开。模块只依赖 Host，不反向引用 shell。
// 作者：Portal
// 日期：2026-11-09

package serverstate

import (
	"cc.banmao.portal/portal/internal/domain"
	"fmt"
	"slices"
	"strings"
	"time"

	"cc.banmao.portal/portal/internal/platform/remote"
	"cc.banmao.portal/portal/internal/storage"
)

// 「测试连接」使用的固定命令与总超时（ssh 自身另有 ConnectTimeout）。
const (
	TestCommand = "echo portal-ok"
	TestTimeout = 15 * time.Second
)

// Host 是控制器依赖的宿主能力。由 ui/shell 的 App 实现。
type Host interface {
	// AsyncRun 在后台执行 work，完成（或失败）后在主线程调用 apply。
	AsyncRun(work func() error, apply func(error))
	// Invalidate 请求窗口重绘。
	Invalidate()
	// NotifySuccess 以成功样式提示一条消息。
	NotifySuccess(msg string)
	// NotifyError 以错误样式提示一条消息。
	NotifyError(msg string)
	// AskConfirm 弹出二次确认；用户确认后执行 fn。
	AskConfirm(title, message, okLabel string, fn func())
	// Persist 把数据写入磁盘，失败时提示用户并返回 false。
	Persist() bool
	// ServerByID 返回服务器的只读视图；不存在时 ok 为 false。
	ServerByID(id string) (*domain.Server, bool)
	// Servers 返回全部服务器。
	Servers() []domain.Server
	// Projects 返回全部项目。
	Projects() []domain.Project
	// AddServer 新增服务器并返回落库后的记录。
	AddServer(srv domain.Server) domain.Server
	// UpdateServer 就地修改服务器；不存在时静默忽略。
	UpdateServer(id string, fn func(*domain.Server))
	// RemoveServer 删除服务器，返回是否删除成功。
	RemoveServer(id string) bool
	// PinServer 置顶服务器，返回是否置顶成功。
	PinServer(id string) bool
	// UnpinServer 取消置顶，返回是否取消成功。
	UnpinServer(id string) bool
	// RemoveServerDeploys 删除某服务器的全部部署记录，返回删除的条数。
	RemoveServerDeploys(id string) int
	// SaveDeployHistory 把部署历史写入磁盘，失败时提示用户。
	SaveDeployHistory()
	// Remote 返回远端命令执行句柄。
	Remote() remote.RemoteRunner
	// Terminal 返回系统终端句柄。
	Terminal() remote.SSHTerminal
	// VaultLocked 报告密码库是否处于锁定态。
	VaultLocked() bool
	// WithVaultUnlocked 在解锁后执行 fn；锁定态先弹解锁层。
	WithVaultUnlocked(what string, fn func())
	// DeleteSecrets 删除钥匙串里的若干引用（失败只提示）。
	DeleteSecrets(refs []string)
	// SaveSecrets 把草稿里的密码写入钥匙串，并清理被删面板的条目。
	SaveSecrets(d *Draft, serverID string, removedPanels []string)
	// ShowServer 跳转到指定服务器的页面。
	ShowServer(id string)
	// ShowWelcome 回到欢迎页。
	ShowWelcome()
	// CanGoBack 报告路由是否可以回退。
	CanGoBack() bool
	// Back 回退一页。
	Back()
}

// Controller 管理服务器模块的草稿、页签状态与连接测试结果。
type Controller struct {
	host  Host              // 宿主能力
	draft *Draft            // 当前表单草稿；nil 表示按已存数据装载
	tabs  map[string]string // 服务器 ID → 停留页签
	tests map[string]*Test  // 服务器 ID → 最近一次连接测试
}

// NewController 创建控制器。
//
// 参数：
//   - host：宿主能力实现，通常为 *App。
//
// 返回：初始化完成的控制器。
func NewController(host Host) *Controller {
	return &Controller{
		host:  host,
		tabs:  map[string]string{},
		tests: map[string]*Test{},
	}
}

// Draft 返回当前草稿；没有草稿时为 nil。
//
// 返回：当前表单草稿。
func (c *Controller) Draft() *Draft {
	return c.draft
}

// Reset 清空全部会话状态（从云端恢复后调用）。
func (c *Controller) Reset() {
	c.draft = nil
	c.tabs = map[string]string{}
	c.tests = map[string]*Test{}
}

// DraftFor 返回指定服务器的表单草稿，必要时按已存数据装载。
// 服务器不存在时返回 nil（新建除外）。
//
// 参数：
//   - id：服务器 ID 或 "new"。
//
// 返回：表单草稿。
func (c *Controller) DraftFor(id string) *Draft {
	if d := c.draft; d != nil && d.ForID == id {
		return d
	}
	d := &Draft{ForID: id}
	if id != "new" {
		srv, ok := c.host.ServerByID(id)
		if !ok {
			return nil
		}
		d.Name, d.Host, d.User, d.Dir = srv.Name, srv.Host, srv.User, srv.Dir
		d.Notes = srv.Notes
		d.Vendor, d.Region, d.Company = srv.Vendor, srv.Region, srv.Company
		d.Tags = slices.Clone(srv.Tags) // 克隆一份：标签编辑不应直接改到已存数据
		d.Spec = srv.Spec
		d.Status = ServerStatusName(srv.Status) // 空与未知代码按「运行中」显示
		if srv.Port > 0 {
			d.Port = fmt.Sprintf("%d", srv.Port)
		}
		for _, p := range srv.Panels {
			d.Panels = append(d.Panels, PanelDraft{
				ID: p.ID, Kind: PanelKindName(p.Kind), Label: p.Label, URL: p.URL, Account: p.Account,
			})
		}
	}
	c.draft = d
	return d
}

// TabFor 返回指定服务器页当前停留的页签（默认「详情」）。
//
// 参数：
//   - id：服务器 ID。
//
// 返回：页签标识。
func (c *Controller) TabFor(id string) string {
	if tab, ok := c.tabs[id]; ok {
		return tab
	}
	return TabDetail
}

// SetTab 记录指定服务器页停留的页签：页签切换只改这份状态，不推路由。
//
// 参数：
//   - id：服务器 ID；
//   - tab：页签标识。
func (c *Controller) SetTab(id, tab string) {
	if c.tabs == nil {
		c.tabs = map[string]string{}
	}
	c.tabs[id] = tab
}

// DraftDirty 报告编辑中的草稿是否与已存数据不一致；仅编辑已有服务器时判定。
// 比较名称 / IP / 端口 / 用户 / 远端目录 / 备注、资产信息与面板集合；
// 密码草稿非空也算改动（它随「保存」写入钥匙串，未保存就丢弃）。
//
// 参数：
//   - d：服务器草稿。
//
// 返回：存在未保存改动时为 true。
func (c *Controller) DraftDirty(d *Draft) bool {
	if d.ForID == "new" {
		return false
	}
	srv, ok := c.host.ServerByID(d.ForID)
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
	if port, err := ParsePort(d.Port); err != nil || port != srv.Port {
		return true
	}
	if strings.TrimSpace(d.Vendor) != srv.Vendor || strings.TrimSpace(d.Region) != srv.Region ||
		strings.TrimSpace(d.Company) != srv.Company {
		return true
	}
	if !slices.Equal(NormalizeTags(d.Tags), srv.Tags) ||
		NormalizeSpec(d.Spec) != srv.Spec {
		return true
	}
	if ServerStatusCode(d.Status) != NormalizeServerStatus(srv.Status) {
		return true
	}
	return !samePanelDrafts(d.Panels, srv.Panels)
}

// Save 校验并把草稿写入全局库，随后把非空的密码写入钥匙串；
// 新建成功后跳到该服务器的页面，被删掉的面板会同步清理它的钥匙串项。
//
// 参数：
//   - d：待保存的服务器草稿。
func (c *Controller) Save(d *Draft) {
	d.Name = strings.TrimSpace(d.Name)
	d.Host = strings.TrimSpace(d.Host)
	d.User = strings.TrimSpace(d.User)
	d.Dir = strings.TrimSpace(d.Dir)
	d.Notes = strings.TrimSpace(d.Notes)
	d.Vendor = strings.TrimSpace(d.Vendor)
	d.Region = strings.TrimSpace(d.Region)
	d.Company = strings.TrimSpace(d.Company)
	d.Tags = NormalizeTags(d.Tags)
	d.Spec = NormalizeSpec(d.Spec)
	d.Status = ServerStatusName(ServerStatusCode(d.Status)) // 显示名规范化后再转代码
	if d.Host == "" {
		c.host.NotifyError("IP 不能为空")
		return
	}
	port, err := ParsePort(d.Port)
	if err != nil {
		c.host.NotifyError(err.Error())
		return
	}
	if d.Name == "" {
		d.Name = d.Host
	}
	panels := normalizePanels(d)

	// 带密码保存时受解锁门禁保护：锁定态先弹层，解锁后重新走一遍保存。
	if c.host.VaultLocked() && draftHasPassword(d) {
		c.host.WithVaultUnlocked("保存服务器密码", func() { c.Save(d) })
		return
	}

	if d.ForID == "new" {
		srv := c.host.AddServer(domain.Server{
			Name: d.Name, Host: d.Host, Port: port, User: d.User, Dir: d.Dir,
			Notes: d.Notes, Panels: panels,
			Vendor: d.Vendor, Region: d.Region, Company: d.Company,
			Tags: d.Tags, Spec: d.Spec, Status: ServerStatusCode(d.Status),
		})
		id := srv.ID
		c.host.Persist()
		c.draft = nil // 按已存数据重新装载，草稿归属新 ID
		c.host.ShowServer(id)
		c.host.SaveSecrets(d, id, nil)
		return
	}

	removed := c.removedPanelIDs(d)
	c.host.UpdateServer(d.ForID, func(srv *domain.Server) {
		srv.Name, srv.Host, srv.Port, srv.User, srv.Dir = d.Name, d.Host, port, d.User, d.Dir
		srv.Notes, srv.Panels = d.Notes, panels
		srv.Vendor, srv.Region, srv.Company = d.Vendor, d.Region, d.Company
		srv.Tags, srv.Spec, srv.Status = d.Tags, d.Spec, ServerStatusCode(d.Status)
	})
	c.host.Persist()
	c.host.SaveSecrets(d, d.ForID, removed)
}

// removedPanelIDs 返回已存面板里在草稿中消失的 ID（保存后要清理它们的钥匙串项）。
//
// 参数：
//   - d：服务器草稿。
//
// 返回：被移除面板的 ID 列表。
func (c *Controller) removedPanelIDs(d *Draft) []string {
	srv, ok := c.host.ServerByID(d.ForID)
	if !ok {
		return nil
	}
	var removed []string
	for _, p := range srv.Panels {
		if !slices.ContainsFunc(d.Panels, func(pd PanelDraft) bool { return pd.ID == p.ID }) {
			removed = append(removed, p.ID)
		}
	}
	return removed
}

// Cancel 放弃草稿：新建时回到上一页（或欢迎页），
// 编辑已有服务器时重新装载已存数据。
//
// 参数：
//   - creating：是否处于「新建服务器」。
func (c *Controller) Cancel(creating bool) {
	c.draft = nil
	if creating {
		if c.host.CanGoBack() {
			c.host.Back()
		} else {
			c.host.ShowWelcome()
		}
		return
	}
	c.host.Invalidate()
}

// RemoveHint 返回删除服务器的后果说明：没有引用时只说明钥匙串。
//
// 参数：
//   - serverID：服务器 ID。
//
// 返回：悬浮提示文案。
func (c *Controller) RemoveHint(serverID string) string {
	refs := len(c.Referring(serverID))
	if refs == 0 {
		return "会清理钥匙串里的密码"
	}
	return fmt.Sprintf("会清理 %d 个项目的引用与钥匙串里的密码", refs)
}

// Referring 返回引用了该服务器的项目。
//
// 参数：
//   - serverID：服务器 ID。
//
// 返回：引用该服务器的项目列表。
func (c *Controller) Referring(serverID string) []domain.Project {
	var out []domain.Project
	projects := c.host.Projects()
	for i := range projects {
		if _, ok := projectRefOf(&projects[i], serverID); ok {
			out = append(out, projects[i])
		}
	}
	return out
}

// AskRemove 二次确认后删除服务器；确认框提示引用它的项目数。
//
// 参数：
//   - id：服务器 ID。
func (c *Controller) AskRemove(id string) {
	srv, ok := c.host.ServerByID(id)
	if !ok {
		return
	}
	name := srv.Name
	refs := len(c.Referring(id))
	message := "确定删除服务器「" + name + "」吗？"
	if refs > 0 {
		message = fmt.Sprintf("有 %d 个项目正在引用「%s」，删除后这些引用会被清理。", refs, name)
	}
	c.host.AskConfirm("删除服务器", message, "删除", func() {
		c.Remove(id)
	})
}

// Remove 删除服务器及其连接测试结果，并清理它的钥匙串密码；
// 项目引用由 store 同步清理。
//
// 参数：
//   - id：服务器 ID。
func (c *Controller) Remove(id string) {
	srv, ok := c.host.ServerByID(id)
	if !ok {
		return
	}
	// 删除记录前收集钥匙串引用：记录删掉后就找不到它的面板了。
	refs := []string{domain.SSHSecretRef(id)}
	for _, p := range srv.Panels {
		refs = append(refs, domain.PanelSecretRef(id, p.ID))
	}
	if !c.host.RemoveServer(id) {
		return
	}
	if c.host.RemoveServerDeploys(id) > 0 {
		c.host.SaveDeployHistory() // 一并清理这台服务器的部署记录，避免留下孤儿数据
	}
	delete(c.tests, id)
	if c.draft != nil && c.draft.ForID == id {
		c.draft = nil
	}
	c.host.Persist()
	c.host.DeleteSecrets(refs)
	c.host.ShowWelcome()
	c.host.NotifySuccess("已删除服务器")
}

// TogglePin 切换服务器的置顶状态并提示；置顶会把它排到列表最前（置顶区首位）。
//
// 参数：
//   - id：服务器 ID。
func (c *Controller) TogglePin(id string) {
	srv, ok := c.host.ServerByID(id)
	if !ok {
		return
	}
	name := srv.Name
	if !srv.PinnedAt.IsZero() {
		if c.host.UnpinServer(id) {
			c.host.Persist()
			c.host.NotifySuccess("已取消置顶：" + name)
		}
		return
	}
	if c.host.PinServer(id) {
		c.host.Persist()
		c.host.NotifySuccess("已置顶：" + name)
	}
}

// AddPanel 追加一张空面板卡片（类型默认宝塔，ID 生成后固定）；新建的面板默认展开。
//
// 参数：
//   - d：服务器草稿。
func (c *Controller) AddPanel(d *Draft) {
	d.Panels = append(d.Panels, PanelDraft{ID: storage.NewID(), Kind: PanelKindNames[0], Expanded: true})
}

// AskRemovePanel 从草稿移除面板前二次确认；「保存」后才真正生效。
//
// 参数：
//   - d：当前服务器草稿；
//   - index：要移除的面板下标。
func (c *Controller) AskRemovePanel(d *Draft, index int) {
	name := "面板"
	if index >= 0 && index < len(d.Panels) {
		name = PanelName(d.Panels[index])
	}
	c.host.AskConfirm("移除面板", "确定从表单移除面板「"+name+"」吗？保存后生效。", "移除", func() {
		c.RemovePanel(d, index)
	})
}

// RemovePanel 从草稿里移除一张面板卡片；保存时才会清理它的钥匙串项。
//
// 参数：
//   - d：服务器草稿；
//   - index：要移除的面板下标。
func (c *Controller) RemovePanel(d *Draft, index int) {
	if index < 0 || index >= len(d.Panels) {
		return
	}
	name := PanelName(d.Panels[index])
	d.Panels = slices.Delete(d.Panels, index, index+1)
	c.host.NotifySuccess("已移除" + name + "，点「保存」后生效")
}

// TestOf 返回某台服务器最近一次连接测试结果；没有记录时为 nil。
//
// 参数：
//   - serverID：服务器 ID。
//
// 返回：测试结果。
func (c *Controller) TestOf(serverID string) *Test {
	return c.tests[serverID]
}

// TestConnection 在远端跑固定命令并记录往返耗时；结果只存在内存里。
// 同一台服务器重复触发被忽略；超时或退出码非 0 都记为失败原因。
//
// 参数：
//   - serverID：服务器 ID。
func (c *Controller) TestConnection(serverID string) {
	srv, ok := c.host.ServerByID(serverID)
	if !ok {
		return
	}
	if t := c.tests[serverID]; t != nil && t.Running {
		return
	}
	target := targetOf(srv, "")
	c.tests[serverID] = &Test{Running: true}

	var (
		elapsed time.Duration
		fail    string
	)
	c.host.AsyncRun(func() error {
		started := time.Now()
		done := make(chan string, 1) // 失败说明；空串表示成功
		session, err := c.host.Remote().Start(target, TestCommand,
			func(string) {}, // 输出不展示，只看往返与退出码
			func(code int, stopped bool) {
				if code == 0 {
					done <- ""
					return
				}
				done <- fmt.Sprintf("退出码 %d", code)
			})
		if err != nil {
			return err
		}
		select {
		case fail = <-done:
		case <-time.After(TestTimeout):
			session.Stop()
			fail = "超时未响应"
		}
		elapsed = time.Since(started)
		return nil
	}, func(err error) {
		if err != nil {
			fail = err.Error()
		}
		c.tests[serverID] = &Test{At: time.Now(), Elapsed: elapsed, Err: fail}
		if fail == "" {
			c.host.NotifySuccess("连接正常 · " + elapsedText(elapsed))
			return
		}
		c.host.NotifyError("连接失败：" + fail + "。确认 ssh 免密可用，或用「在终端中打开」输密码")
	})
}

// OpenTerminal 在终端新窗口里打开到该服务器的 ssh 会话（可输密码、可交互）。
//
// 参数：
//   - serverID：服务器 ID。
func (c *Controller) OpenTerminal(serverID string) {
	srv, ok := c.host.ServerByID(serverID)
	if !ok {
		return
	}
	if err := c.host.Terminal().OpenSSH(targetOf(srv, "")); err != nil {
		c.host.NotifyError("打开终端失败：" + err.Error())
	}
}

// targetOf 构造远端执行目标：dir 非空时覆盖服务器默认目录（项目引用优先）。
//
// 参数：
//   - srv：服务器；
//   - dir：覆盖目录；空表示用服务器默认目录。
//
// 返回：远端执行目标。
func targetOf(srv *domain.Server, dir string) remote.RemoteTarget {
	if dir == "" {
		dir = srv.Dir
	}
	return remote.RemoteTarget{Host: srv.Host, Port: srv.Port, User: srv.User, Dir: dir}
}

// projectRefOf 返回项目对某台服务器的引用。
//
// 参数：
//   - p：项目；
//   - serverID：服务器 ID。
//
// 返回：引用与是否存在。
func projectRefOf(p *domain.Project, serverID string) (domain.ProjectServer, bool) {
	for _, ref := range p.Servers {
		if ref.ServerID == serverID {
			return ref, true
		}
	}
	return domain.ProjectServer{}, false
}
