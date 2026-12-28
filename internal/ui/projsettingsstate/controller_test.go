// 文件：internal/ui/projsettingsstate/controller_test.go
// 功能：项目设置状态控制器的草稿初始化、dirty 判断、表单保存、分组与文档排除动作单测。
// 作者：Portal
// 日期：2026-12-28

package projsettingsstate

import (
	"reflect"
	"strings"
	"testing"

	"cc.banmao.portal/portal/internal/domain"
)

type fakeHost struct {
	project         domain.Project
	missing         bool
	persistOK       bool
	persistCalls    int
	notices         []string
	errNotices      []string
	confirmOK       bool
	confirmMessages []string
	refreshIDs      []string
}

func newFakeHost(p domain.Project) *fakeHost {
	return &fakeHost{project: p, persistOK: true, confirmOK: true}
}

func (h *fakeHost) ProjectByID(id string) (*domain.Project, bool) {
	if h.missing || id != h.project.ID {
		return nil, false
	}
	return &h.project, true
}

func (h *fakeHost) UpdateProject(id string, fn func(*domain.Project)) bool {
	p, ok := h.ProjectByID(id)
	if !ok {
		return false
	}
	fn(p)
	return true
}

func (h *fakeHost) Persist() bool {
	h.persistCalls++
	return h.persistOK
}

func (h *fakeHost) NotifySuccess(m string) { h.notices = append(h.notices, m) }
func (h *fakeHost) NotifyError(m string)   { h.errNotices = append(h.errNotices, m) }

func (h *fakeHost) AskConfirm(_, message, _ string, onOK func()) {
	h.confirmMessages = append(h.confirmMessages, message)
	if h.confirmOK {
		onOK()
	}
}

func (h *fakeHost) RefreshDocExclusions(id string) { h.refreshIDs = append(h.refreshIDs, id) }

func TestBasicDraftAndSave(t *testing.T) {
	p := domain.Project{
		ID: "p1", Name: "原项目", Description: "旧描述", Owner: "甲", Tags: []string{"go", "后端"},
	}
	h := newFakeHost(p)
	c := NewController()
	c.EnsureProject(p)
	if c.Section != SectionBasic {
		t.Fatalf("默认子分类应为基本信息：%s", c.Section)
	}
	if c.DirtyBasic(p) {
		t.Fatal("刚初始化草稿不应 dirty")
	}
	// 仅分隔符变化不算 dirty。
	c.Basic.TagsText = "go 后端"
	if c.DirtyBasic(p) {
		t.Error("相同标签的不同分隔写法不应判为 dirty")
	}

	// 名称为空被拒绝且不写盘。
	c.Basic.Name = "   "
	if c.SaveBasic(h, "p1") || c.BasicErr == "" {
		t.Fatalf("空名称应保存失败并给出提示：%q", c.BasicErr)
	}
	if h.persistCalls != 0 {
		t.Error("校验失败不应触发落盘")
	}

	// 修改字段并保存：Tags 拆分去重、名称同步、UpdatedAt 由 Update 更新、落盘一次。
	c.Basic = BasicForm{Name: " 新项目 ", Description: " 描述 ", Owner: "乙", TagsText: "go, 后端, 新, go，新"}
	if !c.DirtyBasic(p) {
		t.Fatal("修改后应判为 dirty")
	}
	if !c.SaveBasic(h, "p1") {
		t.Fatalf("合法保存应成功：%s", c.BasicErr)
	}
	if h.project.Name != "新项目" || h.project.Description != "描述" || h.project.Owner != "乙" {
		t.Errorf("保存字段异常：%+v", h.project)
	}
	if !reflect.DeepEqual(h.project.Tags, []string{"go", "后端", "新"}) {
		t.Errorf("Tags 拆分去重异常：%v", h.project.Tags)
	}
	if c.DirtyBasic(h.project) || h.persistCalls != 1 {
		t.Errorf("保存后草稿应同步为已保存基线：dirty=%v persists=%d", c.DirtyBasic(h.project), h.persistCalls)
	}

	// 草稿不被同项目 EnsureProject 覆盖；切项目时重建；ResetBasic 放弃修改。
	c.Basic.Name = "正在输入未保存"
	c.EnsureProject(h.project)
	if c.Basic.Name != "正在输入未保存" {
		t.Error("同项目 EnsureProject 不应覆盖用户输入")
	}
	st := h.project
	st.ID = "p2"
	st.Name = "另一个项目"
	h.project = st
	c.EnsureProject(h.project)
	if c.Basic.Name != "另一个项目" {
		t.Fatalf("切项目必须重建草稿防串草稿：%q", c.Basic.Name)
	}
	c.Basic.Name = "临时改动"
	c.ResetBasic(h.project)
	if c.Basic.Name != "另一个项目" {
		t.Error("ResetBasic 应恢复项目当前名称")
	}

	// 项目不存在与落盘失败分支。
	c.Basic.Name = "X"
	if c.SaveBasic(h, "unknown") || c.BasicErr == "" {
		t.Error("保存不存在的项目应失败")
	}
	c.Basic.Name = "X"
	h.persistOK = false
	if c.SaveBasic(h, "p2") || c.BasicErr == "" {
		t.Error("落盘失败应返回 false")
	}
	h.persistOK = true
}

