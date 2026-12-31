// 文件：internal/ui/shell/notes/controller_test.go
// 功能：备注草稿控制器与编辑 / 预览模式的单元测试：进入预览前先落盘、退出只改模式、
//       切项目 / 切页签 / 移除项目 / 重置后回到编辑态。
// 作者：Portal
// 日期：2026-12-30

package notes

import (
	"testing"

	"cc.banmao.portal/portal/internal/domain"
)

// fakeHost 是 Host 的测试替身：内存里的项目表 + 调用记录。
type fakeHost struct {
	projects  map[string]*domain.Project // 项目表（按 ID）
	updated   []string                   // UpdateNotes 收到的文本
	persisted int                        // PersistNotes 调用次数
	visible   bool                       // NotesVisible 的返回值
}

// Project 按 ID 返回项目。
func (h *fakeHost) Project(id string) (*domain.Project, bool) {
	p, ok := h.projects[id]
	return p, ok
}

// UpdateNotes 把备注写回项目并记录文本。
func (h *fakeHost) UpdateNotes(id, text string) {
	h.updated = append(h.updated, text)
	if p, ok := h.projects[id]; ok {
		p.Notes = text
	}
}

// PersistNotes 记录一次落盘。
func (h *fakeHost) PersistNotes() { h.persisted++ }

// NotesVisible 返回预设的可见性。
func (h *fakeHost) NotesVisible(string) bool { return h.visible }

// newTestController 构造带两个项目（p1 有旧备注、p2 为空）的控制器与宿主，并装载 p1。
func newTestController() (*Controller, *fakeHost, *domain.Project, *domain.Project) {
	p1 := &domain.Project{ID: "p1", Name: "一", Notes: "旧备注"}
	p2 := &domain.Project{ID: "p2", Name: "二"}
	h := &fakeHost{projects: map[string]*domain.Project{"p1": p1, "p2": p2}, visible: true}
	c := NewController(h)
	c.Sync(p1)
	return c, h, p1, p2
}

// TestControllerPreviewDefaultsAndFlush 验证默认是编辑态；带着未保存草稿进入预览前
// 先落盘（写回项目 + 落盘一次）；退出预览只改模式、不重复写入。
func TestControllerPreviewDefaultsAndFlush(t *testing.T) {
	c, h, p1, _ := newTestController()
	if c.Preview() {
		t.Fatal("默认应为编辑态")
	}
	*c.Text() = "# 标题"
	c.SetPreview(true)
	if !c.Preview() {
		t.Fatal("SetPreview(true) 应进入预览态")
	}
	if len(h.updated) != 1 || h.updated[0] != "# 标题" || h.persisted != 1 {
		t.Fatalf("进入预览前应先落盘草稿：updated=%v persisted=%d", h.updated, h.persisted)
	}
	if p1.Notes != "# 标题" {
		t.Errorf("落盘应把备注写回项目：%q", p1.Notes)
	}
	c.SetPreview(false)
	if c.Preview() {
		t.Error("SetPreview(false) 应回到编辑态")
	}
	if len(h.updated) != 1 || h.persisted != 1 {
		t.Errorf("退出预览不应再次落盘：updated=%v persisted=%d", h.updated, h.persisted)
	}
}

// TestControllerSetPreviewSkipsUnchangedDraft 验证草稿与已保存内容一致时进入预览不写入。
func TestControllerSetPreviewSkipsUnchangedDraft(t *testing.T) {
	c, h, _, _ := newTestController()
	c.SetPreview(true)
	if !c.Preview() {
		t.Fatal("应进入预览态")
	}
	if len(h.updated) != 0 || h.persisted != 0 {
		t.Errorf("无改动时进入预览不应落盘：updated=%v persisted=%d", h.updated, h.persisted)
	}
}

// TestControllerSyncFlushesOldAndResetsPreview 验证切换项目：旧草稿落盘、装载新项目备注、
// 回到编辑态。
func TestControllerSyncFlushesOldAndResetsPreview(t *testing.T) {
	c, h, p1, p2 := newTestController()
	*c.Text() = "新备注"
	c.SetPreview(true)  // 已落盘一次并进入预览
	*c.Text() = "预览后改的" // 预览态下继续改草稿（例如外部写入）
	c.Sync(p2)
	if c.Preview() {
		t.Error("切换项目后应回到编辑态")
	}
	if p1.Notes != "预览后改的" {
		t.Errorf("切换项目前应落盘旧草稿：%q", p1.Notes)
	}
	if *c.Text() != p2.Notes || *c.Text() != "" {
		t.Errorf("应装载新项目的备注：%q", *c.Text())
	}
	if h.persisted != 2 {
		t.Errorf("应落盘两次（预览前 + 切项目）：%d", h.persisted)
	}
}

// TestControllerFlushIfHidden 验证备注区不在前台时落盘并回到编辑态；在前台时不动。
func TestControllerFlushIfHidden(t *testing.T) {
	c, h, p1, _ := newTestController()
	*c.Text() = "离开前"
	c.SetPreview(true) // 预览态（草稿已落盘）
	h.persisted = 0
	h.updated = nil
	*c.Text() = "隐藏前改的"
	h.visible = true
	c.FlushIfHidden()
	if !c.Preview() || len(h.updated) != 0 {
		t.Errorf("备注区在前台时不应落盘或退出预览：preview=%v updated=%v", c.Preview(), h.updated)
	}
	h.visible = false
	c.FlushIfHidden()
	if c.Preview() {
		t.Error("备注区隐藏后应回到编辑态")
	}
	if p1.Notes != "隐藏前改的" || h.persisted != 1 {
		t.Errorf("隐藏时应落盘草稿：notes=%q persisted=%d", p1.Notes, h.persisted)
	}
}

// TestControllerDropAndReset 验证移除其它项目不影响当前状态；移除当前项目或重置后
// 清空草稿并回到编辑态。
func TestControllerDropAndReset(t *testing.T) {
	c, _, _, _ := newTestController()
	*c.Text() = "草稿"
	c.SetPreview(true)
	c.Drop("p2")
	if !c.Preview() || *c.Text() != "草稿" {
		t.Errorf("移除其它项目不应影响当前草稿：preview=%v text=%q", c.Preview(), *c.Text())
	}
	c.Drop("p1")
	if c.Preview() || *c.Text() != "" {
		t.Errorf("移除当前项目后应清空并回到编辑态：preview=%v text=%q", c.Preview(), *c.Text())
	}
	// 重新装载后再验证 Reset。
	c, _, _, _ = newTestController()
	c.SetPreview(true)
	c.Reset()
	if c.Preview() || *c.Text() != "" {
		t.Errorf("Reset 后应清空并回到编辑态：preview=%v text=%q", c.Preview(), *c.Text())
	}
}
