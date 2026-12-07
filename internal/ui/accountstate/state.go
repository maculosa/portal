// 文件：state.go
// 功能：账号模块的状态模型与纯逻辑：项目页状态、编辑草稿、账号库会话与文案辅助。
// 作者：Portal
// 日期：2026-11-09

package accountstate

import (
	"cc.banmao.portal/portal/internal/domain"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/storage"
)

// DefaultPaneWidth 是账号页列表的默认宽度（DIP），可拖拽调整。
const DefaultPaneWidth = 270

// 账号模块的快捷键动作 ID；键位在外壳注册。
const (
	ActionNew       = "account.new"       // 新建账号
	ActionEdit      = "account.edit"      // 编辑账号
	ActionDuplicate = "account.duplicate" // 复制为新账号
	ActionSave      = "account.save"      // 保存账号
	ActionPin       = "account.pin"       // 置顶 / 取消置顶
	ActionOpenURL   = "account.openURL"   // 打开域名
	ActionCopyURL   = "account.copyURL"   // 复制域名
	ActionRemove    = "account.remove"    // 删除账号
)

// ServerNone 是服务器下拉里「不指定」选项的文本。
const ServerNone = "不指定"

// State 是一个项目在「账号」页签的状态。
// 成员：Selected 当前选中的账号 ID；Edit 编辑态草稿（nil 为详情态）；
// RefCand 「引用已有账号」候选面板是否展开；List 账号列表；ListRow 列表选中行（每帧由 Selected 推出）。
type State struct {
	Selected string
	Edit     *Draft
	RefCand  bool
	List     ui.ListState
	ListRow  int
}

// Draft 是账号表单的编辑草稿（「账号管理」全局页与项目页签共用）。
// 账号 ID 在新建时就生成；凭据的密码只在内存里，随「保存」写入钥匙串。
// 成员：ID 稳定标识；Name 服务名（必填）；URL 域名；Credentials 登录凭据草稿；
// ServerID 指向的全局服务器（空为未指定）；ServerLabel 下拉当前显示文本；ServerMissing
// 进入编辑时原服务器已被移除（只用于提示，不落盘，保存即清掉悬空引用）。
type Draft struct {
	ID   string
	Name string
	URL  string
	// Credentials 里凭据 ID 新建时就生成（钥匙串引用与它绑定）；
	// SecretRef 为迁移数据的旧引用名，原样保留。
	Credentials []CredentialDraft
	ServerID    string
	ServerLabel string
	// Group 是账号在全局管理侧栏中的分组名；空串表示未分组。
	Group string
	// ServerMissing 记录进入编辑时指向的服务器已被移除（只用于提示，不落盘）；
	// 此时 ServerID 已回落为空，保存即清掉这条悬空引用。
	ServerMissing bool
}

// CredentialDraft 是一条登录凭据的编辑草稿。
// 成员：ID 稳定标识（钥匙串引用名按它组成）；Account 登录账号（可空）；
// Notes 一句话备注（可空，明文字段）；Password 密码草稿（非空时随「保存」写入钥匙串）；
// SecretRef 迁移数据的旧钥匙串引用名（新凭据为空）。
type CredentialDraft struct {
	ID        string
	Account   string
	Notes     string
	Password  string
	SecretRef string
}

// LibState 是「账号管理」模块的会话状态。
// 成员：Draft 编辑草稿（nil 表示按已存数据展示详情）；RefAdding 「＋ 关联项目」候选面板是否展开；
// DuplicateFrom 是「复制为新账号」待接管的来源账号 ID——快捷键在页面构建中途触发，
// 直接落 Draft 会被本帧的过期草稿清理误删，因此先登记来源、跳新建页，
// 由那里的分支接成预填草稿（见 Controller.TakeDuplicateDraft）。
type LibState struct {
	Draft         *Draft
	RefAdding     bool
	DuplicateFrom string
	// GroupPrompt 是新建 / 重命名分组的应用内弹层状态；Open 为真时显示。
	GroupPrompt GroupPrompt
}

// GroupPrompt 描述分组命名弹层。
// 成员：Open 是否打开；Renaming 是否为重命名；AccountID 为新建分组后要移动的账号；
// Source 为重命名前的分组名；Name 为输入框草稿；Err 为本次校验错误。
type GroupPrompt struct {
	Open      bool
	Renaming  bool
	AccountID string
	Source    string
	Name      string
	Err       string
}

// RefView 是「关联项目」块里的一行：项目与它的引用（含子目录）。
type RefView struct {
	Project domain.Project
	Ref     domain.ProjectAccount
}

// PaneWidth 返回设置里保存的账号列表宽度，未设置时用默认值。
//
// 参数：
//   - s：数据存储。
//
// 返回：列表宽度（DIP）。
func PaneWidth(s *storage.Store) float32 {
	if w := s.Settings().AccountPaneWidth; w > 0 {
		return w
	}
	return DefaultPaneWidth
}

