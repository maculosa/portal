// 文件：internal/ui/projsettingsstate/controller.go
// 功能：项目「设置」页签的状态与纯逻辑：子分类、基本信息独立草稿、三类分组与文档排除的增改解散。
//       不依赖 shell，宿主读写、落盘与确认通过 Host 接口注入。
// 作者：Portal
// 日期：2026-12-28

package projsettingsstate

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/platform/docs"
)

// 子分类 ID。
const (
	SectionBasic    = "basic"    // 基本信息
	SectionTasks    = "tasks"    // 任务分组
	SectionServers  = "servers"  // 服务器分组
	SectionAccounts = "accounts" // 账号分组
	SectionDocs     = "docs"     // 文档排除
)

// 分组种类标识，用于复用同一套增改解散控制器逻辑。
const (
	GroupKindTask    = "task"
	GroupKindServer  = "server"
	GroupKindAccount = "account"
)

// SectionInfo 描述左子导航的一项。
type SectionInfo struct {
	ID    string // 子分类 ID（Section* 常量）
	Label string // 显示名称
}

// Sections 返回项目设置面板的五个固定子分类，顺序即左栏展示顺序。
//
// 返回：子分类列表（每次返回新切片）。
func Sections() []SectionInfo {
	return []SectionInfo{
		{ID: SectionBasic, Label: "基本信息"},
		{ID: SectionTasks, Label: "任务分组"},
		{ID: SectionServers, Label: "服务器分组"},
		{ID: SectionAccounts, Label: "账号分组"},
		{ID: SectionDocs, Label: "文档排除"},
	}
}

// ValidSection 报告 id 是否为合法的子分类 ID。
//
// 参数：
//   - id：待判断的子分类 ID。
//
// 返回：属于五个内置子分类之一时为 true。
func ValidSection(id string) bool {
	for _, sec := range Sections() {
		if sec.ID == id {
			return true
		}
	}
	return false
}

// BasicForm 是「基本信息」子分类的编辑草稿。
type BasicForm struct {
	Name        string // 名称（必填非空）
	Description string // 描述
	Owner       string // 归属
	TagsText    string // 标签原始输入（逗号或空白分隔，保存时解析为切片）
}

// Host 是控制器依赖的宿主能力，由 *App 在 projsettingsviewhost.go 中实现。
type Host interface {
	// ProjectByID 返回项目的可写引用与是否存在。
	ProjectByID(id string) (*domain.Project, bool)
	// UpdateProject 就地修改项目（内部刷新 UpdatedAt）；项目不存在返回 false。
	UpdateProject(id string, fn func(*domain.Project)) bool
	// Persist 把数据写入 portal.json，返回是否成功。
	Persist() bool
	// NotifySuccess 提示成功信息。
	NotifySuccess(msg string)
	// NotifyError 提示错误信息。
	NotifyError(msg string)
	// AskConfirm 弹出二次确认；用户确认后执行 onOK。
	AskConfirm(title, message, okLabel string, onOK func())
	// RefreshDocExclusions 在文档排除规则变更后刷新文档扫描与正文索引。
	RefreshDocExclusions(projectID string)
}

// Controller 保存项目设置面板的会话状态（草稿、子分类与错误提示）。
type Controller struct {
	Section         string // 当前高亮的子分类（点击导航或 spy 同步，默认基本信息）
	Basic           BasicForm
	BasicErr        string
	NewGroupTask    string         // 任务分组新建输入草稿（三组同屏互不共享）
	NewGroupServer  string         // 服务器分组新建输入草稿
	NewGroupAccount string         // 账号分组新建输入草稿
	GroupErrTask    string         // 任务分组新建错误提示
	GroupErrServer  string         // 服务器分组新建错误提示
	GroupErrAccount string         // 账号分组新建错误提示
	RenameOpen      bool           // 重命名弹层是否打开
	RenameKind      string         // 正在重命名的分组种类（GroupKind*）
	RenameOld       string         // 原分组名
	RenameName      string         // 重命名输入草稿
	RenameErr       string         // 重命名错误提示
	DocRuleDraft    string         // 文档排除规则输入草稿
	DocRuleErr      string         // 文档排除规则错误或重复提示
	Scroll          ui.ScrollState // 连续分块内容区的纵向滚动状态（TrackScroll 绑定）

	projectID        string       // 当前草稿所属项目，切换项目时强制重建草稿防止串项目
	pendingAnchor    string       // 待执行的锚点跳转目标分块 ID（仅点击导航登记）
	anchorTries      int          // pendingAnchor 因首帧几何未就绪已等待的帧数
	lastBuildScrollY float32      // 上一帧 Bounds() 矩形布局时对应的滚动偏移（Page 末尾记录）
	clickHold        bool         // 点击导航落地后保持点击高亮，直到用户手动滚离落点
	holdTargetY      float32      // 点击跳转夹紧后的目标落点偏移
	anchorHandles    [5]ui.Handle // 5 个分块外层容器的跨帧句柄（顺序与 Sections() 一致）
	layoutHandle     ui.Handle    // 页面根容器跨帧句柄（量内容区可用宽度作响应式断点）
	chipRevealID     string       // 窄屏横向导航已请求自动居中的激活项，避免每帧重复触发
}

