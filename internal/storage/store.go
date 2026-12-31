package storage

import (
	"cc.banmao.portal/portal/internal/domain"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// 文件名与备份名。
const (
	fileName   = "portal.json"
	backupName = "portal.json.bak"
)

// ErrDuplicatePath 表示已有项目占用同一路径（比较前已归一化）。
var ErrDuplicatePath = errors.New("storage: duplicate project path")

// Store 是 portal.json 与 history.json 的内存视图与持久化入口。
// 变更方法只修改内存，调用方在合适的时机调用 Save / SaveHistory 落盘。
type Store struct {
	dir           string                // 数据目录，portal.json 与历史文件所在位置
	doc           domain.Document       // 完整文档（设置 + 项目清单）
	history       historyDocument       // 任务运行历史（独立文件，见 history.go）
	deployHistory deployHistoryDocument // 部署历史（独立文件，见 deployhistory.go）
	warning       string                // Load 时的非致命问题描述，供界面提示
	dataLock      *DataLock             // App 生命周期持有的数据锁；普通加载或只读加载为空
	appLock       *AppLock              // App 存活锁，供 CLI 区分运行中的桌面程序
}

// Load 从 dir 读取 portal.json 构建 Store。
//
// 文件不存在时返回带默认值的空库；解析失败时不返回错误，而是把损坏文件
// 备份为 portal.json.bak、以空库启动，并通过 Warning 说明原因，让应用提示用户。
// 只有读取失败（如权限不足）这类无法降级的情况才返回 error。
func Load(dir string) (*Store, error) {
	s := &Store{dir: dir, doc: newDocument()}
	s.loadHistory(dir)       // 任务历史文件损坏只记提示，不影响主数据
	s.loadDeployHistory(dir) // 部署历史同上
	path := filepath.Join(dir, fileName)

	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return s, nil // 首次启动
	case err != nil:
		return nil, err
	}

	if err := json.Unmarshal(data, &s.doc); err != nil {
		s.recoverCorrupt(path, err)
		return s, nil
	}
	s.applyLoadedDocument(data)
	return s, nil
}

// LoadReadOnly 从 dir 加载 CLI 等只读调用方所需的数据。
//
// 与 Load 不同，本函数不会创建数据目录，也不会把损坏的 JSON 改名备份：
// 主数据、任务历史或部署历史读取 / 解析失败时直接返回错误，避免只读命令
// 产生任何文件系统写入。文件不存在视为空库，仍会在内存中补齐默认值与执行迁移。
//
// 参数：
//   - dir：Portal 数据目录。
//
// 返回：
//   - 加载完成的存储；主文件不存在时返回带默认设置的空库；
//   - 读取或解析失败时返回错误，且不返回可继续使用的 Store。
func LoadReadOnly(dir string) (*Store, error) {
	s := &Store{
		dir:           dir,
		doc:           newDocument(),
		history:       historyDocument{Version: HistoryVersion},
		deployHistory: deployHistoryDocument{Version: DeployHistoryVersion},
	}
	if _, _, err := readJSONFileReadOnly(filepath.Join(dir, historyFileName), &s.history); err != nil {
		return nil, fmt.Errorf("读取任务历史失败：%w", err)
	} else if s.history.Version <= 0 {
		s.history.Version = HistoryVersion
	}
	if _, _, err := readJSONFileReadOnly(filepath.Join(dir, deployHistoryFileName), &s.deployHistory); err != nil {
		return nil, fmt.Errorf("读取部署历史失败：%w", err)
	} else if s.deployHistory.Version <= 0 {
		s.deployHistory.Version = DeployHistoryVersion
	}

	path := filepath.Join(dir, fileName)
	data, missing, err := readJSONFileReadOnly(path, &s.doc)
	if err != nil {
		return nil, fmt.Errorf("读取主数据失败：%w", err)
	}
	if missing {
		return s, nil
	}
	s.applyLoadedDocument(data)
	return s, nil
}

// readJSONFileReadOnly 读取并解析一个 JSON 文件，但不做任何恢复或写盘。
//
// 参数：
//   - path：JSON 文件绝对路径；
//   - target：反序列化目标指针。
//
// 返回：
//   - data：原始文件内容，供旧版本迁移再次解码；文件不存在时为 nil；
//   - missing：文件是否不存在；
//   - err：读取或 JSON 解析错误，文件不存在不算错误。
func readJSONFileReadOnly(path string, target any) (data []byte, missing bool, err error) {
	data, err = os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, true, nil
	}
	if err != nil {
		return nil, false, err
	}
	if err := json.Unmarshal(data, target); err != nil {
		return nil, false, err
	}
	return data, false, nil
}