// NewDraft 返回一份新的账号草稿：新 ID 与一行空白凭据。
//
// 返回：空白草稿。
func NewDraft() *Draft {
	return &Draft{
		ID: storage.NewID(), ServerLabel: ServerNone,
		Credentials: []CredentialDraft{NewCredentialDraft()},
	}
}

// NewCredentialDraft 返回一条空白凭据草稿（带新 ID）。
//
// 返回：空白凭据草稿。
func NewCredentialDraft() CredentialDraft {
	return CredentialDraft{ID: storage.NewID()}
}

// DraftHasPassword 报告账号草稿里是否有待写入的密码。
//
// 参数：
//   - d：账号草稿。
//
// 返回：存在非空密码时为 true。
func DraftHasPassword(d Draft) bool {
	for _, cred := range d.Credentials {
		if cred.Password != "" {
			return true
		}
	}
	return false
}

// SameCredentials 报告两组凭据是否等价：逐项比较 ID、账号、备注与旧钥匙串引用名。
// 顺序与保存时一致，按位比较即可。
//
// 参数：
//   - a / b：两组凭据。
//
// 返回：等价时为 true。
func SameCredentials(a, b []domain.Credential) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID || a[i].Account != b[i].Account ||
			a[i].Notes != b[i].Notes || a[i].SecretRef != b[i].SecretRef {
			return false
		}
	}
	return true
}

// BuildFromDraft 把编辑草稿转成待落盘的账号：行内账号与密码都为空即丢弃
// （只填备注的空白行同样不保存）；凭据的 SecretRef 原样保留（迁移数据的旧引用名）。
//
// 参数：
//   - d：账号草稿。
//
// 返回：待落盘的账号。
func BuildFromDraft(d Draft) domain.Account {
	acc := domain.Account{
		ID: d.ID, Name: d.Name, URL: d.URL, ServerID: d.ServerID,
		Group: domain.NormalizeAccountGroup(d.Group),
	}
	for _, cred := range d.Credentials {
		account, notes := strings.TrimSpace(cred.Account), strings.TrimSpace(cred.Notes)
		if account == "" && cred.Password == "" {
			continue
		}
		acc.Credentials = append(acc.Credentials, domain.Credential{
			ID: cred.ID, Account: account, Notes: notes, SecretRef: cred.SecretRef,
		})
	}
	return acc
}

// RefRowIndex 返回账号引用在列表里的行号；不在列表里时返回 -1。
//
// 参数：
//   - refs：项目的账号引用；
//   - accountID：要查找的账号 ID。
//
// 返回：行号；找不到或 accountID 为空时为 -1。
func RefRowIndex(refs []domain.ProjectAccount, accountID string) int {
	if accountID == "" {
		return -1
	}
	for i, ref := range refs {
		if ref.AccountID == accountID {
			return i
		}
	}
	return -1
}

// AccountValue 返回字段的展示值与缺失标记：空值返回灰字占位文案。
//
// 参数：
//   - value：字段原值；
//   - placeholder：空值时的占位文案。
//
// 返回：展示值与是否缺失。
func AccountValue(value, placeholder string) (string, bool) {
	if strings.TrimSpace(value) == "" {
		return placeholder, true
	}
	return value, false
}

// ProjectAccountRef 返回项目里指定账号的引用；未引用时返回 false。
//
// 参数：
//   - p：项目；
//   - accountID：账号 ID。
//
// 返回：引用与是否存在。
func ProjectAccountRef(p *domain.Project, accountID string) (domain.ProjectAccount, bool) {
	for _, ref := range p.Accounts {
		if ref.AccountID == accountID {
			return ref, true
		}
	}
	return domain.ProjectAccount{}, false
}

// CredentialName 返回凭据在界面上的名字：登录账号，留空时用序号（「第 2 个账号」）。
//
// 参数：
//   - accountName：登录账号；
//   - index：凭据序号（0 起始）。
//
// 返回：展示名。
func CredentialName(accountName string, index int) string {
	if name := strings.TrimSpace(accountName); name != "" {
		return name
	}
	return fmt.Sprintf("第 %d 个账号", index+1)
}

// CredentialWhat 返回凭据密码在提示里的名字，如「「前台」admin 的密码」；
// 服务名留空时省略前缀（如「admin 的密码」）。
//
// 参数：
//   - serviceName：服务名；
//   - accountName：登录账号；
//   - index：凭据序号（0 起始）。
//
// 返回：提示文案。
func CredentialWhat(serviceName, accountName string, index int) string {
	name := CredentialName(accountName, index)
	service := strings.TrimSpace(serviceName)
	if service == "" {
		return name + "的密码"
	}
	return "「" + service + "」" + name + "的密码"
}