// NewController 创建一个默认选中「基本信息」的控制器。
//
// 返回：初始化后的控制器。
func NewController() *Controller {
	return &Controller{Section: SectionBasic}
}

// EnsureProject 在项目切换或首次进入时初始化草稿与滚动位置；同一项目内重复调用不会覆盖正在输入的内容。
// 首次调用且 Section 为空时默认选中基本信息；切到不同项目时高亮回基本信息、清空待执行锚点并立即滚回顶部。
//
// 参数：
//   - p：当前项目快照。
func (c *Controller) EnsureProject(p domain.Project) {
	if c.Section == "" || !ValidSection(c.Section) {
		c.Section = SectionBasic
	}
	if c.projectID == p.ID {
		return
	}
	c.projectID = p.ID
	c.ResetBasic(p)
	c.NewGroupTask, c.NewGroupServer, c.NewGroupAccount = "", "", ""
	c.GroupErrTask, c.GroupErrServer, c.GroupErrAccount = "", "", ""
	c.DocRuleDraft, c.DocRuleErr = "", ""
	c.CloseRename()
	c.Section = SectionBasic
	c.pendingAnchor = ""
	c.anchorTries = 0
	c.lastBuildScrollY = 0
	c.clickHold = false
	c.holdTargetY = 0
	c.chipRevealID = ""
	c.Scroll.X, c.Scroll.Y = 0, 0
}

// SelectSection 响应用户点击锚点导航：立即把高亮切到目标项，并登记平滑滚动跳转请求与落点保持标记。
// 连续分块同屏展示后，点击导航不再清空 Basic、各分组新建草稿或 DocRuleDraft 草稿与错误提示，也不关闭重命名弹层；
// 重复点击同一项也会重新登记锚点跳转（用于从远处滚回该项）。落地后的高亮保持到用户手动滚离落点（clickHold）。
//
// 参数：
//   - id：目标子分类 ID；非法值忽略。
func (c *Controller) SelectSection(id string) {
	if !ValidSection(id) {
		return
	}
	c.Section = id
	c.pendingAnchor = id
	c.anchorTries = 0
	c.clickHold = true
	c.chipRevealID = ""
}

// BasicFromProject 从项目持久化字段构造基本信息草稿。
//
// 参数：
//   - p：项目快照。
//
// 返回：对应的表单草稿（Tags 用「, 」连接）。
func BasicFromProject(p domain.Project) BasicForm {
	return BasicForm{
		Name:        p.Name,
		Description: p.Description,
		Owner:       p.Owner,
		TagsText:    strings.Join(p.Tags, ", "),
	}
}

// ParseTags 把逗号（含中文逗号）、空格或换行分隔的标签文本拆成去空、去重的切片（保序）。
//
// 参数：
//   - text：标签原始输入。
//
// 返回：规范化后的标签列表；没有有效标签时返回 nil。
func ParseTags(text string) []string {
	parts := strings.FieldsFunc(text, func(r rune) bool {
		return r == ',' || r == '，' || unicode.IsSpace(r)
	})
	seen := make(map[string]bool, len(parts))
	var out []string
	for _, part := range parts {
		t := strings.TrimSpace(part)
		if t == "" || seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
	}
	return out
}

// DirtyBasic 判断基本信息草稿相对当前项目是否有未保存改动。
// 标签按解析后的切片比较，因此仅调整分隔空格不会误报 dirty。
//
// 参数：
//   - p：当前项目快照。
//
// 返回：存在未保存改动返回 true。
func (c *Controller) DirtyBasic(p domain.Project) bool {
	return c.Basic.Name != p.Name ||
		c.Basic.Description != p.Description ||
		c.Basic.Owner != p.Owner ||
		!slices.Equal(ParseTags(c.Basic.TagsText), p.Tags)
}

