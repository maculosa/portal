// 文件：internal/ui/shell/shortcut/controller_test.go
// 功能：验证快捷键控制器的持久化、录制取消、冲突拒绝、重置与设置快照。
// 作者：Portal
// 日期：2026-12-05

package shortcut

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// memoryHost 用内存表模拟 domain.Settings.Shortcuts。
type memoryHost map[string]string

func (h memoryHost) ShortcutOf(id string) string  { return h[id] }
func (h memoryHost) SetShortcut(id, value string) { h[id] = value }

// newTestController 创建带空存储的控制器。
func newTestController() (*Controller, memoryHost) {
	host := memoryHost{}
	return NewController(host), host
}

// TestControllerRecordAndKeymap 验证合法录制立即生效、录回默认清除自定义。
func TestControllerRecordAndKeymap(t *testing.T) {
	c, host := newTestController()
	if _, why := c.Record(ActTaskNew, ui.Cmd|ui.Shift, ui.KeyN); why != "" {
		t.Fatalf("合法键位不应被拒：%s", why)
	}
	if got := host[ActTaskNew]; got != "cmd+shift+n" {
		t.Fatalf("持久化文本 = %q，期望 cmd+shift+n", got)
	}
	b, ok := c.Binding(ActTaskNew)
	if !ok || b.Mods != ui.Cmd|ui.Shift || b.Key != ui.KeyN {
		t.Fatalf("新生效键位 = %+v, %v", b, ok)
	}
	if _, why := c.Record(ActTaskNew, ui.Cmd, ui.KeyN); why != "" {
		t.Fatalf("录回默认不应被拒：%s", why)
	}
	if host[ActTaskNew] != "" {
		t.Fatalf("录回默认应清除自定义，得到 %q", host[ActTaskNew])
	}
}

// TestControllerRecordRejectsConflict 验证同组冲突与非法键不会写入。
func TestControllerRecordRejectsConflict(t *testing.T) {
	c, host := newTestController()
	_, why := c.Record(ActTaskEdit, ui.Cmd, ui.KeyR)
	if want := "与「运行 / 停止任务」冲突"; why != want {
		t.Fatalf("冲突原因 = %q，期望 %q", why, want)
	}
	if host[ActTaskEdit] != "" {
		t.Fatalf("冲突不应写入：%q", host[ActTaskEdit])
	}
	_, why = c.Record(ActGitRefresh, ui.Cmd|ui.Alt, ui.KeyR)
	if why != "" {
		t.Fatalf("跨组同键应允许：%s", why)
	}
	_, why = c.Record(ActTaskEdit, ui.Cmd, ui.KeyQ)
	if why != "与系统快捷键冲突：「退出应用」" {
		t.Fatalf("系统保留键提示 = %q", why)
	}
	_, why = c.Record(ActTaskEdit, ui.Cmd, ui.KeyUnknown)
	if why != "这个键不能作为快捷键" {
		t.Fatalf("未知主键提示 = %q", why)
	}
}

// TestControllerCapture 验证 Esc 取消、合法输入结束录制并返回提示，冲突保持录制。
func TestControllerCapture(t *testing.T) {
	c, _ := newTestController()
	c.StartRecord(ActTaskNew)
	if result := c.Capture(ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyEscape}); !result.Handled ||
		result.Message != "已取消录制" || result.Error || c.Recording() != "" {
		t.Fatalf("Esc 取消结果异常：%+v，recording=%q", result, c.Recording())
	}

	c.StartRecord(ActTaskNew)
	result := c.Capture(ui.InputEvent{Kind: ui.InputKeyDown, Mods: ui.Cmd | ui.Shift, Key: ui.KeyN})
	if !result.Handled || result.Error || result.Message == "" || c.Recording() != "" {
		t.Fatalf("合法录制结果异常：%+v，recording=%q", result, c.Recording())
	}

	c.StartRecord(ActTaskEdit)
	result = c.Capture(ui.InputEvent{Kind: ui.InputKeyDown, Mods: ui.Cmd, Key: ui.KeyR})
	if !result.Handled || !result.Error || result.Message == "" || c.Recording() != ActTaskEdit {
		t.Fatalf("冲突时应保持录制：%+v，recording=%q", result, c.Recording())
	}
	if result := c.Capture(ui.InputEvent{Kind: ui.InputKeyUp, Key: ui.KeyR}); result.Handled {
		t.Error("非 KeyDown 事件不应被录制消费")
	}
}

// TestControllerReset 验证单项重置、冲突拒绝、全部重置与设置快照。
func TestControllerReset(t *testing.T) {
	c, host := newTestController()
	_, _ = c.Record(ActTaskNew, ui.Cmd|ui.Shift, ui.KeyN)
	if !c.HasCustom() {
		t.Fatal("应有自定义键位")
	}
	message, failure, unknown := c.ResetAction(ActTaskNew)
	if unknown || failure != "" || message == "" || host[ActTaskNew] != "" {
		t.Fatalf("单项重置异常：message=%q failure=%q unknown=%v value=%q", message, failure, unknown, host[ActTaskNew])
	}
	if _, _, unknown := c.ResetAction("unknown"); !unknown {
		t.Error("未知动作重置应标记 unknown")
	}

	_, _ = c.Record(ActTaskNew, ui.Cmd|ui.Shift, ui.KeyN)
	c.ResetAll()
	if c.HasCustom() || host[ActTaskNew] != "" {
		t.Fatal("全部重置后不应还有自定义项")
	}

	c.StartRecord(ActTaskNew)
	groups := c.SettingsGroups()
	if len(groups) != len(GroupOrder()) {
		t.Fatalf("设置分组数 = %d，期望 %d", len(groups), len(GroupOrder()))
	}
	found := false
	for _, group := range groups {
		for _, row := range group.Rows {
			if row.ID != ActTaskNew {
				continue
			}
			found = true
			if !row.Recording || row.Custom || row.Label == "" || row.Description == "" || row.Keys == "" {
				t.Fatalf("新建任务设置行异常：%+v", row)
			}
		}
	}
	if !found {
		t.Fatal("设置快照缺少新建任务")
	}
}

// TestControllerFallsBackToDefault 验证无法解析的自定义文本回落默认键位。
func TestControllerFallsBackToDefault(t *testing.T) {
	c, host := newTestController()
	host[ActTaskNew] = "not-a-binding"
	b, ok := c.Binding(ActTaskNew)
	if !ok || b.Mods != ui.Cmd || b.Key != ui.KeyN {
		t.Fatalf("非法自定义项应回落默认：%+v, %v", b, ok)
	}
}
