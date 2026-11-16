// 文件：internal/ui/settingsstate/state_test.go
// 功能：设置域状态包的纯函数测试：主题选项与取值映射。
// 作者：Portal
// 日期：2026-11-15

package settingsstate

import "testing"

// TestThemeOptions 验证主题下拉的选项数量与顺序。
func TestThemeOptions(t *testing.T) {
	got := ThemeOptions()
	want := []string{ThemeLightLabel, ThemeDarkLabel, ThemeSystemLabel}
	if len(got) != len(want) {
		t.Fatalf("选项数量 = %d，期望 %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("第 %d 项 = %q，期望 %q", i, got[i], want[i])
		}
	}
}

// TestThemeRoundTrip 验证显示名与外观取值互逆，非法值回落「跟随系统」。
func TestThemeRoundTrip(t *testing.T) {
	for _, choice := range []string{ThemeLight, ThemeDark, ThemeSystem} {
		label := ThemeLabel(choice)
		if got := ThemeChoiceOfLabel(label); got != choice {
			t.Errorf("ThemeChoiceOfLabel(%q) = %q，期望 %q", label, got, choice)
		}
	}
	if got := ThemeChoice("nonsense"); got != ThemeSystem {
		t.Errorf("非法取值应回落 %q，得到 %q", ThemeSystem, got)
	}
	if got := ThemeChoiceOfLabel("nonsense"); got != ThemeSystem {
		t.Errorf("非法显示名应回落 %q，得到 %q", ThemeSystem, got)
	}
}

// TestThemeSetting 验证「跟随系统」落空串，浅色 / 深色原样保存。
func TestThemeSetting(t *testing.T) {
	if got := ThemeSetting(ThemeSystem); got != "" {
		t.Errorf("跟随系统应存空串，得到 %q", got)
	}
	if got := ThemeSetting(ThemeLight); got != ThemeLight {
		t.Errorf("浅色应原样保存，得到 %q", got)
	}
	if got := ThemeSetting(ThemeDark); got != ThemeDark {
		t.Errorf("深色应原样保存，得到 %q", got)
	}
}
