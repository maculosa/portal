// 文件：internal/ui/shell/markdown_style_test.go
// 功能：验证 Markdown 预览显示设置：预览选项按设置生效与缓存重建、设置页交互
//       （预设 / 链接色 / 代码高亮 / 恢复默认）、「恢复默认外观」连带重置，
//       以及预览正文实际随预设变化字号。
// 作者：Portal
// 日期：2026-12-30

package shell

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/storage"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/settingsstate"
	"cc.banmao.portal/portal/internal/ui/workstate"
)

// TestNoteMDOptionsFollowStyle 验证预览选项随存储的 Markdown 设置重建，设置不变时复用同一份。
func TestNoteMDOptionsFollowStyle(t *testing.T) {
	app, _ := testAppDir(t, t.TempDir(), config{})
	var (
		theme ui.Theme
		got   = new(markdownOptionsProbe)
	)
	tt := ui.NewTester(func(c *ui.Context) {
		theme = *c.Theme()
		got.last = app.noteMDOptions(c)
		_, _ = got.last, theme
	}, 300, 100)
	tt.Frame()
	first := got.last
	if first == nil {
		t.Fatal("首次渲染应建立预览选项")
	}
	if first.Theme.FontSize != design.FontBody || first.Theme.Link != design.WBLink(&theme) {
		t.Fatalf("默认预览主题不对：%+v", first.Theme)
	}
	tt.Frame()
	if got.last != first {
		t.Fatal("主题与设置不变时应复用同一份选项")
	}

	app.SettingsSetMarkdownPreset("紧凑")
	tt.Frame()
	next := got.last
	if next == first {
		t.Fatal("设置变化后应重建预览选项")
	}
	if next.Theme.FontSize != design.FontSmall || next.Theme.LineHeight != design.LineNormal {
		t.Fatalf("紧凑预设未生效：%v %v", next.Theme.FontSize, next.Theme.LineHeight)
	}

	app.SettingsSetMarkdownLinkColor("#E8833A")
	tt.Frame()
	if got := got.last.Theme.Link; got != ui.Hex("#E8833A") {
		t.Fatalf("链接色覆盖未生效：%+v", got)
	}
}

// markdownOptionsProbe 保存一帧里取得的预览选项，便于在测试里比较是否重建。
type markdownOptionsProbe struct {
	last *markdown.Options
}

// TestSettingsMarkdownSectionRenders 验证设置页「外观 · Markdown 预览」小节渲染预设、颜色、
// 字号、行高与代码高亮。
func TestSettingsMarkdownSectionRenders(t *testing.T) {
	app, _ := testAppDir(t, t.TempDir(), config{})
	tt := newSettingsTester(app)
	openSettingsSection(t, tt, "外观")
	scrollMarkdown(t, tt)
	for _, want := range []string{"Markdown 预览", "风格预设", "链接颜色", "正文字号", "正文行高", "代码高亮"} {
		if !tt.HasText(want) {
			t.Fatalf("Markdown 预览小节应显示 %q：%q", want, tt.Texts())
		}
	}
	// 滑块无障碍值应与当前生效的预设默认值一致。
	font, ok := tt.AccessByRole(ui.RoleSlider, "Markdown 正文字号")
	if !ok || font.Now != float64(design.FontBody) {
		t.Fatalf("正文字号滑杆当前值 = %v（找到=%v），期望 %v", font.Now, ok, design.FontBody)
	}
	line, ok := tt.AccessByRole(ui.RoleSlider, "Markdown 正文行高")
	if !ok || line.Now != float64(design.LineRelaxed) {
		t.Fatalf("正文行高滑杆当前值 = %v（找到=%v），期望 %v", line.Now, ok, design.LineRelaxed)
	}
}

