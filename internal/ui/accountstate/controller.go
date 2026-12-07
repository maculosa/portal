// 文件：controller.go
// 功能：账号模块的宿主契约与控制器：项目页账号引用、账号库编辑与凭据保存。
// 作者：Portal
// 日期：2026-11-09

package accountstate

import (
	"cc.banmao.portal/portal/internal/domain"
	"fmt"
	"slices"
	"strings"

	"cc.banmao.portal/portal/internal/storage"
)

// Host 是账号模块对宿主（shell 层 App）的能力契约。
// 模块只依赖接口，不反向引用 shell。
type Host interface {
	// AccountByID 返回账号的只读视图。
	AccountByID(id string) (*domain.Account, bool)
	// Accounts 返回全部账号。
	Accounts() []domain.Account
	// AddAccount 新增账号。
	AddAccount(acc domain.Account)
	// UpdateAccount 就地修改账号。
	UpdateAccount(id string, fn func(*domain.Account)) bool
	// RemoveAccount 删除账号（store 一并清理各项目引用）。
	RemoveAccount(id string) bool
	// AddAccountRef 让项目引用账号。
	AddAccountRef(projectID, accountID string) bool
	// RemoveAccountRef 移除项目对账号的引用。
	RemoveAccountRef(projectID, accountID string) bool
	// AccountRef 返回项目引用上账号的记录（含子目录）。
	AccountRef(projectID, accountID string) (*domain.ProjectAccount, bool)
	// AccountRefCount 返回引用了该账号的项目数。
	AccountRefCount(id string) int
	// PinAccount 置顶账号。
	PinAccount(id string) bool
	// UnpinAccount 取消置顶。
	UnpinAccount(id string) bool
	// SetAccountGroup 移动账号到分组；空分组名表示移出分组。
	SetAccountGroup(id, group string) bool
	// RenameAccountGroup 重命名正在使用的分组。
	RenameAccountGroup(oldName, newName string) bool
	// DissolveAccountGroup 解散分组，返回被移出的账号数。
	DissolveAccountGroup(name string) int
	// Projects 返回全部项目。
	Projects() []domain.Project
	// Servers 返回全部服务器。
	Servers() []domain.Server
	// ServerByID 返回服务器的只读视图。
	ServerByID(id string) (*domain.Server, bool)
	// Persist 尽力把内存数据写盘。
	Persist() bool
	// NotifySuccess 弹成功提示。
	NotifySuccess(msg string)
	// NotifyError 弹错误提示。
	NotifyError(msg string)
	// AskConfirm 弹二次确认（确认后执行 onOK）。
	AskConfirm(title, message, okLabel string, onOK func())
	// VaultLocked 报告密码库是否锁定。
	VaultLocked() bool
	// WithVaultUnlocked 在解锁后执行 fn；锁定态先弹解锁层（挂在主窗口）。
	WithVaultUnlocked(what string, fn func())
	// WritePasswords 把本次保存的密码写入钥匙串（clear 语义由宿主按「草稿已随保存丢弃」处理）。
	WritePasswords(writes []PasswordWrite, okMsg, failHint string)
	// DeleteSecrets 删除钥匙串里的若干引用（失败只提示）。
	DeleteSecrets(refs []string)
	// OpenAccountURL 打开账号域名；由宿主按设置决定用系统浏览器还是应用内窗口。
	OpenAccountURL(id string)
	// CurrentAccountID 返回当前路由所在账号的 ID；不在账号详情页时返回空串。
	CurrentAccountID() string
	// PushAccount 推进到某个账号的详情路由。
	PushAccount(id string)
	// PushNewAccount 推进到新建账号路由。
	PushNewAccount()
	// ReplaceAccount 替换到某个账号的详情路由。
	ReplaceAccount(id string)
	// ReplaceAccountsHome 替换到账号模块的落地页路由。
	ReplaceAccountsHome()
}

// PasswordWrite 是本次保存要写入钥匙串的一项密码。
// 成员：Ref 钥匙串引用名；Password 密码明文（只在内存里）；What 提示用的名字。
type PasswordWrite struct {
	Ref      string
	Password string
	What     string
}

