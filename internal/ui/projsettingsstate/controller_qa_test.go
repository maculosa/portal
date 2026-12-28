// 文件：controller_qa_test.go
// 功能：独立质量验收补充测试：异步解散确认跨项目/跨种类隔离、切子分类与重绘草稿保留、跨项目草稿隔离。
// 作者：石可验（QA）
// 日期：2026-12-28

package projsettingsstate

import (
	"testing"

	"cc.banmao.portal/portal/internal/domain"
)

// qaDeferredHost 支持多项目与手动延迟触发确认回调的假宿主。
type qaDeferredHost struct {
	projects  map[string]*domain.Project
	confirms  []func()
	persisted int
	errs      []string
}

func (h *qaDeferredHost) ProjectByID(id string) (*domain.Project, bool) {
	p, ok := h.projects[id]
	return p, ok
}

func (h *qaDeferredHost) UpdateProject(id string, fn func(*domain.Project)) bool {
	p, ok := h.projects[id]
	if !ok {
		return false
	}
	fn(p)
	return true
}

func (h *qaDeferredHost) Persist() bool        { h.persisted++; return true }
func (h *qaDeferredHost) NotifySuccess(string) {}
func (h *qaDeferredHost) NotifyError(m string) { h.errs = append(h.errs, m) }
func (h *qaDeferredHost) AskConfirm(_, _, _ string, onOK func()) {
	h.confirms = append(h.confirms, onOK)
}
func (h *qaDeferredHost) RefreshDocExclusions(string) {}

func TestQADissolveAsyncCallbackCrossProjectAndKindIsolation(t *testing.T) {
	h := &qaDeferredHost{projects: map[string]*domain.Project{
		"pa": {
			ID: "pa", Name: "项目A", TaskGroups: []string{"dev"},
			Tasks:   []domain.Task{{ID: "ta1", Group: "dev"}, {ID: "ta2", Group: "other"}},
			Servers: []domain.ProjectServer{{ServerID: "sa1", Group: "dev"}},
		},
		"pb": {
			ID: "pb", Name: "项目B", TaskGroups: []string{"dev"},
			Tasks:   []domain.Task{{ID: "tb1", Group: "dev"}},
			Servers: []domain.ProjectServer{{ServerID: "sb1", Group: "dev"}},
		},
	}}
	c := NewController()
	c.EnsureProject(*h.projects["pa"])

	// 连续发起 3 个确认（同一分组名跨种类、跨项目），均先不回调。
	c.AskDissolveGroup(h, "pa", GroupKindTask, "dev", 1)
	c.AskDissolveGroup(h, "pb", GroupKindTask, "dev", 1)
	c.AskDissolveGroup(h, "pa", GroupKindServer, "dev", 1)
	if len(h.confirms) != 3 || h.persisted != 0 {
		t.Fatalf("确认弹窗期间不应提前写盘：confirms=%d persisted=%d", len(h.confirms), h.persisted)
	}

	// 弹窗期间用户切换到项目 B，并切换子分类、输入草稿。
	c.SelectSection(SectionTasks)
	c.NewGroupTask = "B项目草稿"
	c.EnsureProject(*h.projects["pb"])

	// 以乱序触发回调：B 任务 -> A 任务 -> A 服务器。
	h.confirms[1]()
	pa, pb := h.projects["pa"], h.projects["pb"]
	if pa.Tasks[0].Group != "dev" || pb.Tasks[0].Group != "" {
		t.Fatalf("确认 B 的任务组不应改 A：pa=%+v pb=%+v", pa.Tasks, pb.Tasks)
	}
	if pb.Servers[0].Group != "dev" || pb.Tasks[0].ID != "tb1" {
		t.Fatalf("解散任务分组不应动服务器引用或删除任务：pb=%+v", pb)
	}
	h.confirms[0]()
	if pa.Tasks[0].Group != "" || pa.Tasks[0].ID != "ta1" || pa.Tasks[1].Group != "other" {
		t.Fatalf("确认 A 任务组后应只清空 A 对应任务 Group：%+v", pa.Tasks)
	}
	// 此时 A 的服务器组确认尚未触发，不能串种类提前清空。
	if pa.Servers[0].Group != "dev" {
		t.Fatalf("任务组确认不应提前清空服务器组：%+v", pa.Servers)
	}
	h.confirms[2]()
	if pa.Servers[0].Group != "" || len(pa.Servers) != 1 {
		t.Fatalf("A 服务器组确认后应清空引用 Group 且保留引用：%+v", pa.Servers)
	}
	if h.persisted != 3 || len(h.errs) != 0 {
		t.Fatalf("每次确认应各落盘一次且无错误：persisted=%d errs=%v", h.persisted, h.errs)
	}
}

func TestQADraftSectionSwitchRedrawAndProjectSwitch(t *testing.T) {
	pa := domain.Project{ID: "pa", Name: "甲项目", Owner: "甲归属", Tags: []string{"a"}}
	pb := domain.Project{ID: "pb", Name: "乙项目", Owner: "乙归属", Tags: []string{"b"}}
	c := NewController()
	c.EnsureProject(pa)

	c.Basic.Name = "甲项目未保存草稿"
	c.Basic.TagsText = "a, draft"
	c.DocRuleDraft = "docs/tmp"
	c.SelectSection(SectionTasks)
	c.SelectSection(SectionBasic)
	if c.Basic.Name != "甲项目未保存草稿" || c.Basic.TagsText != "a, draft" {
		t.Fatalf("同项目切子分类再切回不应丢失基本信息草稿：%+v", c.Basic)
	}
	// 同项目后台重绘/刷新重复 EnsureProject 不覆盖正在编辑的内容。
	c.EnsureProject(pa)
	if c.Basic.Name != "甲项目未保存草稿" || c.DocRuleDraft != "docs/tmp" {
		t.Fatalf("同项目重复 EnsureProject 不应覆盖草稿：%+v draft=%q", c.Basic, c.DocRuleDraft)
	}

	// 切到项目 B：草稿、排除输入、重命名弹层全部重置为 B 的值，绝不串项目。
	c.NewGroupTask = "A的任务组草稿"
	c.NewGroupServer = "A的服务器组草稿"
	c.NewGroupAccount = "A的账号组草稿"
	c.GroupErrServer = "A的服务器组错误"
	c.OpenRename(GroupKindTask, "A旧组名")
	c.EnsureProject(pb)
	if c.Basic.Name != "乙项目" || c.Basic.Owner != "乙归属" || c.DirtyBasic(pb) {
		t.Fatalf("切项目后基本信息草稿应来自 B：%+v", c.Basic)
	}
	if c.NewGroupTask != "" || c.NewGroupServer != "" || c.NewGroupAccount != "" ||
		c.GroupErrTask != "" || c.GroupErrServer != "" || c.GroupErrAccount != "" ||
		c.DocRuleDraft != "" || c.RenameOpen {
		t.Fatalf("切项目后应清空三类分组草稿、错误与临时弹层：%+v", c)
	}

	// 项目 B 中输入的草稿也不能污染项目 A；切回 A 恢复 A 的已保存值。
	c.Basic.Name = "乙未保存名"
	c.EnsureProject(pa)
	if c.Basic.Name != "甲项目" {
		t.Fatalf("切回 A 应恢复 A 已保存名称而非 B 草稿：%q", c.Basic.Name)
	}
}