// TestSettingsMarkdownPresetAndOverrides 验证在设置页切换预设与代码高亮后立即应用并落盘，
// 重载后仍在；滑块值与宿主 setter 的夹取也符合预期。
func TestSettingsMarkdownPresetAndOverrides(t *testing.T) {
	dir := t.TempDir()
	app, _ := testAppDir(t, dir, config{})
	tt := newSettingsTester(app)
	openSettingsSection(t, tt, "外观")
	scrollMarkdown(t, tt)

	// 展开风格预设下拉并选择「GitHub 风格」。
	if err := tt.Click("Graphite 默认"); err != nil {
		t.Fatalf("展开预设下拉：%v", err)
	}
	if err := tt.Click("GitHub 风格"); err != nil {
		t.Fatalf("选择 GitHub 风格：%v", err)
	}
	tt.Frame()
	if got := app.store.Settings().Markdown.Preset; got != design.MarkdownPresetGithub {
		t.Fatalf("预设未应用：%q", got)
	}

	// 展开代码高亮下拉并选择提亮。
	scrollMarkdown(t, tt)
	if err := tt.Click("跟随主题（默认）"); err != nil {
		t.Fatalf("展开代码高亮下拉：%v", err)
	}
	if err := tt.Click("提亮标记（高对比）"); err != nil {
		t.Fatalf("选择高对比：%v", err)
	}
	tt.Frame()
	if got := app.store.Settings().Markdown.CodeTheme; got != design.MarkdownCodeContrast {
		t.Fatalf("代码高亮未应用：%q", got)
	}

	// 设置页滑块的无障碍值应跟随新预设的默认值（字号 14、行高 1.60）。
	scrollMarkdown(t, tt)
	if info, ok := tt.AccessByRole(ui.RoleSlider, "Markdown 正文字号"); !ok || info.Now != float64(design.FontBody+1) {
		t.Fatalf("GitHub 风格下字号滑杆值 = %v（找到=%v）", info.Now, ok)
	}

	// 宿主 setter：覆盖值越界夹取、与预设默认值相同归零不落盘。
	app.SettingsSetMarkdownFontSize(99)
	if got := app.store.Settings().Markdown.FontSize; got != design.MarkdownFontSizeMax {
		t.Fatalf("字号应夹到上限：%v", got)
	}
	app.SettingsSetMarkdownLineHeight(0.1)
	if got := app.store.Settings().Markdown.LineHeight; got != design.MarkdownLineHeightMin {
		t.Fatalf("行高应夹到下限：%v", got)
	}
	// 调回当前预设的默认字号（GitHub 为 FontBody+1）时视为无覆盖。
	app.SettingsSetMarkdownFontSize(design.FontBody + 1)
	if got := app.store.Settings().Markdown.FontSize; got != 0 {
		t.Fatalf("与预设默认相等的字号应归零：%v", got)
	}
	// 非法链接色不覆盖已有值。
	app.SettingsSetMarkdownLinkColor("#E8833A")
	app.SettingsSetMarkdownLinkColor("not-a-color")
	if got := app.store.Settings().Markdown.LinkColor; got != "#E8833A" {
		t.Fatalf("非法链接色不应覆盖：%q", got)
	}

	reloaded, err := storage.Load(dir)
	if err != nil {
		t.Fatalf("重新加载：%v", err)
	}
	if got := reloaded.Settings().Markdown; got.Preset != design.MarkdownPresetGithub ||
		got.CodeTheme != design.MarkdownCodeContrast || got.LineHeight == 0 || got.LinkColor != "#E8833A" {
		t.Fatalf("设置未落盘：%+v", got)
	}
}