// Controller 持有账号模块的会话状态并处理全部账号 / 引用流程。
// 成员：host 宿主能力；states 项目 ID → 账号页状态；lib 账号库会话状态。
type Controller struct {
	host   Host
	states map[string]*State
	lib    LibState
}

// NewController 组装账号控制器。
//
// 参数：
//   - h：宿主能力实现。
//
// 返回：账号控制器。
func NewController(h Host) *Controller {
	return &Controller{host: h, states: map[string]*State{}}
}

// StateOf 返回项目的账号页状态，必要时创建。
//
// 参数：
//   - id：项目 ID。
//
// 返回：状态指针。
func (c *Controller) StateOf(id string) *State {
	if s := c.states[id]; s != nil {
		return s
	}
	s := &State{}
	c.states[id] = s
	return s
}

// Lib 返回账号库模块的会话状态指针（视图与测试直接读写）。
//
// 返回：状态指针。
func (c *Controller) Lib() *LibState { return &c.lib }

// Reset 重置会话状态（从云端恢复后调用：草稿与选中项可能指向已不存在的数据）。
func (c *Controller) Reset() {
	c.states = map[string]*State{}
	c.lib = LibState{}
}

// resolveServer 把已存账号的服务器 ID 解析成草稿初值：
// 未指定与已移除都回落为「不指定」，已移除时置提示标记（保存即清掉悬空引用）。
func (c *Controller) resolveServer(serverID string) (id, label string, missing bool) {
	if serverID == "" {
		return "", ServerNone, false
	}
	if srv, ok := c.host.ServerByID(serverID); ok {
		return serverID, srv.Name, false
	}
	return "", ServerNone, true
}

// ServerOptions 返回服务器下拉的选项与对应 ID：首项是「不指定」，
// 之后是全局服务器库里的全部服务器（含未被任何项目引用的）。
// 同名服务器在回映射时取先出现的匹配（显示名与代码互为映射，与面板类型同一做法）。
//
// 返回：选项文本与对应 ID（首位是「不指定」/空串）。
func (c *Controller) ServerOptions() (labels, ids []string) {
	labels, ids = []string{ServerNone}, []string{""}
	for _, srv := range c.host.Servers() {
		labels = append(labels, srv.Name)
		ids = append(ids, srv.ID)
	}
	return labels, ids
}

// DraftOf 把已存账号转成编辑草稿（含迁移凭据的旧钥匙串引用名）。
//
// 参数：
//   - acc：已存账号。
//
// 返回：编辑草稿。
func (c *Controller) DraftOf(acc domain.Account) *Draft {
	d := &Draft{ID: acc.ID, Name: acc.Name, URL: acc.URL, Group: acc.Group}
	d.ServerID, d.ServerLabel, d.ServerMissing = c.resolveServer(acc.ServerID)
	for _, cred := range acc.Credentials {
		d.Credentials = append(d.Credentials, CredentialDraft{
			ID: cred.ID, Account: cred.Account, Notes: cred.Notes, SecretRef: cred.SecretRef,
		})
	}
	return d
}

// BeginCreate 进入新建账号的编辑态（保存时自动引用本项目）。
//
// 参数：
//   - projectID：项目 ID。
func (c *Controller) BeginCreate(projectID string) {
	c.StateOf(projectID).Edit = NewDraft()
}

// BeginEdit 进入已有账号的编辑态（草稿是副本，取消即丢弃）。
//
// 参数：
//   - projectID：项目 ID；
//   - accountID：账号 ID。
func (c *Controller) BeginEdit(projectID, accountID string) {
	acc, ok := c.host.AccountByID(accountID)
	if !ok {
		return
	}
	c.StateOf(projectID).Edit = c.DraftOf(*acc)
}

// CancelEdit 退出编辑态，丢弃草稿。
//
// 参数：
//   - projectID：项目 ID。
func (c *Controller) CancelEdit(projectID string) {
	c.StateOf(projectID).Edit = nil
}