// ResetBasic 放弃未保存改动，从项目当前值重置草稿并清空错误。
//
// 参数：
//   - p：当前项目快照。
func (c *Controller) ResetBasic(p domain.Project) {
	c.Basic = BasicFromProject(p)
	c.BasicErr = ""
}

// SaveBasic 校验并保存基本信息草稿到项目（名称必填非空），成功后刷新 UpdatedAt、落盘并同步草稿基线。
//
// 参数：
//   - h：宿主能力；
//   - projectID：项目 ID。
//
// 返回：保存并落盘成功返回 true；名称为空、项目不存在或落盘失败返回 false（原因写入 BasicErr 或宿主提示）。
func (c *Controller) SaveBasic(h Host, projectID string) bool {
	name := strings.TrimSpace(c.Basic.Name)
	if name == "" {
		c.BasicErr = "项目名称不能为空"
		return false
	}
	desc := strings.TrimSpace(c.Basic.Description)
	owner := strings.TrimSpace(c.Basic.Owner)
	tags := ParseTags(c.Basic.TagsText)
	if ok := h.UpdateProject(projectID, func(p *domain.Project) {
		p.Name = name
		p.Description = desc
		p.Owner = owner
		p.Tags = tags
	}); !ok {
		c.BasicErr = "保存失败：项目不存在或已被移除"
		h.NotifyError(c.BasicErr)
		return false
	}
	if !h.Persist() {
		c.BasicErr = "保存失败：无法写入 portal.json"
		return false
	}
	if saved, ok := h.ProjectByID(projectID); ok {
		c.ResetBasic(*saved)
	}
	h.NotifySuccess("项目基本信息已保存")
	return true
}

// GroupOptions 生成成员分组下拉框的选项：首项为「未分组」，其余为给定分组名（保持传入顺序）。
//
// 参数：
//   - names：分组名列表（不含「未分组」）。
//
// 返回：下拉选项列表。
func GroupOptions(names []string) []string {
	out := make([]string, 0, len(names)+1)
	out = append(out, domain.UngroupedTitle)
	out = append(out, names...)
	return out
}

// GroupFromOption 把下拉框显示值转换为存储用的分组名（「未分组」转为空串，其余去首尾空白）。
//
// 参数：
//   - option：下拉选中的显示文本。
//
// 返回：存储用的分组名，未分组为空串。
func GroupFromOption(option string) string {
	return domain.NormalizeProjectGroup(option)
}

// GroupSelectLabel 返回成员当前分组在下拉框里显示的文本（空分组显示「未分组」）。
//
// 参数：
//   - group：成员当前 Group 字段。
//
// 返回：规范化后的分组名或「未分组」。
func GroupSelectLabel(group string) string {
	if norm := domain.NormalizeProjectGroup(group); norm != "" {
		return norm
	}
	return domain.UngroupedTitle
}

// GroupDraft 返回指定分组种类对应的新建输入草稿 string 指针（供该组 TextInput 独立绑定）。
//
// 参数：
//   - kind：分组种类（GroupKindTask / GroupKindServer / GroupKindAccount）。
//
// 返回：对应种类的草稿字段地址；未知种类返回 nil。
func (c *Controller) GroupDraft(kind string) *string {
	switch kind {
	case GroupKindTask:
		return &c.NewGroupTask
	case GroupKindServer:
		return &c.NewGroupServer
	case GroupKindAccount:
		return &c.NewGroupAccount
	default:
		return nil
	}
}

// GroupErrPtr 返回指定分组种类对应的新建错误提示 string 指针。
//
// 参数：
//   - kind：分组种类（GroupKindTask / GroupKindServer / GroupKindAccount）。
//
// 返回：对应种类的错误字段地址；未知种类返回 nil。
func (c *Controller) GroupErrPtr(kind string) *string {
	switch kind {
	case GroupKindTask:
		return &c.GroupErrTask
	case GroupKindServer:
		return &c.GroupErrServer
	case GroupKindAccount:
		return &c.GroupErrAccount
	default:
		return nil
	}
}