// applyLoadedDocument 对已成功反序列化的主文档执行内存迁移与默认值补齐。
//
// 参数：
//   - data：portal.json 原始内容，供需要二次解码的迁移使用。
func (s *Store) applyLoadedDocument(data []byte) {
	s.migrateV1(data)
	s.migrateLinkSettings(data)
	s.migrateV2(data)
	s.applyDefaults()
}

// migrateV2 把 v2 文档升级为 v3：v3 只新增可空的 workbench 对象，没有需要搬运的
// 数据，这里只把版本号写实。守卫只看「是否已经到 v3」，因此 v1（经 migrateV1 已落到 2）
// 与 v2 文件都会走到这里。
//
// 参数：
//   - data：portal.json 原始内容（本轮不需要二次解码，保留参数以便后续迁移扩展）。
func (s *Store) migrateV2(data []byte) {
	_ = data
	if s.doc.Version >= 3 {
		return
	}
	s.doc.Version = 3
}

func (s *Store) migrateLinkSettings(data []byte) {
	var doc struct {
		Settings struct {
			PanelLinksInBrowser *bool `json:"panelLinksInBrowser"`
		} `json:"settings"`
	}
	if json.Unmarshal(data, &doc) == nil && doc.Settings.PanelLinksInBrowser == nil {
		s.doc.Settings.PanelLinksInBrowser = s.doc.Settings.LinksInBrowser
	}
}

// recoverCorrupt 备份无法解析的文件并以空库继续，把原因记入 warning。
func (s *Store) recoverCorrupt(path string, cause error) {
	s.doc = newDocument()
	backup := filepath.Join(s.dir, backupName)
	if err := os.Rename(path, backup); err != nil {
		s.warning = fmt.Sprintf("portal.json 无法解析（%v），且备份失败：%v", cause, err)
		return
	}
	s.warning = fmt.Sprintf("portal.json 无法解析（%v），已备份为 %s", cause, backup)
}

// applyDefaults 补齐读取后缺失的字段，使旧文件也能正常使用。
func (s *Store) applyDefaults() {
	if s.doc.Version <= 0 {
		s.doc.Version = domain.Version
	}
	if s.doc.Projects == nil {
		s.doc.Projects = []domain.Project{}
	}
	if s.doc.Servers == nil {
		s.doc.Servers = []domain.Server{}
	}
	if s.doc.Accounts == nil {
		s.doc.Accounts = []domain.Account{}
	}
}

// legacyDocV1 只用于从 v1 文件里取回项目下的旧账号（新结构已无法表达它们）。
type legacyDocV1 struct {
	Projects []struct {
		ID       string            `json:"id"`
		Accounts []legacyAccountV1 `json:"accounts"`
	} `json:"projects"`
}

// legacyAccountV1 是 v1 里项目下的账号：含旧版单账号字段与项目级子目录。
type legacyAccountV1 struct {
	ID          string              `json:"id"`
	Name        string              `json:"name"`
	URL         string              `json:"url"`
	Account     string              `json:"account"`
	Credentials []domain.Credential `json:"credentials"`
	ServerID    string              `json:"serverId"`
	Dir         string              `json:"dir"`
}

// migrateV1 把 v1 文档升级为当前结构：项目下的账号整体提升进全局账号库，
// 项目侧改建引用（各自保留子目录）；每条凭据记下旧的钥匙串引用名（SecretRef），
// 旧密码不做任何搬运即可继续使用。v1 文件里被新结构解出的空引用整表替换，不叠加。
//
// 守卫与落版本号都写死字面量 2：文档版本已升到 3，若继续用 domain.Version 做守卫，
// v2 文件会被当成 v1 再迁移一次，把项目里的账号引用当成 v1 账号解析并整表覆盖。
func (s *Store) migrateV1(data []byte) {
	if s.doc.Version >= 2 {
		return
	}
	// 双解码：新结构已经读不出旧账号，这里再按 v1 形状读一遍同一份数据。
	var legacy legacyDocV1
	if err := json.Unmarshal(data, &legacy); err != nil {
		legacy = legacyDocV1{}
	}
	refs := make(map[string][]domain.ProjectAccount, len(legacy.Projects))
	for _, lp := range legacy.Projects {
		for _, la := range lp.Accounts {
			refs[lp.ID] = append(refs[lp.ID], domain.ProjectAccount{AccountID: la.ID, Dir: la.Dir})
			s.doc.Accounts = append(s.doc.Accounts, la.upgrade(lp.ID))
		}
	}
	for i := range s.doc.Projects {
		s.doc.Projects[i].Accounts = refs[s.doc.Projects[i].ID]
	}
	s.doc.Version = 2
}