// Save 保存项目页签的编辑草稿到全局账号库；新建的账号自动被本项目引用。
// 密码库锁定且草稿里有待写密码时先弹解锁，解锁后重走一遍保存。
//
// 参数：
//   - projectID：项目 ID。
func (c *Controller) Save(projectID string) {
	s := c.StateOf(projectID)
	if s.Edit == nil {
		return
	}
	if c.host.VaultLocked() && DraftHasPassword(*s.Edit) {
		c.host.WithVaultUnlocked("保存账号密码", func() { c.Save(projectID) })
		return
	}
	acc, ok := c.SaveDraft(*s.Edit, projectID)
	if !ok {
		return
	}
	s.Selected, s.Edit = acc.ID, nil
}

// DraftDirty 报告账号草稿是否与库里已存的账号不一致。
// 库里没有这个 ID（新建）永远视为有改动；已存账号按「保存后的形态」比较
// 服务名 / 域名 / 服务器与凭据集合，另外待写入的密码也算改动（它随保存进钥匙串）。
//
// 参数：
//   - d：账号草稿。
//
// 返回：有未保存改动时为 true。
func (c *Controller) DraftDirty(d *Draft) bool {
	acc, ok := c.host.AccountByID(d.ID)
	if !ok {
		return true
	}
	if DraftHasPassword(*d) {
		return true
	}
	if strings.TrimSpace(d.Name) != acc.Name || strings.TrimSpace(d.URL) != acc.URL ||
		domain.NormalizeAccountGroup(d.Group) != domain.NormalizeAccountGroup(acc.Group) ||
		d.ServerID != acc.ServerID {
		return true
	}
	return !SameCredentials(BuildFromDraft(*d).Credentials, acc.Credentials)
}

// SaveDraft 把草稿落盘到全局账号库，并处理钥匙串写入与清理；服务名为空时拒绝。
// ensureRefProject 非空时保证该项目引用这个账号（项目页新建时自动引用本项目）。
// 返回保存后的账号与是否成功；失败不回滚字段，只给可读提示。
//
// 参数：
//   - d：账号草稿；
//   - ensureRefProject：需要保证引用本账号的项目 ID（可空）。
//
// 返回：保存后的账号与是否成功。
func (c *Controller) SaveDraft(d Draft, ensureRefProject string) (domain.Account, bool) {
	d.Name = strings.TrimSpace(d.Name)
	d.URL = strings.TrimSpace(d.URL)
	if d.Name == "" {
		c.host.NotifyError("服务名不能为空")
		return domain.Account{}, false
	}
	acc := BuildFromDraft(d)

	var old domain.Account
	existed := false
	if cur, ok := c.host.AccountByID(acc.ID); ok {
		old, existed = *cur, true // 先留一份旧值，供清理被移除凭据的钥匙串项
		acc.PinnedAt = old.PinnedAt
		c.host.UpdateAccount(acc.ID, func(x *domain.Account) { *x = acc })
	} else {
		c.host.AddAccount(acc)
	}
	if ensureRefProject != "" {
		c.host.AddAccountRef(ensureRefProject, acc.ID)
	}
	c.host.Persist()

	// 被移除的凭据：钥匙串项一并清理（失败只提示，不阻断保存）。
	if existed {
		var removed []string
		for _, cred := range old.Credentials {
			if !slices.ContainsFunc(acc.Credentials, func(n domain.Credential) bool { return n.ID == cred.ID }) {
				removed = append(removed, cred.SecretRefName())
			}
		}
		c.host.DeleteSecrets(removed)
	}

	// 逐条写入非空密码（草稿已随保存丢弃，宿主按无草稿处理）；
	// 失败时提示重新编辑保存。
	var writes []PasswordWrite
	for i, cred := range d.Credentials {
		if cred.Password == "" {
			continue
		}
		writes = append(writes, PasswordWrite{
			Ref:      domain.Credential{ID: cred.ID, SecretRef: cred.SecretRef}.SecretRefName(),
			Password: cred.Password,
			What:     CredentialWhat(acc.Name, cred.Account, i),
		})
	}
	c.host.WritePasswords(writes, "已保存账号："+acc.Name, "；密码未保存，请重新编辑并保存")
	return acc, true
}

