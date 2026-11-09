// 文件：glass_test.go
// 功能：验证提示色标取主题里的成功 / 警告 / 危险色，普通信息不画色标。
// 作者：Portal
// 日期：2026-11-09

package widget

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestToastMarkerColor 校验色标分别取主题里的成功 / 警告 / 危险色，普通信息不画色标。
func TestToastMarkerColor(t *testing.T) {
	th := ui.LightTheme()
	cases := []struct {
		typ   string
		want  ui.Color
		drawn bool
	}{
		{"success", th.Success, true},
		{"warning", th.Warning, true},
		{"error", th.Danger, true},
		{"", ui.Color{}, false},
		{"unknown", ui.Color{}, false},
	}
	for _, tc := range cases {
		got, ok := toastMarkerColor(th, tc.typ)
		if ok != tc.drawn {
			t.Errorf("toastMarkerColor(%q) 是否绘制 = %v，期望 %v", tc.typ, ok, tc.drawn)
			continue
		}
		if ok && got != tc.want {
			t.Errorf("toastMarkerColor(%q) 颜色 = %v，期望 %v", tc.typ, got, tc.want)
		}
	}
}