func TestGroupControllerActions(t *testing.T) {
	p := domain.Project{
		ID: "p1",
		Tasks: []domain.Task{
			{ID: "t1", Name: "编译", Group: "开发"},
			{ID: "t2", Name: "部署"},
		},
	}
	h := newFakeHost(p)
	c := NewController()
	c.EnsureProject(p)

	// 新建失败只保留本组输入并写本组错误，成功只清空本组输入与错误。
	c.NewGroupTask = "  "
	if c.AddGroup(h, "p1", GroupKindTask) || c.GroupErrTask == "" || c.NewGroupTask != "  " {
		t.Errorf("空分组名应报错并保留输入：%+v", c)
	}
	c.NewGroupTask = "开发"
	if c.AddGroup(h, "p1", GroupKindTask) || c.GroupErrTask == "" {
		t.Error("重名分组应报错")
	}
	c.NewGroupTask = "未分组"
	if c.AddGroup(h, "p1", GroupKindTask) {
		t.Error("保留名未分组不应允许新建")
	}
	// 任务组报错期间预置服务器与账号组草稿：互不清空、不串错误。
	c.NewGroupServer = "服务器草稿"
	c.NewGroupAccount = "账号草稿"
	c.GroupErrServer = "服务器已有错误"
	c.NewGroupTask = " 测试 "
	if !c.AddGroup(h, "p1", GroupKindTask) || c.NewGroupTask != "" || c.GroupErrTask != "" {
		t.Fatalf("新建分组应成功并清空本组输入与错误：%+v", c)
	}
	if c.NewGroupServer != "服务器草稿" || c.NewGroupAccount != "账号草稿" || c.GroupErrServer != "服务器已有错误" {
		t.Fatalf("任务组新建成功不得影响其他组草稿与错误：server=%q account=%q serverErr=%q",
			c.NewGroupServer, c.NewGroupAccount, c.GroupErrServer)
	}
	if c.GroupDraft(GroupKindServer) != &c.NewGroupServer || c.GroupErrPtr(GroupKindAccount) != &c.GroupErrAccount ||
		c.GroupDraft("bogus") != nil || c.GroupErrPtr("bogus") != nil {
		t.Fatal("GroupDraft / GroupErrPtr 应返回对应字段地址且未知种类返回 nil")
	}
	if c.AddGroup(h, "p1", "bogus") {
		t.Fatal("未知分组种类新建应直接返回 false")
	}
	if got := h.project.TaskGroupNames(); !reflect.DeepEqual(got, []string{"开发", "测试"}) {
		t.Fatalf("分组名列表：%v", got)
	}

	// 指派成员到分组与未分组。
	if !c.AssignGroup(h, "p1", GroupKindTask, "t2", "测试") || h.project.Tasks[1].Group != "测试" {
		t.Error("任务应指派到测试组")
	}
	if !c.AssignGroup(h, "p1", GroupKindTask, "t1", domain.UngroupedTitle) || h.project.Tasks[0].Group != "" {
		t.Error("指派未分组应清空 Group")
	}
	if c.AssignGroup(h, "p1", GroupKindTask, "bad-id", "测试") {
		t.Error("不存在的成员指派应返回 false")
	}
	if c.AssignGroup(h, "missing", GroupKindTask, "t1", "测试") {
		t.Error("不存在项目指派应返回 false")
	}

	// 重命名弹层：校验失败保留弹层，成功后关闭并同步成员。
	c.OpenRename(GroupKindTask, "测试")
	if !c.RenameOpen || c.RenameName != "测试" {
		t.Fatal("OpenRename 状态异常")
	}
	c.RenameName = ""
	if c.SubmitRename(h, "p1") || c.RenameErr == "" || !c.RenameOpen {
		t.Errorf("重命名为空名应失败并保留弹层：%q", c.RenameErr)
	}
	c.RenameName = "质量"
	if !c.SubmitRename(h, "p1") || c.RenameOpen {
		t.Fatalf("合法重命名应成功关闭弹层：%s", c.RenameErr)
	}
	if h.project.Tasks[1].Group != "质量" {
		t.Errorf("重命名后成员应同步到质量组：%+v", h.project.Tasks)
	}

	// 解散确认：取消确认不动数据；确认后清空成员标记但保留任务。
	c.AskDissolveGroup(h, "p1", GroupKindTask, "质量", 1)
	// AskConfirm 的 fake 默认 confirmOK=true，所以这里已执行解散；再验证取消分支。
	h.confirmOK = false
	h.project.Tasks[1].Group = "质量"
	c.AskDissolveGroup(h, "p1", GroupKindTask, "质量", 1)
	if h.project.Tasks[1].Group != "质量" {
		t.Error("取消确认不应解散分组")
	}
	if len(h.confirmMessages) == 0 || !strings.Contains(h.confirmMessages[0], "不会删除 1 个任务") {
		t.Errorf("解散任务确认文案应明确不删除任务：%v", h.confirmMessages)
	}

	// 服务器与账号分组走通控制器路径，且非法 kind 安全返回错误。
	h.project.Servers = []domain.ProjectServer{{ServerID: "s1"}}
	h.project.Accounts = []domain.ProjectAccount{{AccountID: "a1"}}

	*c.GroupDraft(GroupKindServer) = "生产"
	if !c.AddGroup(h, "p1", GroupKindServer) {
		t.Error("服务器分组新建失败")
	}
	c.OpenRename(GroupKindServer, "生产")
	c.RenameName = "正式"
	if !c.SubmitRename(h, "p1") {
		t.Fatalf("服务器分组重命名失败：%s", c.RenameErr)
	}
	if !c.AssignGroup(h, "p1", GroupKindServer, "s1", "正式") || h.project.Servers[0].Group != "正式" {
		t.Error("服务器引用指派失败")
	}
	if c.AssignGroup(h, "p1", GroupKindServer, "missing", "正式") {
		t.Error("不存在的服务器引用指派应失败")
	}
	h.confirmOK = true
	c.AskDissolveGroup(h, "p1", GroupKindServer, "正式", 1)
	if h.project.Servers[0].Group != "" || len(h.project.Servers) != 1 {
		t.Errorf("服务器分组解散只清空标记：%+v", h.project.Servers)
	}
	h.confirmOK = true
	c.AskDissolveGroup(h, "missing", GroupKindServer, "x", 0) // confirmOK 触发项目不存在错误分支

	*c.GroupDraft(GroupKindAccount) = "客户"
	if !c.AddGroup(h, "p1", GroupKindAccount) {
		t.Error("账号分组新建失败")
	}
	c.OpenRename(GroupKindAccount, "客户")
	c.RenameName = "外部客户"
	if !c.SubmitRename(h, "p1") {
		t.Fatalf("账号分组重命名失败：%s", c.RenameErr)
	}
	if !c.AssignGroup(h, "p1", GroupKindAccount, "a1", "外部客户") || h.project.Accounts[0].Group != "外部客户" {
		t.Error("账号引用指派失败")
	}
	if c.AssignGroup(h, "p1", GroupKindAccount, "missing", "外部客户") {
		t.Error("不存在的账号引用指派应失败")
	}
	c.AskDissolveGroup(h, "p1", GroupKindAccount, "外部客户", 1)
	if h.project.Accounts[0].Group != "" || len(h.project.Accounts) != 1 {
		t.Errorf("账号分组解散只清空标记：%+v", h.project.Accounts)
	}

	if c.AddGroup(h, "missing", GroupKindTask) || c.SubmitRename(h, "missing") {
		t.Error("项目不存在时新建/重命名应失败")
	}
	if c.AddGroup(h, "p1", "bogus") || c.AssignGroup(h, "p1", "bogus", "x", "y") {
		t.Error("未知分组种类应安全失败")
	}
	c.OpenRename("bogus", "x")
	if c.SubmitRename(h, "p1") {
		t.Error("弹层种类未知时提交应失败")
	}
	c.AskDissolveGroup(h, "p1", "bogus", "x", 0) // 未知 kind 直接忽略不弹确认
}