// AskRemoveCredential 从表单移除一条凭据前二次确认；保存后才真正生效。
//
// 参数：
//   - d：当前账号草稿；
//   - index：要移除的凭据下标。
func (c *Controller) AskRemoveCredential(d *Draft, index int) {
	c.host.AskConfirm("移除凭据", fmt.Sprintf("确定从表单移除凭据 %d 吗？保存后生效。", index+1), "移除", func() {
		if index < 0 || index >= len(d.Credentials) {
			return
		}
		d.Credentials = slices.Delete(d.Credentials, index, index+1)
		c.host.NotifySuccess("已从表单移除，保存后生效")
	})
}

// UnreferencedAccounts 返回全局库里还没有被本项目引用的账号。
//
// 参数：
//   - p：项目。
//
// 返回：未引用的账号列表。
func (c *Controller) UnreferencedAccounts(p *domain.Project) []domain.Account {
	var out []domain.Account
	for _, acc := range c.host.Accounts() {
		if !slices.ContainsFunc(p.Accounts, func(r domain.ProjectAccount) bool { return r.AccountID == acc.ID }) {
			out = append(out, acc)
		}
	}
	return out
}

// AddRef 让项目引用一个账号，成功后落盘并提示；失败返回空串。
//
// 参数：
//   - projectID：项目 ID；
//   - accountID：账号 ID。
//
// 返回：提示用的账号名；失败时为空串。
func (c *Controller) AddRef(projectID, accountID string) string {
	name := accountID
	if acc, ok := c.host.AccountByID(accountID); ok {
		name = acc.Name
	}
	if !c.host.AddAccountRef(projectID, accountID) {
		return ""
	}
	c.host.Persist()
	c.host.NotifySuccess("已引用账号：" + name)
	return name
}

// ProjectAccount 把项目里的一个引用解析成账号与引用本身；账号已移除时返回 false。
//
// 参数：
//   - p：项目；
//   - accountID：账号 ID。
//
// 返回：账号、引用与是否解析成功。
func (c *Controller) ProjectAccount(p *domain.Project, accountID string) (domain.Account, domain.ProjectAccount, bool) {
	ref, ok := ProjectAccountRef(p, accountID)
	if !ok {
		return domain.Account{}, domain.ProjectAccount{}, false
	}
	acc, ok := c.host.AccountByID(accountID)
	if !ok {
		return domain.Account{}, domain.ProjectAccount{}, false
	}
	return *acc, ref, true
}

// AskRemoveRef 移除项目对账号的引用；引用上带子目录时先确认。
//
// 参数：
//   - projectID：项目 ID；
//   - acc：账号；
//   - ref：项目对账号的引用。
func (c *Controller) AskRemoveRef(projectID string, acc domain.Account, ref domain.ProjectAccount) {
	if strings.TrimSpace(ref.Dir) != "" {
		c.host.AskConfirm("移除引用", "「"+acc.Name+"」在本项目还有子目录配置（"+ref.Dir+"），移除引用会一并丢弃。", "移除", func() {
			c.RemoveRef(projectID, acc.ID, acc.Name)
		})
		return
	}
	c.RemoveRef(projectID, acc.ID, acc.Name)
}

// RemoveRef 去掉项目对账号的引用并复位相关状态；name 用于提示文案。
//
// 参数：
//   - projectID：项目 ID；
//   - accountID：账号 ID；
//   - name：提示文案里的账号名。
func (c *Controller) RemoveRef(projectID, accountID, name string) {
	if !c.host.RemoveAccountRef(projectID, accountID) {
		return
	}
	c.host.Persist()
	s := c.StateOf(projectID)
	if s.Selected == accountID {
		s.Selected = ""
	}
	if s.Edit != nil && s.Edit.ID == accountID {
		s.Edit = nil
	}
	c.host.NotifySuccess("已移除引用：" + name)
}

// Exists 报告这个 ID 是否已经是库里的账号（用于区分新建草稿与编辑草稿）。
//
// 参数：
//   - id：账号 ID。
//
// 返回：已存在时为 true。
func (c *Controller) Exists(id string) bool {
	_, ok := c.host.AccountByID(id)
	return ok
}

// OpenURL 打开账号的域名；没有域名时忽略（菜单项与按钮同时禁用）。
// 实际用浏览器还是应用内窗口由宿主的设置决定。
//
// 参数：
//   - id：账号 ID。
func (c *Controller) OpenURL(id string) {
	acc, ok := c.host.AccountByID(id)
	if !ok || strings.TrimSpace(acc.URL) == "" {
		return
	}
	c.host.OpenAccountURL(id)
}

