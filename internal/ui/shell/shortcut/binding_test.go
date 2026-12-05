// 文件：internal/ui/shell/shortcut/binding_test.go
// 功能：验证快捷键文本编解码、非法输入拒绝与动作注册表完整性。
// 作者：Portal
// 日期：2026-12-05

package shortcut

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestBindingCodec 验证键位编解码：持久化文本、界面显示与解析往返。
func TestBindingCodec(t *testing.T) {
	cmd := ModifierLabel("⌘", "Ctrl+")
	alt := ModifierLabel("⌥", "Alt+")
	ctrl := ModifierLabel("⌃", "Ctrl+")
	shift := ModifierLabel("⇧", "Shift+")

	ctrlAltText, ctrlAltLabel := "alt+ctrl+1", alt+ctrl+"1"
	if ui.Cmd == ui.Ctrl {
		ctrlAltText, ctrlAltLabel = "cmd+alt+1", cmd+alt+"1"
	}

	cases := []struct {
		mods        ui.Modifiers
		key         ui.Key
		text, label string
	}{
		{ui.Cmd, ui.KeyN, "cmd+n", cmd + "N"},
		{ui.Cmd | ui.Shift, ui.KeyC, "cmd+shift+c", cmd + shift + "C"},
		{ui.Cmd, ui.KeyComma, "cmd+comma", cmd + ","},
		{ui.Cmd, ui.KeyBackspace, "cmd+backspace", cmd + "⌫"},
		{ui.Ctrl | ui.Alt, ui.Key1, ctrlAltText, ctrlAltLabel},
		{ui.Cmd | ui.Shift, ui.KeyF12, "cmd+shift+f12", cmd + shift + "F12"},
	}
	for _, c := range cases {
		if got := FormatBinding(c.mods, c.key); got != c.text {
			t.Errorf("FormatBinding(%v, %v) = %q，期望 %q", c.mods, c.key, got, c.text)
		}
		if got := BindingLabel(c.mods, c.key); got != c.label {
			t.Errorf("BindingLabel(%v, %v) = %q，期望 %q", c.mods, c.key, got, c.label)
		}
		mods, key, ok := ParseBinding(c.text)
		if !ok || mods != c.mods || key != c.key {
			t.Errorf("ParseBinding(%q) = %v, %v, %v；期望 %v, %v, true", c.text, mods, key, ok, c.mods, c.key)
		}
	}
}

// TestParseBindingRejects 验证非法持久化文本被拒。
func TestParseBindingRejects(t *testing.T) {
	for _, s := range []string{
		"", "n", "cmd", "cmd+n+x", "cmd+cmd+n", "cmd+unknown+n", "hyper+n",
	} {
		if mods, key, ok := ParseBinding(s); ok {
			t.Errorf("ParseBinding(%q) 应失败，却得到 %v, %v", s, mods, key)
		}
	}
}

// TestActionsHaveDescriptions 验证每个动作都有独立说明、合法分组和默认主键。
func TestActionsHaveDescriptions(t *testing.T) {
	groups := make(map[string]bool, len(GroupOrder()))
	for _, group := range GroupOrder() {
		groups[group] = true
	}
	seen := make(map[string]bool)
	for _, act := range Actions() {
		if seen[act.ID] {
			t.Errorf("动作 ID 重复：%s", act.ID)
		}
		seen[act.ID] = true
		if !groups[act.Group] {
			t.Errorf("动作 %s 的分组 %q 不在展示顺序中", act.ID, act.Group)
		}
		if strings.TrimSpace(act.Description) == "" || act.Description == act.Label {
			t.Errorf("动作 %s 应有独立的功能描述", act.ID)
		}
		if _, ok := keyNames[act.Key]; !ok {
			t.Errorf("动作 %s 的默认主键不可持久化", act.ID)
		}
		if _, ok := ActionOf(act.ID); !ok {
			t.Errorf("ActionOf(%s) 应能反查自身", act.ID)
		}
	}
	if _, ok := ActionOf("unknown"); ok {
		t.Error("未知动作不应返回成功")
	}
	if len(NavActionIDs) != len(tabLabels) {
		t.Fatalf("导航动作 %d 个、页签名称 %d 个，数量不一致", len(NavActionIDs), len(tabLabels))
	}
}