// TestSettingsMarkdownLinkColor 验证设置页用选色器改链接色：生效、写入状态、可恢复默认。
func TestSettingsMarkdownLinkColor(t *testing.T) {
	app, _ := testAppDir(t, t.TempDir(), config{})
	tt := newSettingsTester(app)
	openSettingsSection(t, tt, "外观")
	scrollMarkdown(t, tt)
	if err := tt.Click("链接颜色 自定义颜色"); err != nil {
		t.Fatalf("打开链接色选色器：%v", err)
	}
	scrollIntoColorPanel(t, tt, "链接颜色 颜色值")
	if err := tt.Click("链接颜色 颜色值"); err != nil {
		t.Fatalf("点击颜色值输入框：%v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("#E8833A")
	tt.Frame()
	if got := app.store.Settings().Markdown.LinkColor; got != "#E8833A" {
		t.Fatalf("链接色未应用：%q", got)
	}
	if st := app.SettingsStatus(settingsstate.SectionAppearance); st.Markdown.LinkColor != "#E8833A" || !st.MarkdownCustom {
		t.Fatalf("设置快照未带链接色或自定义标记：%+v", st.Markdown)
	}

	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	scrollMarkdown(t, tt)
	if err := tt.Click("恢复默认链接颜色"); err != nil {
		t.Fatalf("恢复链接色：%v", err)
	}
	tt.Frame()
	if got := app.store.Settings().Markdown.LinkColor; got != "" {
		t.Fatalf("恢复后链接色应为空：%q", got)
	}
}

// TestSettingsResetMarkdown 验证「恢复默认风格」与小节底部「恢复默认外观」都清空 Markdown 自定义，
// 且恢复默认风格只影响 Markdown。
func TestSettingsResetMarkdown(t *testing.T) {
	app, _ := testAppDir(t, t.TempDir(), config{})
	app.SettingsSetMarkdownPreset("紧凑")
	app.SettingsSetMarkdownLinkColor("#E8833A")
	app.SettingsSetMarkdownFontSize(16)
	app.SettingsSetMarkdownLineHeight(1.9)
	app.SettingsSetMarkdownCodeTheme("提亮标记（高对比）")
	app.SettingsSetAccentColor("#123456")
	app.settingsPending = ""

	tt := newSettingsTester(app)
	openSettingsSection(t, tt, "外观")
	scrollMarkdown(t, tt)
	if !tt.HasText("恢复默认风格") {
		t.Fatalf("有自定义时应显示恢复默认风格：%q", tt.Texts())
	}
	if err := tt.Click("恢复默认 Markdown 风格"); err != nil {
		t.Fatalf("点击恢复默认风格：%v", err)
	}
	tt.Frame()
	if got := app.store.Settings().Markdown; got != (domain.MarkdownStyle{}) {
		t.Fatalf("Markdown 设置应全部清空：%+v", got)
	}
	if got := app.store.Settings().AccentColor; got != "#123456" {
		t.Fatalf("恢复默认风格不应影响主色调：%q", got)
	}
	if !tt.HasText("已恢复默认 Markdown 风格") {
		t.Fatalf("应有恢复提示：pending=%q，texts=%q", app.settingsPending, tt.Texts())
	}
	tt.Frame()
	scrollMarkdown(t, tt)
	if tt.HasText("恢复默认风格") {
		t.Fatal("恢复默认后不应再显示恢复默认风格入口")
	}

	// 「恢复默认外观」也要清空 Markdown 设置。
	app.SettingsSetMarkdownPreset("GitHub 风格")
	app.SettingsResetAppearance()
	if got := app.store.Settings().Markdown; got != (domain.MarkdownStyle{}) {
		t.Fatalf("恢复默认外观应清空 Markdown 设置：%+v", got)
	}
}

// TestWorkbenchNotePreviewStyling 验证笔记预览在修改设置后渲染的正文跟随预设变化：
// 切到预览看默认字号下的段落高度，改成紧凑预设后同一段落的可见高度变小。
func TestWorkbenchNotePreviewStyling(t *testing.T) {
	app, _, tt := notesMDAppWithBody(t, "第一段正文内容。\n\n第二段正文内容。")
	tt.Key(ui.Cmd, ui.KeyE)
	tt.Frame()
	if app.workCtl.Notes.Mode != workstate.NoteModePreview {
		t.Fatalf("应进入预览态：%d", app.workCtl.Notes.Mode)
	}
	if !tt.HasText("第一段正文内容。") {
		t.Fatalf("预览应渲染正文：%q", tt.Texts())
	}
	height := func() float32 {
		t.Helper()
		r, ok := tt.Find("第一段正文内容。")
		if !ok || r.H <= 0 {
			t.Fatalf("找不到预览正文：%q", tt.Texts())
		}
		return r.H
	}
	def := height()
	app.SettingsSetMarkdownPreset("紧凑")
	tt.Frame()
	compact := height()
	if compact >= def {
		t.Fatalf("紧凑预设应让正文变矮：%v → %v", def, compact)
	}
}

// scrollMarkdown 把设置窗口右侧滚到底部，让 Markdown 预览小节完整可见。
func scrollMarkdown(t *testing.T, tt *ui.Tester) {
	t.Helper()
	tt.Scroll(settingsWindowWidth/2, settingsTestViewportHeight/2, 0, 2000)
	tt.Frame()
}

// scrollIntoColorPanel 在打开的选色器面板里滚动到目标控件可见。
func scrollIntoColorPanel(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	scroll, ok := tt.Find("链接颜色 颜色面板")
	if !ok {
		return
	}
	target, ok := tt.Find(label)
	if !ok {
		return
	}
	if target.Y < scroll.Y {
		tt.Scroll(scroll.X+scroll.W/2, scroll.Y+scroll.H/2, 0, target.Y-scroll.Y-8)
	} else if target.Y+target.H > scroll.Y+scroll.H {
		tt.Scroll(scroll.X+scroll.W/2, scroll.Y+scroll.H/2, 0, target.Y+target.H-scroll.Y-scroll.H+8)
	}
	tt.Frame()
}