// Edit 切到该账号并进入编辑态（右键菜单里编辑的未必是当前选中的账号）。
//
// 参数：
//   - id：账号 ID。
func (c *Controller) Edit(id string) {
	if c.host.CurrentAccountID() != id {
		c.host.PushAccount(id)
	}
	c.BeginLibEdit(id)
}

// Duplicate 以某个账号为模板复制为新账号：登记来源并跳到「新建账号」页，
// 由该页接成预填草稿（见 TakeDuplicateDraft）；按保存才落库，Esc 取消等于放弃复制。
//
// 不在这里直接把草稿落进 LibState.Draft：快捷键是在页面构建中途触发的，
// 本帧随后的「切到别的账号丢弃过期草稿」会把这份新 ID 的草稿一起清掉。
//
// 参数：
//   - id：来源账号 ID。
func (c *Controller) Duplicate(id string) {
	if _, ok := c.host.AccountByID(id); !ok {
		return
	}
	c.lib.DuplicateFrom = id
	c.lib.Draft = nil
	c.lib.RefAdding = false
	c.host.PushNewAccount()
}

// TakeDuplicateDraft 返回新建分支要用的草稿：有「复制为新账号」的待办来源时按它
// 预填（并消费来源），来源已不存在或本来就没有时返回一份空白草稿。
//
// 返回：新建页要接的草稿。
func (c *Controller) TakeDuplicateDraft() *Draft {
	from := c.lib.DuplicateFrom
	c.lib.DuplicateFrom = ""
	acc, ok := c.host.AccountByID(from)
	if from == "" || !ok {
		return NewDraft()
	}
	return c.duplicateDraft(*acc)
}

// duplicateDraft 把账号投影成「复制为新账号」的草稿：服务名（保持原名）、域名、
// 关联服务器、凭据的登录账号与备注；账号 ID 与凭据 ID 全部换新、密码留空、
// SecretRef 清空——钥匙串引用按凭据 ID 推导，沿用旧值会让两个账号共用同一条钥匙串条目。
//
// 参数：
//   - acc：来源账号。
//
// 返回：预填草稿。
func (c *Controller) duplicateDraft(acc domain.Account) *Draft {
	d := &Draft{ID: storage.NewID(), Name: acc.Name, URL: acc.URL, Group: acc.Group}
	d.ServerID, d.ServerLabel, d.ServerMissing = c.resolveServer(acc.ServerID)
	for _, cred := range acc.Credentials {
		d.Credentials = append(d.Credentials, CredentialDraft{
			ID: storage.NewID(), Account: cred.Account, Notes: cred.Notes,
		})
	}
	return d
}

// TogglePin 切换账号的置顶状态并提示；置顶会把它排到列表最前（置顶区首位）。
//
// 名字先取好：PinAccount 会把账号移到库首，切片一变 AccountByID 拿到的指针就失效了。
//
// 参数：
//   - id：账号 ID。
func (c *Controller) TogglePin(id string) {
	acc, ok := c.host.AccountByID(id)
	if !ok {
		return
	}
	name, pinned := acc.Name, !acc.PinnedAt.IsZero()
	if !pinned {
		if c.host.PinAccount(id) {
			c.host.Persist()
			c.host.NotifySuccess("已置顶：" + name)
		}
		return
	}
	if c.host.UnpinAccount(id) {
		c.host.Persist()
		c.host.NotifySuccess("已取消置顶：" + name)
	}
}

// MoveToGroup 把账号移入指定分组，并取消置顶使其立即进入普通分组。
// group 为空时表示移到未分组；名称会去除首尾空白。账号或分组名无效时返回 false。
//
// 参数：
//   - accountID：账号 ID；
//   - group：目标分组名，空串表示未分组。
//
// 返回：账号存在且更新成功时为 true。
func (c *Controller) MoveToGroup(accountID, group string) bool {
	group = domain.NormalizeAccountGroup(group)
	if group == domain.AccountUngroupedTitle {
		group = ""
	}
	if _, ok := c.host.AccountByID(accountID); !ok {
		return false
	}
	if !c.host.SetAccountGroup(accountID, group) {
		return false
	}
	c.host.UnpinAccount(accountID)
	c.host.Persist()
	label := group
	if label == "" {
		label = domain.AccountUngroupedTitle
	}
	c.host.NotifySuccess("已移动到分组：" + label)
	return true
}