func TestSectionAndGroupOptions(t *testing.T) {
	if len(Sections()) != 5 || !ValidSection(SectionDocs) || ValidSection("bogus") {
		t.Error("子分类列表应为 5 项且校验正确")
	}
	c := NewController()
	c.SelectSection("bogus")
	if c.Section != SectionBasic {
		t.Error("非法子分类应被忽略")
	}
	c.EnsureProject(domain.Project{ID: "p1"})
	c.SelectSection(SectionServers)
	if c.Section != SectionServers || c.PendingAnchor() != SectionServers {
		t.Error("合法点击子分类应更新高亮并登记锚点请求")
	}
	c.SelectSection(SectionServers) // 重复点击同一项也重新登记锚点跳转
	if c.PendingAnchor() != SectionServers || c.NewGroupTask != "" {
		t.Errorf("重复点击同项应保持锚点跳转请求：pending=%q NewGroupTask=%q", c.PendingAnchor(), c.NewGroupTask)
	}
	c.SyncActiveSection(SectionTasks) // spy 路径只改高亮，不动 pending
	if c.Section != SectionTasks || c.PendingAnchor() != SectionServers {
		t.Errorf("spy 高亮与 pending 应分离：Section=%q pending=%q", c.Section, c.PendingAnchor())
	}
	c.EnsureProject(domain.Project{ID: "p1"})
	if c.Section != SectionTasks || c.PendingAnchor() != SectionServers {
		t.Errorf("同项目 EnsureProject 不应重置子分类或 pending：%s %q", c.Section, c.PendingAnchor())
	}
	c.Section = ""
	c.EnsureProject(domain.Project{ID: "p1"})
	if c.Section != SectionBasic {
		t.Errorf("空子分类应回落基本信息：%s", c.Section)
	}

	opts := GroupOptions([]string{"A", "B"})
	if !reflect.DeepEqual(opts, []string{domain.UngroupedTitle, "A", "B"}) {
		t.Errorf("下拉选项首项应为未分组：%v", opts)
	}
	if GroupFromOption(" 未分组 ") != "" || GroupFromOption(" 开发 ") != "开发" {
		t.Error("GroupFromOption 规范化异常")
	}
	if GroupSelectLabel("") != domain.UngroupedTitle || GroupSelectLabel(" A ") != "A" {
		t.Error("GroupSelectLabel 显示转换异常")
	}
}