// upgrade 把一条 v1 账号升级为全局账号：旧的单账号字段迁移成凭据
// （凭据 ID 沿用账号 ID，旧钥匙串引用继续有效），并为每条凭据记下旧引用名。
func (la legacyAccountV1) upgrade(projectID string) domain.Account {
	creds := la.Credentials
	if la.Account != "" && len(creds) == 0 {
		creds = []domain.Credential{{ID: la.ID, Account: la.Account}}
	}
	for i := range creds {
		creds[i].SecretRef = "project:" + projectID + ":account:" + creds[i].ID
	}
	return domain.Account{ID: la.ID, Name: la.Name, URL: la.URL, Credentials: creds, ServerID: la.ServerID}
}

// Save 把文档原子写入 portal.json。
//
// 写入失败返回错误且内存状态保持不变，调用方可提示用户并在下次变更时重试。
func (s *Store) Save() error {
	data, err := json.MarshalIndent(s.doc, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(s.dir, fileName), append(data, '\n'))
}

// Warning 返回 Load 期间的非致命问题描述（如损坏文件已备份），空串表示一切正常。
func (s *Store) Warning() string { return s.warning }

// Path 返回数据文件 portal.json 的绝对路径（「关于 Portal」展示与在访达中定位用）。
func (s *Store) Path() string { return filepath.Join(s.dir, fileName) }

// Dir 返回数据目录；密码库文件与 portal.json 同目录。
func (s *Store) Dir() string { return s.dir }

// Projects 返回项目清单。切片为内部数据，调用方只读、不得修改。
func (s *Store) Projects() []domain.Project { return s.doc.Projects }

// Settings 返回应用级设置。
func (s *Store) Settings() domain.Settings { return s.doc.Settings }

// SetTerminalApp 记录「在终端中打开」使用的终端应用 ID；空串回到自动。
func (s *Store) SetTerminalApp(id string) {
	s.doc.Settings.Terminal = id
}

// SetEditorApp 记录「用编辑器打开」使用的编辑器应用 ID；空串回到自动。
func (s *Store) SetEditorApp(id string) {
	s.doc.Settings.Editor = id
}

func (s *Store) SetCustomTerminals(apps []domain.ExternalApp) {
	s.doc.Settings.CustomTerminals = apps
}

func (s *Store) SetCustomEditors(apps []domain.ExternalApp) {
	s.doc.Settings.CustomEditors = apps
}

func (s *Store) SetHiddenTerminals(ids []string) {
	s.doc.Settings.HiddenTerminals = ids
}

func (s *Store) SetHiddenEditors(ids []string) {
	s.doc.Settings.HiddenEditors = ids
}

func (s *Store) SetPanelLinksInBrowser(on bool) {
	s.doc.Settings.PanelLinksInBrowser = on
}

// SetTheme 记录界面外观选择：light / dark；空串表示跟随系统。
func (s *Store) SetTheme(theme string) {
	s.doc.Settings.Theme = theme
}

func (s *Store) SetAccentColor(color string) {
	s.doc.Settings.AccentColor = color
}

// SetBackground 记录窗口背景设置；零值表示内置极光背景。
func (s *Store) SetBackground(bg domain.Background) {
	s.doc.Settings.Background = bg
}

// SetBackgroundHistory 记录最近使用的背景列表，最新的在最前。
func (s *Store) SetBackgroundHistory(history []domain.Background) {
	s.doc.Settings.BackgroundHistory = history
}

// SetMarkdownStyle 记录 Markdown 预览的显示设置；零值表示默认 Graphite 风格。
func (s *Store) SetMarkdownStyle(style domain.MarkdownStyle) {
	s.doc.Settings.Markdown = style
}

// SetNutstoreAccount 记录坚果云备份的账号（注册邮箱）；空串表示未配置。
// 应用密码不进数据文件，存在钥匙串（引用名见 NutstoreSecretRef）。
func (s *Store) SetNutstoreAccount(account string) {
	s.doc.Settings.NutstoreAccount = account
}

// SetNutstoreAutoBackup 开关「每天自动备份到坚果云」。
func (s *Store) SetNutstoreAutoBackup(on bool) {
	s.doc.Settings.NutstoreAutoBackup = on
}

// SetTaskNotify 开关「任务结束发系统通知」。
// 入参 on 为真表示开启，内部以反向字段 TaskNotifyOff 保存，保证默认开启。
func (s *Store) SetTaskNotify(on bool) {
	s.doc.Settings.TaskNotifyOff = !on
}

// SetLinksInBrowser 记录「打开域名」是否交给系统默认浏览器；
// false 表示在 Portal 的应用内网页窗口打开（默认）。
func (s *Store) SetLinksInBrowser(on bool) {
	s.doc.Settings.LinksInBrowser = on
}