// BeginNewGroup 打开「新建分组」弹层；提交后把 accountID 移入新分组。
//
// 参数：
//   - accountID：待移动的账号 ID。
func (c *Controller) BeginNewGroup(accountID string) {
	c.lib.GroupPrompt = GroupPrompt{Open: true, AccountID: accountID}
}

// BeginRenameGroup 打开分组重命名弹层，并填入当前名称。
//
// 参数：
//   - name：原分组名，不能为空。
func (c *Controller) BeginRenameGroup(name string) {
	name = domain.NormalizeAccountGroup(name)
	if name == "" || name == domain.AccountUngroupedTitle {
		return
	}
	c.lib.GroupPrompt = GroupPrompt{Open: true, Renaming: true, Source: name, Name: name}
}

// CloseGroupPrompt 关闭分组命名弹层并清空草稿与错误。
func (c *Controller) CloseGroupPrompt() {
	c.lib.GroupPrompt = GroupPrompt{}
}

// SubmitGroupPrompt 校验并提交分组命名弹层。
// 新建模式在成功后移动登记的账号；重命名模式同步更新组内全部账号。
// 名称为空、使用保留名或与已有分组重名时，只在弹层内显示错误，不关闭弹层。
func (c *Controller) SubmitGroupPrompt() {
	prompt := &c.lib.GroupPrompt
	trimmed := strings.TrimSpace(prompt.Name)
	if trimmed == "" {
		prompt.Err = "分组名不能为空"
		return
	}
	if trimmed == domain.AccountUngroupedTitle {
		prompt.Err = "「" + domain.AccountUngroupedTitle + "」是内置分组名，请换一个"
		return
	}
	name := domain.NormalizeAccountGroup(trimmed)
	if prompt.Renaming && name == domain.NormalizeAccountGroup(prompt.Source) {
		c.CloseGroupPrompt()
		return
	}
	if slices.Contains(domain.AccountGroupNames(c.host.Accounts()), name) {
		prompt.Err = "分组名已存在：" + name
		return
	}
	if prompt.Renaming {
		if !c.host.RenameAccountGroup(prompt.Source, name) {
			prompt.Err = "分组不存在或名称不可用"
			return
		}
		c.host.Persist()
		c.host.NotifySuccess("分组已重命名为：" + name)
		c.CloseGroupPrompt()
		return
	}
	accountID := prompt.AccountID
	c.CloseGroupPrompt()
	c.MoveToGroup(accountID, name)
}

// AskDissolveGroup 二次确认后解散分组；账号、项目引用与密码均保留。
//
// 参数：
//   - name：要解散的分组名。
func (c *Controller) AskDissolveGroup(name string) {
	name = domain.NormalizeAccountGroup(name)
	if name == "" || name == domain.AccountUngroupedTitle {
		return
	}
	count := 0
	for _, acc := range c.host.Accounts() {
		if domain.NormalizeAccountGroup(acc.Group) == name {
			count++
		}
	}
	if count == 0 {
		return
	}
	c.host.AskConfirm("解散分组", "确定解散分组「"+name+"」吗？"+
		fmt.Sprintf("组内 %d 个账号会移到未分组，账号、项目引用和密码都不会删除。", count),
		"解散", func() {
			n := c.host.DissolveAccountGroup(name)
			if n == 0 {
				return
			}
			c.host.Persist()
			c.host.NotifySuccess("已解散分组：" + name)
		})
}

// BeginLibEdit 进入全局页的编辑态（草稿是副本，取消即丢弃）。
//
// 参数：
//   - accountID：账号 ID。
func (c *Controller) BeginLibEdit(accountID string) {
	acc, ok := c.host.AccountByID(accountID)
	if !ok {
		return
	}
	c.lib.Draft = c.DraftOf(*acc)
	c.lib.RefAdding = false
}