func TestDocRuleActions(t *testing.T) {
	p := domain.Project{ID: "p1", DocExcludeDirs: []string{"tmp"}}
	h := newFakeHost(p)
	c := NewController()
	c.EnsureProject(p)

	for _, bad := range []string{"", "../x", "/abs", "tmp"} {
		c.DocRuleDraft = bad
		if c.AddDocRule(h, "p1") || c.DocRuleErr == "" {
			t.Errorf("规则 %q 应被拒绝并提示：%+v", bad, c)
		}
	}
	if len(h.refreshIDs) != 0 {
		t.Fatal("校验失败不应触发文档刷新")
	}

	c.DocRuleDraft = " docs/草稿/ "
	if !c.AddDocRule(h, "p1") || c.DocRuleDraft != "" || c.DocRuleErr != "" {
		t.Fatalf("合法规则应添加成功并清空草稿：%+v", c)
	}
	if !reflect.DeepEqual(h.project.DocExcludeDirs, []string{"tmp", "docs/草稿"}) || len(h.refreshIDs) != 1 {
		t.Fatalf("规则应落盘并刷新扫描：%v %v", h.project.DocExcludeDirs, h.refreshIDs)
	}

	c.DocRuleDraft = "   "
	c.DocRuleDraft = "./tmp/"
	if c.AddDocRule(h, "p1") || !strings.Contains(c.DocRuleErr, "已存在") {
		t.Errorf("规范化后重复的规则应提示已存在：%q", c.DocRuleErr)
	}

	if !c.RemoveDocRule(h, "p1", "./tmp") {
		t.Fatal("移除存在的规则应返回 true")
	}
	if !reflect.DeepEqual(h.project.DocExcludeDirs, []string{"docs/草稿"}) || len(h.refreshIDs) != 2 {
		t.Errorf("移除规则后应立即落盘并刷新：%v", h.project.DocExcludeDirs)
	}
	if !c.RemoveDocRule(h, "p1", "docs/草稿") || h.project.DocExcludeDirs != nil {
		t.Errorf("移除全部规则后应成功且回到 nil（omitempty）：%v", h.project.DocExcludeDirs)
	}
	if c.RemoveDocRule(h, "p1", "../bad") { // 非法移除直接忽略并返回 false
		t.Error("非法规则移除应返回 false")
	}

	// 项目不存在时静默返回 false：不落盘、不刷新扫描、不弹成功提示。
	h.project.DocExcludeDirs = []string{"tmp"}
	beforePersists, beforeRefresh, beforeNotices := h.persistCalls, len(h.refreshIDs), len(h.notices)
	if c.RemoveDocRule(h, "missing", "tmp") {
		t.Error("项目不存在时 RemoveDocRule 应返回 false")
	}
	if h.persistCalls != beforePersists || len(h.refreshIDs) != beforeRefresh || len(h.notices) != beforeNotices {
		t.Errorf("项目不存在时不应 Persist/Refresh/成功提示：persists %d->%d refresh %d->%d notices %d->%d",
			beforePersists, h.persistCalls, beforeRefresh, len(h.refreshIDs), beforeNotices, len(h.notices))
	}

	// 项目缺失添加与落盘失败分支。
	if c.AddDocRule(h, "missing") || c.DocRuleErr == "" {
		t.Error("项目缺失添加规则应失败")
	}
	c.DocRuleDraft = "build2"
	h.persistOK = false
	if c.AddDocRule(h, "p1") || c.DocRuleErr == "" {
		t.Error("落盘失败添加规则应返回 false")
	}
	beforeRefresh = len(h.refreshIDs)
	if c.RemoveDocRule(h, "p1", "tmp") || len(h.errNotices) == 0 || len(h.refreshIDs) != beforeRefresh {
		t.Error("落盘失败移除规则应返回 false、提示错误且不刷新扫描")
	}
}