// SetAutoFillPassword 开关「打开并登录」自动填充账号密码。
func (s *Store) SetAutoFillPassword(on bool) {
	s.doc.Settings.AutoFillPassword = on
}

// MarkBackupAttempt 记录一次备份尝试的结果：时间无论成败都写，
// 供「每天一次」的判断（见 ui/shell 的 needAutoBackup）与界面展示。
func (s *Store) MarkBackupAttempt(at time.Time, ok bool) {
	s.doc.Settings.LastBackupAt = at
	s.doc.Settings.LastBackupOK = ok
}

// ShortcutOf 返回某动作的自定义快捷键绑定文本（见 Settings.Shortcuts）；
// 没有自定义时返回空串（用默认键位）。
func (s *Store) ShortcutOf(id string) string { return s.doc.Settings.Shortcuts[id] }

// SetShortcut 写入某动作的自定义快捷键绑定；binding 为空串表示恢复默认（删除该覆盖项）。
// 覆盖项清空后把 map 置 nil，避免在 portal.json 里留下空对象。
func (s *Store) SetShortcut(id, binding string) {
	if binding == "" {
		delete(s.doc.Settings.Shortcuts, id)
		if len(s.doc.Settings.Shortcuts) == 0 {
			s.doc.Settings.Shortcuts = nil
		}
		return
	}
	if s.doc.Settings.Shortcuts == nil {
		s.doc.Settings.Shortcuts = map[string]string{}
	}
	s.doc.Settings.Shortcuts[id] = binding
}

// Owners 返回归属清单（项目「所属」与服务器「所属公司」共用）。
// 切片为内部数据，调用方只读、不得修改。
func (s *Store) Owners() []string { return s.doc.Settings.Owners }

// AddOwner 把归属名追加进清单：去首尾空白，空串或重名时返回 false、不追加。
func (s *Store) AddOwner(name string) bool {
	name = strings.TrimSpace(name)
	if name == "" || slices.Contains(s.doc.Settings.Owners, name) {
		return false
	}
	s.doc.Settings.Owners = append(s.doc.Settings.Owners, name)
	return true
}

// RemoveOwner 按名从清单里移除归属；不存在返回 false。
// 项目与服务器上已有的值不清洗（保留原值，重新添加同名条目即可恢复可选）。
func (s *Store) RemoveOwner(name string) bool {
	i := slices.Index(s.doc.Settings.Owners, name)
	if i < 0 {
		return false
	}
	s.doc.Settings.Owners = slices.Delete(s.doc.Settings.Owners, i, i+1)
	return true
}

// OwnerUsage 返回归属名被多少个项目与多少台服务器使用（移除条目时的确认文案用）。
func (s *Store) OwnerUsage(name string) (projects, servers int) {
	for _, p := range s.doc.Projects {
		if p.Owner == name {
			projects++
		}
	}
	for _, srv := range s.doc.Servers {
		if srv.Company == name {
			servers++
		}
	}
	return projects, servers
}

// SetGitBranchWidth 记录 Git 页分支面板的宽度；0 表示回到默认值。
func (s *Store) SetGitBranchWidth(width float32) {
	s.doc.Settings.GitBranchWidth = width
}

// SetTaskPaneWidth 记录任务页列表的宽度；0 表示回到默认值。
func (s *Store) SetTaskPaneWidth(width float32) {
	s.doc.Settings.TaskPaneWidth = width
}

// SetDocPaneWidth 记录文档页文件列表的宽度；0 表示回到默认值。
func (s *Store) SetDocPaneWidth(width float32) {
	s.doc.Settings.DocPaneWidth = width
}

// SetRemotePaneWidth 记录服务器页引用列表的宽度；0 表示回到默认值。
func (s *Store) SetRemotePaneWidth(width float32) {
	s.doc.Settings.RemotePaneWidth = width
}

// SetAccountPaneWidth 记录账号页列表的宽度；0 表示回到默认值。
func (s *Store) SetAccountPaneWidth(width float32) {
	s.doc.Settings.AccountPaneWidth = width
}

// SetSidebarWidth 记录主窗口模块侧栏的宽度；0 表示回到默认值。
func (s *Store) SetSidebarWidth(width float32) {
	s.doc.Settings.SidebarWidth = width
}

// SetVaultAutoLockMinutes 记录密码库闲置自动锁定的分钟数；0 表示默认 5。
func (s *Store) SetVaultAutoLockMinutes(minutes int) {
	s.doc.Settings.VaultAutoLockMinutes = minutes
}

// SetVaultKeychainCustody 记录是否把主密码交给系统钥匙串保管。
func (s *Store) SetVaultKeychainCustody(on bool) {
	s.doc.Settings.VaultKeychainCustody = on
}