// CancelLibEdit 退出编辑态，丢弃草稿；在新建页取消时回到第一个账号
// （没有任何账号时留在空表单上，等价于清空重填）。
//
// 参数：
//   - id：路由上的账号 ID（"new" 表示新建页）。
func (c *Controller) CancelLibEdit(id string) {
	c.lib.Draft = nil
	c.lib.RefAdding = false
	if id == "new" {
		if accounts := c.host.Accounts(); len(accounts) > 0 {
			c.host.ReplaceAccount(accounts[0].ID)
		}
	}
}

// SaveLib 保存全局页的编辑草稿；新建保存后切到该账号的详情页。
// 密码库锁定且草稿里有待写密码时先弹解锁，解锁后重走一遍保存。
//
// 参数：
//   - id：路由上的账号 ID（"new" 表示新建页）。
func (c *Controller) SaveLib(id string) {
	if c.lib.Draft == nil {
		return
	}
	if c.host.VaultLocked() && DraftHasPassword(*c.lib.Draft) {
		c.host.WithVaultUnlocked("保存账号密码", func() { c.SaveLib(id) })
		return
	}
	acc, ok := c.SaveDraft(*c.lib.Draft, "")
	if !ok {
		return
	}
	c.lib.Draft, c.lib.RefAdding = nil, false
	if id == "new" {
		c.host.ReplaceAccount(acc.ID)
	}
}

// AskDeleteLib 二次确认后删除账号；文案说明被引用的项目数与钥匙串清理。
//
// 参数：
//   - accountID：账号 ID。
func (c *Controller) AskDeleteLib(accountID string) {
	acc, ok := c.host.AccountByID(accountID)
	if !ok {
		return
	}
	message := "确定删除账号「" + acc.Name + "」吗？"
	if n := c.host.AccountRefCount(accountID); n > 0 {
		message += fmt.Sprintf("它被 %d 个项目引用，这些引用会一并移除。", n)
	}
	if n := len(acc.Credentials); n > 0 {
		message += fmt.Sprintf("它的 %d 条凭据密码会一并从钥匙串删除。", n)
	}
	c.host.AskConfirm("删除账号", message, "删除", func() {
		c.DeleteLib(accountID)
	})
}

// DeleteLib 从全局库删除账号（所有项目里的引用由 store 一并清理），
// 同步清理凭据的钥匙串项；正在查看这个账号时回到账号模块的落地页。
//
// 参数：
//   - accountID：账号 ID。
func (c *Controller) DeleteLib(accountID string) {
	acc, ok := c.host.AccountByID(accountID)
	if !ok {
		return
	}
	name, creds := acc.Name, slices.Clone(acc.Credentials)
	if !c.host.RemoveAccount(accountID) {
		return
	}
	if c.lib.Draft != nil && c.lib.Draft.ID == accountID {
		c.lib.Draft = nil
	}
	c.host.Persist()
	refs := make([]string, 0, len(creds))
	for _, cred := range creds {
		refs = append(refs, cred.SecretRefName())
	}
	c.host.DeleteSecrets(refs)
	c.host.NotifySuccess("已删除账号：" + name)
	if c.host.CurrentAccountID() == accountID {
		c.host.ReplaceAccountsHome()
	}
}

// RefViews 返回引用了某账号的项目与引用，保持项目清单顺序。
//
// 参数：
//   - accountID：账号 ID。
//
// 返回：关联项目行。
func (c *Controller) RefViews(accountID string) []RefView {
	var out []RefView
	for _, p := range c.host.Projects() {
		for _, ref := range p.Accounts {
			if ref.AccountID == accountID {
				out = append(out, RefView{Project: p, Ref: ref})
			}
		}
	}
	return out
}

// ProjectsWithoutRef 返回还没有引用某账号的项目。
//
// 参数：
//   - accountID：账号 ID。
//
// 返回：未引用该账号的项目列表。
func (c *Controller) ProjectsWithoutRef(accountID string) []domain.Project {
	var out []domain.Project
	for _, p := range c.host.Projects() {
		if !slices.ContainsFunc(p.Accounts, func(r domain.ProjectAccount) bool { return r.AccountID == accountID }) {
			out = append(out, p)
		}
	}
	return out
}