// AddGroup 用 kind 对应种类的独立草稿新建分组；失败只保留该组输入并在该组错误字段写入原因，
// 成功只清空该组草稿与错误，绝不读写另外两个分组的新建输入框状态。
//
// 参数：
//   - h：宿主能力；
//   - projectID：项目 ID；
//   - kind：分组种类（GroupKindTask / GroupKindServer / GroupKindAccount）。
//
// 返回：新建并落盘成功返回 true；非法名称、重名、未知种类或落盘失败返回 false。
func (c *Controller) AddGroup(h Host, projectID, kind string) bool {
	draft, errp := c.GroupDraft(kind), c.GroupErrPtr(kind)
	if draft == nil || errp == nil {
		return false
	}
	raw := *draft
	var opErr error
	ok := h.UpdateProject(projectID, func(p *domain.Project) {
		switch kind {
		case GroupKindTask:
			opErr = p.CreateTaskGroup(raw)
		case GroupKindServer:
			opErr = p.CreateServerGroup(raw)
		case GroupKindAccount:
			opErr = p.CreateAccountGroup(raw)
		default:
			opErr = errInvalidKind(kind)
		}
	})
	if !ok {
		*errp = "项目不存在，无法新建分组"
		return false
	}
	if opErr != nil {
		*errp = opErr.Error()
		return false
	}
	if !h.Persist() {
		*errp = "保存失败：无法写入 portal.json"
		return false
	}
	*draft, *errp = "", ""
	return true
}

// OpenRename 打开重命名弹层并预填原名。
//
// 参数：
//   - kind：分组种类（GroupKind*）；
//   - name：原分组名。
func (c *Controller) OpenRename(kind, name string) {
	c.RenameOpen = true
	c.RenameKind = kind
	c.RenameOld = name
	c.RenameName = name
	c.RenameErr = ""
}

// CloseRename 关闭重命名弹层并清空相关状态。
func (c *Controller) CloseRename() {
	c.RenameOpen = false
	c.RenameKind = ""
	c.RenameOld = ""
	c.RenameName = ""
	c.RenameErr = ""
}

// SubmitRename 提交重命名：同步替换注册表与所有成员 Group；校验失败保留弹层并显示错误。
//
// 参数：
//   - h：宿主能力；
//   - projectID：项目 ID。
//
// 返回：重命名并落盘成功返回 true；校验失败或落盘失败返回 false。
func (c *Controller) SubmitRename(h Host, projectID string) bool {
	oldName, newName, kind := c.RenameOld, c.RenameName, c.RenameKind
	var opErr error
	ok := h.UpdateProject(projectID, func(p *domain.Project) {
		switch kind {
		case GroupKindTask:
			opErr = p.RenameTaskGroup(oldName, newName)
		case GroupKindServer:
			opErr = p.RenameServerGroup(oldName, newName)
		case GroupKindAccount:
			opErr = p.RenameAccountGroup(oldName, newName)
		default:
			opErr = errInvalidKind(kind)
		}
	})
	if !ok {
		c.RenameErr = "项目不存在，无法重命名分组"
		return false
	}
	if opErr != nil {
		c.RenameErr = opErr.Error()
		return false
	}
	if !h.Persist() {
		c.RenameErr = "保存失败：无法写入 portal.json"
		return false
	}
	c.CloseRename()
	return true
}

// AskDissolveGroup 弹出二次确认后解散分组：只清空分组标记与注册表项，绝不删除任务或引用本身。
//
// 参数：
//   - h：宿主能力；
//   - projectID：项目 ID；
//   - kind：分组种类（GroupKind*）；
//   - name：要解散的分组名；
//   - count：该分组当前成员数（用于确认文案）。
func (c *Controller) AskDissolveGroup(h Host, projectID, kind, name string, count int) {
	var title, message string
	switch kind {
	case GroupKindTask:
		title = "解散任务分组"
		message = "确定解散分组「" + name + "」吗？只清空分组标记，不会删除 " +
			strconv.Itoa(count) + " 个任务，解散后任务移到未分组。"
	case GroupKindServer:
		title = "解散服务器分组"
		message = "确定解散分组「" + name + "」吗？只清空 " + strconv.Itoa(count) +
			" 个服务器引用上的分组标记，不会删除服务器，也不会改动全局服务器库。"
	case GroupKindAccount:
		title = "解散账号分组"
		message = "确定解散分组「" + name + "」吗？只清空 " + strconv.Itoa(count) +
			" 个账号引用上的分组标记，不会删除账号或全局账号库中的分组。"
	default:
		return
	}
	h.AskConfirm(title, message, "解散", func() {
		ok := h.UpdateProject(projectID, func(p *domain.Project) {
			switch kind {
			case GroupKindTask:
				p.DissolveTaskGroup(name)
			case GroupKindServer:
				p.DissolveProjectServerGroup(name)
			case GroupKindAccount:
				p.DissolveProjectAccountGroup(name)
			}
		})
		if !ok {
			h.NotifyError("项目不存在，无法解散分组")
			return
		}
		if !h.Persist() {
			h.NotifyError("保存分组变更失败：无法写入 portal.json")
			return
		}
		h.NotifySuccess("已解散分组「" + name + "」，成员已移到未分组")
	})
}

