// 文件：internal/ui/settingsstate/markdown_test.go
// 功能：验证 Markdown 预览设置的显示名映射与归一化逻辑。
// 作者：Portal
// 日期：2026-12-30

package settingsstate

import (
	"testing"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/design"
)

// TestMarkdownMappings 验证预设 / 代码高亮的显示名与取值可以双向还原，未知项回落默认。
func TestMarkdownMappings(t *testing.T) {
	labels := MarkdownPresetOptions()
	if len(labels) != len(design.MarkdownPresets()) {
		t.Fatalf("预设选项数应与内置预设一致：%d", len(labels))
	}
	for _, p := range design.MarkdownPresets() {
		if got := MarkdownPresetLabel(p.ID); got != p.Label {
			t.Fatalf("预设 %q 显示名 = %q，期望 %q", p.ID, got, p.Label)
		}
		if got := MarkdownPresetID(p.Label); got != p.ID {
			t.Fatalf("预设显示名 %q 反解为 %q，期望 %q", p.Label, got, p.ID)
		}
	}
	if MarkdownPresetLabel("missing") != MarkdownPresetLabel(design.MarkdownPresetGraphite) {
		t.Error("未知预设应显示默认预设名")
	}
	if MarkdownPresetID("不存在") != design.MarkdownPresetGraphite {
		t.Error("未知预设显示名应回落默认预设 ID")
	}

	for _, value := range []string{design.MarkdownCodeAuto, design.MarkdownCodeContrast, "unknown"} {
		label := MarkdownCodeThemeLabel(value)
		if got := MarkdownCodeThemeOfLabel(label); value == design.MarkdownCodeContrast && got != value {
			t.Fatalf("代码高亮 %q 反解为 %q", value, got)
		}
	}
	if MarkdownCodeThemeOfLabel("不存在") != design.MarkdownCodeAuto {
		t.Error("未知代码高亮显示名应回落跟随主题")
	}
}

// TestNormalizeMarkdownStyleDefaults 验证零值与默认预设归一为零值，默认预设名不落盘。
func TestNormalizeMarkdownStyleDefaults(t *testing.T) {
	if got := NormalizeMarkdownStyle(domain.MarkdownStyle{}); got != (domain.MarkdownStyle{}) {
		t.Fatalf("零值应保持零值：%+v", got)
	}
	got := NormalizeMarkdownStyle(domain.MarkdownStyle{
		Preset:     design.MarkdownPresetGraphite,
		FontSize:   design.FontBody,
		LineHeight: design.LineRelaxed,
	})
	if got != (domain.MarkdownStyle{}) {
		t.Fatalf("默认预设与其默认值应归一为零值：%+v", got)
	}
}

// TestNormalizeMarkdownStyleClamps 验证非法预设 / 链接色 / 越界数值 / 代码高亮被修正。
func TestNormalizeMarkdownStyleClamps(t *testing.T) {
	cases := []struct {
		name string
		in   domain.MarkdownStyle
		want domain.MarkdownStyle
	}{
		{
			name: "未知预设清空",
			in:   domain.MarkdownStyle{Preset: "missing"},
			want: domain.MarkdownStyle{},
		},
		{
			name: "合法链接色格式化",
			in:   domain.MarkdownStyle{LinkColor: "rgb(255, 136, 0)"},
			want: domain.MarkdownStyle{LinkColor: "#FF8800"},
		},
		{
			name: "非法链接色清空",
			in:   domain.MarkdownStyle{LinkColor: "not-a-color"},
			want: domain.MarkdownStyle{},
		},
		{
			name: "字号与行高夹取",
			in:   domain.MarkdownStyle{FontSize: 99, LineHeight: 0.1},
			want: domain.MarkdownStyle{FontSize: design.MarkdownFontSizeMax, LineHeight: design.MarkdownLineHeightMin},
		},
		{
			name: "未知代码高亮清空",
			in:   domain.MarkdownStyle{CodeTheme: "neon"},
			want: domain.MarkdownStyle{},
		},
		{
			name: "有效自定义原样保留",
			in:   domain.MarkdownStyle{Preset: "compact", LinkColor: "#FF8800", FontSize: 15, LineHeight: 1.7, CodeTheme: design.MarkdownCodeContrast},
			want: domain.MarkdownStyle{Preset: "compact", LinkColor: "#FF8800", FontSize: 15, LineHeight: 1.7, CodeTheme: design.MarkdownCodeContrast},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := NormalizeMarkdownStyle(tc.in); got != tc.want {
				t.Fatalf("归一化结果 = %+v，期望 %+v", got, tc.want)
			}
		})
	}
}

// TestMarkdownHasCustom 验证任意偏离默认的项都会让「恢复默认风格」入口显示。
func TestMarkdownHasCustom(t *testing.T) {
	if MarkdownHasCustom(domain.MarkdownStyle{}) {
		t.Error("零值不应算自定义")
	}
	for _, style := range []domain.MarkdownStyle{
		{Preset: design.MarkdownPresetCompact},
		{LinkColor: "#FF8800"},
		{FontSize: 15},
		{LineHeight: 1.7},
		{CodeTheme: design.MarkdownCodeContrast},
	} {
		if !MarkdownHasCustom(style) {
			t.Errorf("%+v 应算自定义", style)
		}
	}
}