// SetLLMSettings 记录首页每日推荐使用的大模型配置（API Key 不在此处，存密码库 llm:apikey）。
func (s *Store) SetLLMSettings(settings domain.LLMSettings) {
	s.doc.Settings.LLM = settings.Normalize()
}

// SetBookmarkSettings 记录书签与限时分享的默认配置。
func (s *Store) SetBookmarkSettings(settings domain.BookmarkSettings) {
	s.doc.Settings.Bookmarks = settings
}

// SetOnboarded 标记用户已完成首次使用引导；引导窗口关闭时调用。
func (s *Store) SetOnboarded() {
	s.doc.Settings.Onboarded = true
}

// NeedsOnboarding 返回用户是否尚未完成首次使用引导。
func (s *Store) NeedsOnboarding() bool {
	return !s.doc.Settings.Onboarded
}

// Servers 返回全局服务器清单。切片为内部数据，调用方只读、不得修改。
func (s *Store) Servers() []domain.Server { return s.doc.Servers }

// ServerByID 返回 ID 对应的服务器，便于在原地读取字段。
// 指针指向内部切片，在下一次 AddServer/RemoveServer 之后可能失效，不要跨帧保存。
func (s *Store) ServerByID(id string) (*domain.Server, bool) {
	for i := range s.doc.Servers {
		if s.doc.Servers[i].ID == id {
			return &s.doc.Servers[i], true
		}
	}
	return nil, false
}

// AddServer 把服务器追加到全局清单末尾；ID 为空时自动生成。
// Host 的合法性由界面校验，这里只保证模型一致。
func (s *Store) AddServer(srv domain.Server) *domain.Server {
	if srv.ID == "" {
		srv.ID = NewID()
	}
	s.doc.Servers = append(s.doc.Servers, srv)
	return &s.doc.Servers[len(s.doc.Servers)-1]
}

// UpdateServer 就地修改 ID 对应的服务器；未找到返回 false。
func (s *Store) UpdateServer(id string, fn func(*domain.Server)) bool {
	srv, ok := s.ServerByID(id)
	if !ok {
		return false
	}
	fn(srv)
	return true
}