// AssignGroup 把某个成员（任务或引用）改分到目标分组（空串或「未分组」表示未分组）并落盘。
//
// 参数：
//   - h：宿主能力；
//   - projectID：项目 ID；
//   - kind：分组种类（GroupKind*）；
//   - memberID：任务 ID / 服务器 ID（引用 ServerID）/ 账号 ID（引用 AccountID）；
//   - group：目标分组名（传下拉显示文本或原始分组名均可，内部会规范化）。
//
// 返回：指派并落盘成功返回 true；成员不存在或落盘失败返回 false。
func (c *Controller) AssignGroup(h Host, projectID, kind, memberID, group string) bool {
	target := GroupFromOption(group)
	var opErr error
	ok := h.UpdateProject(projectID, func(p *domain.Project) {
		switch kind {
		case GroupKindTask:
			opErr = p.AssignTaskGroup(memberID, target)
		case GroupKindServer:
			opErr = p.AssignServerGroup(memberID, target)
		case GroupKindAccount:
			opErr = p.AssignAccountGroup(memberID, target)
		default:
			opErr = errInvalidKind(kind)
		}
	})
	if !ok || opErr != nil {
		if opErr != nil {
			h.NotifyError(opErr.Error())
		}
		return false
	}
	if !h.Persist() {
		h.NotifyError("保存分组指派失败：无法写入 portal.json")
		return false
	}
	return true
}

// AddDocRule 校验并添加一条文档排除规则，立即落盘并刷新文档扫描与正文索引。
//
// 参数：
//   - h：宿主能力；
//   - projectID：项目 ID。
//
// 返回：新增成功返回 true；规则非法或已存在时返回 false（原因写入 DocRuleErr，不清空输入）。
func (c *Controller) AddDocRule(h Host, projectID string) bool {
	norm, err := docs.NormalizeExcludeRule(c.DocRuleDraft)
	if err != nil {
		c.DocRuleErr = err.Error()
		return false
	}
	p, ok := h.ProjectByID(projectID)
	if !ok {
		c.DocRuleErr = "项目不存在，无法添加排除目录"
		return false
	}
	for _, existing := range p.DocExcludeDirs {
		if eNorm, eErr := docs.NormalizeExcludeRule(existing); eErr == nil && eNorm == norm {
			c.DocRuleErr = "排除目录已存在：" + norm
			return false
		}
	}
	h.UpdateProject(projectID, func(p *domain.Project) {
		p.DocExcludeDirs = append(p.DocExcludeDirs, norm)
	})
	if !h.Persist() {
		c.DocRuleErr = "保存失败：无法写入 portal.json"
		return false
	}
	c.DocRuleDraft, c.DocRuleErr = "", ""
	h.RefreshDocExclusions(projectID)
	h.NotifySuccess("已添加文档排除目录：" + norm)
	return true
}

// RemoveDocRule 移除一条文档排除规则，立即落盘并刷新文档扫描与正文索引。
//
// 参数：
//   - h：宿主能力；
//   - projectID：项目 ID；
//   - rule：要移除的排除规则（按规范化后的值匹配）。
//
// 返回：移除并落盘成功返回 true；规则非法、项目不存在或落盘失败返回 false
// （项目不存在时静默返回 false，不落盘、不刷新扫描也不弹成功提示）。
func (c *Controller) RemoveDocRule(h Host, projectID, rule string) bool {
	norm, err := docs.NormalizeExcludeRule(rule)
	if err != nil {
		return false
	}
	ok := h.UpdateProject(projectID, func(p *domain.Project) {
		next := make([]string, 0, len(p.DocExcludeDirs))
		for _, existing := range p.DocExcludeDirs {
			if eNorm, eErr := docs.NormalizeExcludeRule(existing); eErr == nil && eNorm == norm {
				continue
			}
			next = append(next, existing)
		}
		if len(next) == 0 {
			next = nil
		}
		p.DocExcludeDirs = next
	})
	if !ok {
		return false
	}
	if !h.Persist() {
		h.NotifyError("保存排除目录变更失败：无法写入 portal.json")
		return false
	}
	c.DocRuleErr = ""
	h.RefreshDocExclusions(projectID)
	h.NotifySuccess("已移除文档排除目录：" + norm)
	return true
}

// errInvalidKind 返回未知分组种类的内部错误。
func errInvalidKind(kind string) error {
	return fmt.Errorf("未知的分组种类：%s", kind)
}