// RemoveServer 删除 ID 对应的服务器，并同步清理所有项目里对它的引用，
// 避免留下悬空引用；未找到返回 false。
func (s *Store) RemoveServer(id string) bool {
	idx := -1
	for i := range s.doc.Servers {
		if s.doc.Servers[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return false
	}
	s.doc.Servers = slices.Delete(s.doc.Servers, idx, idx+1)
	for i := range s.doc.Projects {
		refs := s.doc.Projects[i].Servers
		s.doc.Projects[i].Servers = slices.DeleteFunc(refs, func(r domain.ProjectServer) bool {
			return r.ServerID == id
		})
	}
	return true
}

// ServerRefCount 返回服务器被多少个项目引用（删除确认文案用）。
func (s *Store) ServerRefCount(id string) int {
	n := 0
	for i := range s.doc.Projects {
		if slices.ContainsFunc(s.doc.Projects[i].Servers, func(r domain.ProjectServer) bool {
			return r.ServerID == id
		}) {
			n++
		}
	}
	return n
}

// PinServer 把服务器置顶：记下置顶时间，并把服务器移到库首
// （列表据此把它排在置顶区最前、体现「最近置顶的在前」）；未找到返回 false。
func (s *Store) PinServer(id string) bool {
	idx := slices.IndexFunc(s.doc.Servers, func(srv domain.Server) bool { return srv.ID == id })
	if idx < 0 {
		return false
	}
	s.doc.Servers[idx].PinnedAt = time.Now()
	if idx > 0 {
		srv := s.doc.Servers[idx]
		s.doc.Servers = slices.Delete(s.doc.Servers, idx, idx+1)
		s.doc.Servers = slices.Insert(s.doc.Servers, 0, srv)
	}
	return true
}

// UnpinServer 取消服务器的置顶；未找到返回 false。
// 位置不动：显示上它落在普通区最前（库内顺序不变）。
func (s *Store) UnpinServer(id string) bool {
	return s.UpdateServer(id, func(srv *domain.Server) {
		srv.PinnedAt = time.Time{}
	})
}

// SetServerOrder 按给定 ID 序列重排服务器库（界面拖拽排序后回写）。
// 序列必须与库内服务器一一对应（数量一致、无未知或重复 ID），否则拒绝并返回 false、
// 不改动任何数据。
func (s *Store) SetServerOrder(ids []string) bool {
	if len(ids) != len(s.doc.Servers) {
		return false
	}
	byID := make(map[string]domain.Server, len(s.doc.Servers))
	for _, srv := range s.doc.Servers {
		byID[srv.ID] = srv
	}
	ordered := make([]domain.Server, 0, len(ids))
	for _, id := range ids {
		srv, ok := byID[id]
		if !ok {
			return false // 未知或重复的 ID
		}
		delete(byID, id)
		ordered = append(ordered, srv)
	}
	s.doc.Servers = ordered
	return true
}

// Accounts 返回全局账号库清单。切片为内部数据，调用方只读、不得修改。
func (s *Store) Accounts() []domain.Account { return s.doc.Accounts }

// AccountByID 返回 ID 对应的账号，便于在原地读取字段。
// 指针指向内部切片，在 AddAccount / RemoveAccount / PinAccount / SetAccountOrder
// 之后可能失效，不要跨帧保存。
func (s *Store) AccountByID(id string) (*domain.Account, bool) {
	for i := range s.doc.Accounts {
		if s.doc.Accounts[i].ID == id {
			return &s.doc.Accounts[i], true
		}
	}
	return nil, false
}

// AddAccount 把账号追加到全局库末尾；ID 为空时自动生成。
func (s *Store) AddAccount(acc domain.Account) *domain.Account {
	if acc.ID == "" {
		acc.ID = NewID()
	}
	s.doc.Accounts = append(s.doc.Accounts, acc)
	return &s.doc.Accounts[len(s.doc.Accounts)-1]
}

// UpdateAccount 就地修改 ID 对应的账号；未找到返回 false。
func (s *Store) UpdateAccount(id string, fn func(*domain.Account)) bool {
	acc, ok := s.AccountByID(id)
	if !ok {
		return false
	}
	fn(acc)
	return true
}

// PinAccount 把账号置顶：记下置顶时间，并把账号移到库首
// （列表据此把它排在置顶区最前、体现「最近置顶的在前」）；未找到返回 false。
func (s *Store) PinAccount(id string) bool {
	idx := slices.IndexFunc(s.doc.Accounts, func(a domain.Account) bool { return a.ID == id })
	if idx < 0 {
		return false
	}
	s.doc.Accounts[idx].PinnedAt = time.Now()
	if idx > 0 {
		acc := s.doc.Accounts[idx]
		s.doc.Accounts = slices.Delete(s.doc.Accounts, idx, idx+1)
		s.doc.Accounts = slices.Insert(s.doc.Accounts, 0, acc)
	}
	return true
}

// UnpinAccount 取消账号的置顶；未找到返回 false。
// 位置不动：显示上它落在普通区最前（库内顺序不变）。
func (s *Store) UnpinAccount(id string) bool {
	return s.UpdateAccount(id, func(acc *domain.Account) {
		acc.PinnedAt = time.Time{}
	})
}

// SetAccountGroup 设置账号的分组名；空串表示移出分组。
// 分组名会去掉首尾空白，账号不存在时返回 false；是否同时取消置顶由调用方决定。
//
// 参数：
//   - id：账号 ID；
//   - group：新分组名，空串表示未分组。
//
// 返回：账号存在并完成更新时为 true。
func (s *Store) SetAccountGroup(id, group string) bool {
	group = domain.NormalizeAccountGroup(group)
	return s.UpdateAccount(id, func(acc *domain.Account) { acc.Group = group })
}

// RenameAccountGroup 重命名一个正在使用的分组，并同步更新组内全部账号。
// 旧名或新名为空、新旧名相同，或新名已被其他分组使用时拒绝操作。
//
// 参数：
//   - oldName：原分组名；
//   - newName：新分组名。
//
// 返回：存在旧分组且名称可用、更新完成时为 true。
func (s *Store) RenameAccountGroup(oldName, newName string) bool {
	oldName = domain.NormalizeAccountGroup(oldName)
	newName = domain.NormalizeAccountGroup(newName)
	if oldName == "" || newName == "" || oldName == newName || s.accountGroupExists(newName) {
		return false
	}
	changed := false
	for i := range s.doc.Accounts {
		if domain.NormalizeAccountGroup(s.doc.Accounts[i].Group) == oldName {
			s.doc.Accounts[i].Group = newName
			changed = true
		}
	}
	return changed
}

// DissolveAccountGroup 解散分组：清空组内账号的分组名，但不删除账号。
// 置顶账号保留置顶状态，取消置顶后会出现在未分组末尾。
//
// 参数：
//   - name：要解散的分组名。
//
// 返回：被移出该分组的账号数量；分组不存在或名称为空时为 0。
func (s *Store) DissolveAccountGroup(name string) int {
	name = domain.NormalizeAccountGroup(name)
	if name == "" {
		return 0
	}
	count := 0
	for i := range s.doc.Accounts {
		if domain.NormalizeAccountGroup(s.doc.Accounts[i].Group) == name {
			s.doc.Accounts[i].Group = ""
			count++
		}
	}
	return count
}

// accountGroupExists 报告分组名是否已被任一账号使用（包括暂时置顶的账号）。
func (s *Store) accountGroupExists(name string) bool {
	name = domain.NormalizeAccountGroup(name)
	for _, acc := range s.doc.Accounts {
		if domain.NormalizeAccountGroup(acc.Group) == name {
			return true
		}
	}
	return false
}

// SetAccountOrder 按给定 ID 序列重排账号库（界面拖拽排序后回写）。
// 序列必须与库内账号一一对应（数量一致、无未知或重复 ID），否则拒绝并返回 false、
// 不改动任何数据。
func (s *Store) SetAccountOrder(ids []string) bool {
	if len(ids) != len(s.doc.Accounts) {
		return false
	}
	byID := make(map[string]domain.Account, len(s.doc.Accounts))
	for _, acc := range s.doc.Accounts {
		byID[acc.ID] = acc
	}
	ordered := make([]domain.Account, 0, len(ids))
	for _, id := range ids {
		acc, ok := byID[id]
		if !ok {
			return false // 未知或重复的 ID
		}
		delete(byID, id)
		ordered = append(ordered, acc)
	}
	s.doc.Accounts = ordered
	return true
}

// RemoveAccount 删除 ID 对应的账号，并同步清理所有项目里对它的引用，
// 避免留下悬空引用；未找到返回 false。
func (s *Store) RemoveAccount(id string) bool {
	idx := slices.IndexFunc(s.doc.Accounts, func(a domain.Account) bool { return a.ID == id })
	if idx < 0 {
		return false
	}
	s.doc.Accounts = slices.Delete(s.doc.Accounts, idx, idx+1)
	for i := range s.doc.Projects {
		s.doc.Projects[i].Accounts = slices.DeleteFunc(s.doc.Projects[i].Accounts,
			func(r domain.ProjectAccount) bool { return r.AccountID == id })
	}
	return true
}

// AccountRefCount 返回账号被多少个项目引用（删除确认文案用）。
func (s *Store) AccountRefCount(id string) int {
	n := 0
	for i := range s.doc.Projects {
		if slices.ContainsFunc(s.doc.Projects[i].Accounts, func(r domain.ProjectAccount) bool {
			return r.AccountID == id
		}) {
			n++
		}
	}
	return n
}

// AddAccountRef 让项目引用一个账号；已引用时幂等（返回 true）。
func (s *Store) AddAccountRef(projectID, accountID string) bool {
	p, ok := s.ByID(projectID)
	if !ok {
		return false
	}
	if slices.ContainsFunc(p.Accounts, func(r domain.ProjectAccount) bool { return r.AccountID == accountID }) {
		return true
	}
	p.Accounts = append(p.Accounts, domain.ProjectAccount{AccountID: accountID})
	return true
}

// RemoveAccountRef 去掉项目对账号的引用；未引用返回 false。
func (s *Store) RemoveAccountRef(projectID, accountID string) bool {
	p, ok := s.ByID(projectID)
	if !ok {
		return false
	}
	before := len(p.Accounts)
	p.Accounts = slices.DeleteFunc(p.Accounts, func(r domain.ProjectAccount) bool { return r.AccountID == accountID })
	return len(p.Accounts) != before
}

// AccountRef 返回项目对账号的引用指针，供界面就地编辑子目录；
// 未引用时返回 false。指针约定与 ServerByID 相同。
func (s *Store) AccountRef(projectID, accountID string) (*domain.ProjectAccount, bool) {
	p, ok := s.ByID(projectID)
	if !ok {
		return nil, false
	}
	for i := range p.Accounts {
		if p.Accounts[i].AccountID == accountID {
			return &p.Accounts[i], true
		}
	}
	return nil, false
}

// ByID 返回 ID 对应的项目指针，便于在原地读取字段。
// 指针指向内部切片，在 Add / Remove / PinProject / SetProjectOrder
// 之后可能失效，不要跨帧保存。
func (s *Store) ByID(id string) (*domain.Project, bool) {
	for i := range s.doc.Projects {
		if s.doc.Projects[i].ID == id {
			return &s.doc.Projects[i], true
		}
	}
	return nil, false
}

// ByPath 返回路径对应的项目，比较前对两边都做 filepath.Clean 归一化。
func (s *Store) ByPath(path string) (*domain.Project, bool) {
	clean := filepath.Clean(path)
	for i := range s.doc.Projects {
		if filepath.Clean(s.doc.Projects[i].Path) == clean {
			return &s.doc.Projects[i], true
		}
	}
	return nil, false
}

// Add 以 path 创建新项目并追加到清单末尾，name 为空时取目录名。
// 同一路径已存在时返回 ErrDuplicatePath；成功后由调用方决定何时 Save。
func (s *Store) Add(path, name string) (*domain.Project, error) {
	if _, ok := s.ByPath(path); ok {
		return nil, ErrDuplicatePath
	}
	path = filepath.Clean(path)
	if name == "" {
		name = filepath.Base(path)
	}
	now := time.Now()
	s.doc.Projects = append(s.doc.Projects, domain.Project{
		ID:        NewID(),
		Name:      name,
		Path:      path,
		Tags:      []string{},
		CreatedAt: now,
		UpdatedAt: now,
	})
	return &s.doc.Projects[len(s.doc.Projects)-1], nil
}

// Remove 删除 ID 对应的项目，未找到返回 false。
func (s *Store) Remove(id string) bool {
	for i := range s.doc.Projects {
		if s.doc.Projects[i].ID == id {
			s.doc.Projects = slices.Delete(s.doc.Projects, i, i+1)
			// 工作项与笔记上的悬空引用一并清空（条目保留）。
			s.clearWorkbenchProjectRefs(id)
			return true
		}
	}
	return false
}

// PinProject 把项目置顶：记下置顶时间，并把项目移到清单最前
// （侧栏据此把它排在置顶区最前、体现「最近置顶的在前」）；未找到返回 false。
func (s *Store) PinProject(id string) bool {
	idx := slices.IndexFunc(s.doc.Projects, func(p domain.Project) bool { return p.ID == id })
	if idx < 0 {
		return false
	}
	s.doc.Projects[idx].PinnedAt = time.Now()
	if idx > 0 {
		p := s.doc.Projects[idx]
		s.doc.Projects = slices.Delete(s.doc.Projects, idx, idx+1)
		s.doc.Projects = slices.Insert(s.doc.Projects, 0, p)
	}
	return true
}

// UnpinProject 取消项目的置顶；未找到返回 false。
// 位置不动：显示上它回到自己的标签组（组内顺序不变）。
func (s *Store) UnpinProject(id string) bool {
	return s.Update(id, func(p *domain.Project) {
		p.PinnedAt = time.Time{}
	})
}

// SetProjectOrder 按给定 ID 序列重排项目清单（界面拖拽排序后回写）。
// 序列必须与清单一一对应（数量一致、无未知或重复 ID），否则拒绝并返回 false、
// 不改动任何数据。
func (s *Store) SetProjectOrder(ids []string) bool {
	if len(ids) != len(s.doc.Projects) {
		return false
	}
	byID := make(map[string]domain.Project, len(s.doc.Projects))
	for _, p := range s.doc.Projects {
		byID[p.ID] = p
	}
	ordered := make([]domain.Project, 0, len(ids))
	for _, id := range ids {
		p, ok := byID[id]
		if !ok {
			return false // 未知或重复的 ID
		}
		delete(byID, id)
		ordered = append(ordered, p)
	}
	s.doc.Projects = ordered
	return true
}

// Update 就地修改 ID 对应的项目，并把 UpdatedAt 记为当前时间；未找到返回 false。
func (s *Store) Update(id string, fn func(*domain.Project)) bool {
	p, ok := s.ByID(id)
	if !ok {
		return false
	}
	fn(p)
	p.UpdatedAt = time.Now()
	return true
}

// Bump 记录项目内容刚被修改（只更新时间戳）。
// 供界面控件已就地写入字段的场景使用，避免重复赋值。
func (s *Store) Bump(id string) bool {
	p, ok := s.ByID(id)
	if !ok {
		return false
	}
	p.UpdatedAt = time.Now()
	return true
}

// Touch 记录项目最近一次被选中的时间（只更新 LastOpenedAt，不算内容修改）。
func (s *Store) Touch(id string) bool {
	p, ok := s.ByID(id)
	if !ok {
		return false
	}
	p.LastOpenedAt = time.Now()
	return true
}

// NewID 生成 12 位十六进制随机 ID，作为项目的稳定标识。
func NewID() string {
	var b [6]byte
	_, _ = rand.Read(b[:]) // crypto/rand 自 Go 1.24 起保证不失败
	return hex.EncodeToString(b[:])
}

// writeFileAtomic 以「同目录临时文件 + rename」原子写入，避免中断留下半写文件。
// 失败时清理临时文件；成功返回 nil。
func writeFileAtomic(path string, data []byte) (err error) {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".portal-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() {
		if err != nil {
			_ = os.Remove(tmpName) // 失败时清理残留，成功时 tmpName 已被 rename 走
		}
	}()

	if _, err = tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}
