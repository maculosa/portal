// 文件：internal/ui/shell/appearance_test.go
// 功能：「设置窗口 · 外观分类」重排后的行为与排版测试：卡片列宽与成对字段断点、
//       页头「恢复默认外观」的可见性与二次确认、清空背景历史的二次确认、
//       Markdown 效果预览随设置变化、各背景类型的效果预览与快照，以及
//       交互控件的无障碍名唯一性与常用色选中态。
// 作者：Portal
// 日期：2027-01-02

package shell

import (
	"image"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/settingsstate"
)

// near 判断两个宽度（DIP）是否相差不超过 1，避免浮点误差造成抖动。
func near(got, want float32) bool { return got-want <= 1 && want-got <= 1 }

// TestAppearanceLayoutColumns 验证外观页在三档窗口宽下的卡片内宽与字段列宽：
// 780 → 卡片内宽 472、两列各 228；1120 与 1600 → 卡内宽 766、两列各 375；
// 卡片内宽不足 440 的窄窗口（620 → 312）改成上下堆叠；单字段块不超过 380。
func TestAppearanceLayoutColumns(t *testing.T) {
	cases := []struct {
		width  int
		inner  float32
		column float32
		paired bool
	}{
		{780, 472, 228, true},
		{1120, 766, 375, true},
		{1600, 766, 375, true},
		{620, 312, 312, false},
	}
	for _, tc := range cases {
		app, _ := testAppDir(t, t.TempDir(), config{})
		tt := ui.NewTester(app.settingsView, tc.width, 1200)
		openSettingsSection(t, tt, "外观")

		preview, ok := tt.AccessByRole(ui.RoleImage, "背景效果预览")
		if !ok || !near(preview.Bounds.W, tc.inner) {
			t.Fatalf("窗口宽 %d：预览带宽度 = %v，期望 %v（%v）", tc.width, preview.Bounds.W, tc.inner, ok)
		}
		theme, ok := tt.AccessByRole(ui.RolePopUpButton, "主题")
		if !ok || !near(theme.Bounds.W, tc.column) {
			t.Fatalf("窗口宽 %d：主题字段宽 = %v，期望 %v", tc.width, theme.Bounds.W, tc.column)
		}
		accent, ok := tt.AccessByRole(ui.RoleButton, "主色调 自定义颜色")
		if !ok || !near(accent.Bounds.W, tc.column) {
			t.Fatalf("窗口宽 %d：主色调字段宽 = %v，期望 %v", tc.width, accent.Bounds.W, tc.column)
		}
		if tc.paired && theme.Bounds.Y != accent.Bounds.Y {
			t.Fatalf("窗口宽 %d：主题与主色调应并排，主题 Y=%v 主色调 Y=%v",
				tc.width, theme.Bounds.Y, accent.Bounds.Y)
		}
		if !tc.paired && accent.Bounds.Y <= theme.Bounds.Y {
			t.Fatalf("窗口宽 %d：窄窗下主题与主色调应上下堆叠，主题 Y=%v 主色调 Y=%v",
				tc.width, theme.Bounds.Y, accent.Bounds.Y)
		}
		mode, ok := tt.AccessByRole(ui.RolePopUpButton, "背景类型")
		if !ok || mode.Bounds.W > 380.5 {
			t.Fatalf("窗口宽 %d：背景类型单字段宽 = %v，应不超过 380", tc.width, mode.Bounds.W)
		}
		link, ok := tt.AccessByRole(ui.RoleButton, "链接颜色 自定义颜色")
		if !ok || link.Bounds.W > 380.5 {
			t.Fatalf("窗口宽 %d：链接颜色单字段宽 = %v，应不超过 380", tc.width, link.Bounds.W)
		}
	}
}

// TestAppearanceHeaderActionAlignsWithCard 验证宽窗口下页头「恢复默认外观」的右缘
// 与卡片右缘对齐：卡片内宽 766 + 两侧内边距 32 + 两侧描边 2 = 800。
func TestAppearanceHeaderActionAlignsWithCard(t *testing.T) {
	app, _ := testAppDir(t, t.TempDir(), config{})
	app.SettingsSetAccentColor("#E8833A")
	tt := ui.NewTester(app.settingsView, 1120, 900)
	openSettingsSection(t, tt, "外观")
	action, ok := tt.AccessByRole(ui.RoleButton, "恢复默认外观")
	if !ok {
		t.Fatalf("自定义状态应显示页头恢复入口：%q", tt.Texts())
	}
	preview, ok := tt.AccessByRole(ui.RoleImage, "背景效果预览")
	if !ok {
		t.Fatal("应显示背景效果预览")
	}
	if got, want := action.Bounds.X+action.Bounds.W, preview.Bounds.X+preview.Bounds.W+17; !near(got, want) {
		t.Fatalf("页头动作右缘 %v 应与卡片右缘 %v 对齐", got, want)
	}
}

// TestAppearanceHeaderResetConfirm 验证页头「恢复默认外观」只在存在自定义项时出现：
// 默认态没有入口；改主色调与背景后出现；点击先二次确认，取消时什么都不变，
// 确认后恢复默认并保留背景历史，入口随之消失。
func TestAppearanceHeaderResetConfirm(t *testing.T) {
	app, _ := testAppDir(t, t.TempDir(), config{})
	tt := newSettingsTester(app)
	openSettingsSection(t, tt, "外观")
	if _, ok := tt.AccessByRole(ui.RoleButton, "恢复默认外观"); ok || tt.HasText("恢复默认外观") {
		t.Fatalf("默认外观不应出现恢复入口：%q", tt.Texts())
	}

	app.SettingsSetAccentColor("#E8833A")
	app.applyBackground(domain.Background{Mode: design.BackdropPreset, Preset: "forest"})
	app.applyBackground(domain.Background{
		Mode: design.BackdropGradient, Color: "#E8833A", Color2: "#5B3AA0",
	})
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "恢复默认外观"); !ok {
		t.Fatalf("存在自定义项时应出现页头恢复入口：%q", tt.Texts())
	}

	var title, message string
	app.confirm = func(ttl, msg string) bool {
		title, message = ttl, msg
		return false
	}
	if err := tt.Click("恢复默认外观"); err != nil {
		t.Fatalf("点击页头恢复入口：%v", err)
	}
	if title != "恢复默认外观" || !strings.Contains(message, "最近使用") {
		t.Fatalf("确认框标题/说明不符：%q / %q", title, message)
	}
	if got := app.store.Settings().AccentColor; got != "#E8833A" {
		t.Fatalf("取消确认不应改主色调，得到 %q", got)
	}
	if got := len(app.store.Settings().BackgroundHistory); got != 2 {
		t.Fatalf("取消确认不应改历史，得到 %d 条", got)
	}
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "恢复默认外观"); !ok {
		t.Fatal("取消确认后恢复入口应保留")
	}

	app.confirm = func(string, string) bool { return true }
	if err := tt.Click("恢复默认外观"); err != nil {
		t.Fatalf("再次点击页头恢复入口：%v", err)
	}
	tt.Frame()
	got := app.store.Settings()
	if got.AccentColor != "" || got.Background.Mode != design.BackdropAurora {
		t.Fatalf("确认后应恢复默认外观：主色调 %q 背景 %+v", got.AccentColor, got.Background)
	}
	if len(got.BackgroundHistory) != 2 {
		t.Fatalf("恢复默认外观应保留背景历史，得到 %d 条", len(got.BackgroundHistory))
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "恢复默认外观"); ok {
		t.Fatal("恢复默认后页头入口应消失")
	}
	if !tt.HasText("已恢复默认外观") {
		t.Fatalf("恢复默认后应有提示：%q", tt.Texts())
	}
}

// TestClearBackgroundHistoryConfirm 验证「清空背景历史」先二次确认：取消时历史不变、
// 当前背景不变；确认后历史清空但当前背景保持不变，最近使用区块随之消失。
func TestClearBackgroundHistoryConfirm(t *testing.T) {
	app, _ := testAppDir(t, t.TempDir(), config{})
	app.applyBackground(domain.Background{Mode: design.BackdropPreset, Preset: "forest"})
	app.applyBackground(domain.Background{Mode: design.BackdropSolid, Color: "#22304A"})
	tt := newSettingsTester(app)
	openSettingsSection(t, tt, "外观")
	tt.Scroll(settingsWindowWidth/2, settingsTestViewportHeight/2, 0, 2000)
	tt.Frame()
	if !tt.HasText("最近使用") {
		t.Fatalf("历史非空时应显示最近使用：%q", tt.Texts())
	}

	var title, message string
	app.confirm = func(ttl, msg string) bool {
		title, message = ttl, msg
		return false
	}
	if err := tt.Click("清空背景历史"); err != nil {
		t.Fatalf("点击清空历史：%v", err)
	}
	if title != "清空背景历史" || !strings.Contains(message, "无法撤销") {
		t.Fatalf("确认框标题/说明不符：%q / %q", title, message)
	}
	if got := len(app.store.Settings().BackgroundHistory); got != 2 {
		t.Fatalf("取消确认不应清空历史，得到 %d 条", got)
	}
	tt.Frame()
	if !tt.HasText("最近使用") {
		t.Fatal("取消确认后最近使用应保留")
	}

	app.confirm = func(string, string) bool { return true }
	tt.Scroll(settingsWindowWidth/2, settingsTestViewportHeight/2, 0, 2000)
	tt.Frame()
	if err := tt.Click("清空背景历史"); err != nil {
		t.Fatalf("再次点击清空历史：%v", err)
	}
	tt.Frame()
	if got := len(app.store.Settings().BackgroundHistory); got != 0 {
		t.Fatalf("确认后历史应为空，得到 %d 条", got)
	}
	if got := app.store.Settings().Background; got.Mode != design.BackdropSolid || got.Color != "#22304A" {
		t.Fatalf("清空历史不应改变当前背景：%+v", got)
	}
	if tt.HasText("最近使用") {
		t.Fatalf("清空后不应再显示最近使用：%q", tt.Texts())
	}
}

// TestAppearanceMarkdownPreviewFollowsStyle 验证 Markdown 卡的效果预览真实跟随显示设置：
// 示例内容常显；调大行高让正文变高、调大字号让标题变高、改链接色让预览里的链接重绘。
func TestAppearanceMarkdownPreviewFollowsStyle(t *testing.T) {
	app, _ := testAppDir(t, t.TempDir(), config{})
	tt := newSettingsTester(app)
	openSettingsSection(t, tt, "外观")
	scrollMarkdown(t, tt)
	for _, want := range []string{"标题示例", "正文包含 链接 与 行内代码，以及 加粗。", `func main() { println("hi") }`} {
		if !tt.HasText(want) {
			t.Fatalf("Markdown 预览应显示示例内容 %q：%q", want, tt.Texts())
		}
	}
	heading, ok := tt.Find("标题示例")
	if !ok || heading.H <= 0 {
		t.Fatalf("预览标题不可见：%+v", heading)
	}
	paragraph, ok := tt.Find("正文包含 链接 与 行内代码，以及 加粗。")
	if !ok || paragraph.H <= 0 {
		t.Fatalf("预览正文不可见：%+v", paragraph)
	}

	app.SettingsSetMarkdownLineHeight(2.0)
	tt.Frame()
	scrollMarkdown(t, tt)
	tall, ok := tt.Find("正文包含 链接 与 行内代码，以及 加粗。")
	if !ok || tall.H <= paragraph.H {
		t.Fatalf("行高变大后预览正文应变高：%v → %v", paragraph.H, tall.H)
	}

	app.SettingsSetMarkdownFontSize(18)
	tt.Frame()
	scrollMarkdown(t, tt)
	big, ok := tt.Find("标题示例")
	if !ok || big.H <= heading.H {
		t.Fatalf("字号变大后预览标题应变高：%v → %v", heading.H, big.H)
	}

	// 链接色：只改颜色，示例的可见文本不变，但预览区域内的像素应随之重绘。
	link, ok := tt.Find("链接")
	if !ok || link.W <= 0 || link.H <= 0 {
		t.Fatalf("预览里的链接文本不可见：%+v", link)
	}
	before := samplePixels(tt.Image(), link)
	app.SettingsSetMarkdownLinkColor("#E8833A")
	tt.Frame()
	scrollMarkdown(t, tt)
	after := samplePixels(tt.Image(), link)
	if before == after {
		t.Fatal("改链接色后预览里的链接像素未变化")
	}
}

// samplePixels 取出图像在给定矩形内各像素的 RGB 值，用于比较某块文本是否重绘。
//
// 参数：
//   - img：最后一帧图像；
//   - r：取样矩形（窗口 DIP，与像素 1:1）。
//
// 返回：按行展开的 RGB 字节串。
func samplePixels(img *image.RGBA, r ui.Rect) string {
	bounds := img.Bounds()
	x0, y0 := max(int(r.X), bounds.Min.X), max(int(r.Y), bounds.Min.Y)
	x1, y1 := min(int(r.X+r.W), bounds.Max.X), min(int(r.Y+r.H), bounds.Max.Y)
	out := make([]byte, 0, max(0, (x1-x0)*(y1-y0)*3))
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			i := img.PixOffset(x, y)
			out = append(out, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
		}
	}
	return string(out)
}

// TestAppearancePreviewTracksModes 验证十种背景类型都显示效果预览带、各自的模式说明
// 与正确的控件：说明文案是每一种模式唯一的一句，预览带在每种模式下都存在且不越界。
func TestAppearancePreviewTracksModes(t *testing.T) {
	cases := []struct {
		mode string
		hint string
	}{
		{design.BackdropAurora, "默认背景：石墨底与极弱的左缘环境光。"},
		{design.BackdropPreset, "渐变打底加三团柔光，五套配色可选。"},
		{design.BackdropIllustration, "矢量场景插画，四套可选。"},
		{design.BackdropSolid, "单一颜色铺满主窗口。"},
		{design.BackdropGradient, "两种颜色沿指定角度过渡。"},
		{design.BackdropImage, "使用本机图片，可调填充方式与暗化。"},
		{design.BackdropPaper, "温暖纸底与细纤维纹理。"},
		{design.BackdropFrosted, "柔和彩色背景经过窗口内模糊，不依赖系统液态玻璃。"},
		{design.BackdropBrutal, "粗边框、硬阴影和高对比几何色块。"},
		{design.BackdropGlass, "液态玻璃透出主窗口后的系统材质；旧系统为磨砂，设置窗口显示极光预览。"},
	}
	for _, tc := range cases {
		app, _ := testAppDir(t, t.TempDir(), config{})
		app.store.SetBackground(domain.Background{Mode: tc.mode})
		tt := ui.NewTester(app.settingsView, settingsWindowWidth, 1400)
		openSettingsSection(t, tt, "外观")
		if !tt.HasText(tc.hint) {
			t.Fatalf("背景类型 %q 应显示一句模式说明 %q：%q", tc.mode, tc.hint, tt.Texts())
		}
		preview, ok := tt.AccessByRole(ui.RoleImage, "背景效果预览")
		if !ok || preview.Bounds.W <= 0 || preview.Bounds.H <= 0 {
			t.Fatalf("背景类型 %q 应显示效果预览带：%+v", tc.mode, preview.Bounds)
		}
	}
}

// TestAppearanceImageModeStates 验证图片模式的两种非空界面状态：
// 已选图片时显示当前图预览、「已选择本地图片」、更换 / 清除两个行内动作，
// 以及成对的填充方式与图片暗化；文件缺失时只留警告行、清除与拖放区，不显示那两个字段。
func TestAppearanceImageModeStates(t *testing.T) {
	app, _ := testAppDir(t, t.TempDir(), config{imagePicker: fakeImagePicker{path: writeTestPNG(t)}})
	app.pickBackgroundImage()
	app.applyBackgroundCrop(0, 0, 1, 1)
	tt := newSettingsTester(app)
	openSettingsSection(t, tt, "外观")
	if !tt.HasText("已选择本地图片") || !tt.HasText("更换图片…") {
		t.Fatalf("已选图片应显示状态与更换入口：%q", tt.Texts())
	}
	for _, name := range []string{"更换背景图片", "清除背景图片"} {
		if _, ok := tt.AccessByRole(ui.RoleButton, name); !ok {
			t.Fatalf("已选图片应有 %q 动作：%q", name, tt.Texts())
		}
	}
	if _, ok := tt.AccessByRole(ui.RolePopUpButton, "填充方式"); !ok {
		t.Fatal("已选图片应显示填充方式")
	}
	if _, ok := tt.AccessByRole(ui.RoleSlider, "图片暗化"); !ok {
		t.Fatal("已选图片应显示图片暗化")
	}
	if !tt.HasText("压暗图片，让正文更清楚。") {
		t.Fatalf("图片暗化应有说明：%q", tt.Texts())
	}
	if tt.HasText("将图片拖到这里") {
		t.Fatal("已选图片时不应再显示拖放区")
	}

	// 清除背景图片不加确认，直接回到极光并可切换历史；这里验证缺失态的界面骨架。
	app.store.SetBackground(domain.Background{Mode: design.BackdropImage, HasImage: true, Image: "background-missing"})
	tt.Frame()
	if !tt.HasText("背景图片文件缺失，已暂时回退默认背景，请重新选择。") {
		t.Fatalf("缺失态应显示警告：%q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "清除背景图片"); !ok {
		t.Fatalf("缺失态应保留清除动作：%q", tt.Texts())
	}
	if !tt.HasText("将图片拖到这里") {
		t.Fatalf("缺失态应显示拖放区：%q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RolePopUpButton, "填充方式"); ok {
		t.Fatal("缺失态不应显示填充方式")
	}
	if _, ok := tt.AccessByRole(ui.RoleSlider, "图片暗化"); ok {
		t.Fatal("缺失态不应显示图片暗化")
	}
}

// TestAppearanceStatusBackgroundImage 验证外观状态快照只在图片模式带当前背景图片，
// 供效果预览与图片字段绘制；其它模式与非图片背景一律为空。
func TestAppearanceStatusBackgroundImage(t *testing.T) {
	app, _ := testAppDir(t, t.TempDir(), config{imagePicker: fakeImagePicker{path: writeTestPNG(t)}})
	if st := app.SettingsStatus(settingsstate.SectionAppearance); st.BackgroundImage != nil {
		t.Fatal("未选图时快照不应带背景图片")
	}
	app.pickBackgroundImage()
	app.applyBackgroundCrop(0, 0, 1, 1)
	if st := app.SettingsStatus(settingsstate.SectionAppearance); st.BackgroundImage == nil {
		t.Fatal("图片模式已选图时快照应带背景图片")
	}
	app.store.SetBackground(domain.Background{Mode: design.BackdropSolid, Color: "#22304A"})
	if st := app.SettingsStatus(settingsstate.SectionAppearance); st.BackgroundImage != nil {
		t.Fatal("切换出图片模式后快照不应再带背景图片")
	}
}

// TestAppearanceInteractiveNamesUnique 验证外观页里可交互控件的无障碍名互不重复，
// 读屏与键盘用户不会遇到两个同名控件；覆盖默认、渐变、纯色与图片空态四种面板。
func TestAppearanceInteractiveNamesUnique(t *testing.T) {
	for _, mode := range []string{"", design.BackdropGradient, design.BackdropSolid, design.BackdropImage} {
		app, _ := testAppDir(t, t.TempDir(), config{})
		if mode != "" {
			app.store.SetBackground(domain.Background{
				Mode: mode, Preset: "sunset", Color: "#E8833A", Color2: "#5B3AA0",
			})
		}
		tt := ui.NewTester(app.settingsView, settingsWindowWidth, 2400)
		openSettingsSection(t, tt, "外观")
		seen := map[string]ui.Role{}
		for _, info := range tt.AccessAll() {
			if info.Role == ui.RoleText || info.Role == ui.RoleGroup || info.Name == "" {
				continue
			}
			if role, dup := seen[info.Name]; dup {
				t.Fatalf("背景模式 %q：无障碍名 %q 重复（%v 与 %v）", mode, info.Name, role, info.Role)
			}
			seen[info.Name] = info.Role
		}
	}
}

// TestNamedColorChipSelection 验证选色器的常用色块标出当前颜色：当前色是雾霾蓝时
// 只有它带 2px 暗示色描边（左缘内侧采样到主题强调色），改选晚霞橙后描边随之移动。
func TestNamedColorChipSelection(t *testing.T) {
	app, _ := testAppDir(t, t.TempDir(), config{})
	app.store.SetBackground(domain.Background{Mode: design.BackdropSolid, Color: "#6B8AAE"})
	tt := ui.NewTester(app.settingsView, settingsWindowWidth, 1000)
	openSettingsSection(t, tt, "外观")
	if err := tt.Click("背景色 自定义颜色"); err != nil {
		t.Fatalf("打开背景取色器：%v", err)
	}
	borderIsAccent := func(name string) bool {
		t.Helper()
		chip, ok := tt.AccessByRole(ui.RoleButton, name)
		if !ok {
			t.Fatalf("找不到色块 %q：%q", name, tt.Texts())
		}
		img := tt.Image()
		c := img.RGBAAt(int(chip.Bounds.X)+1, int(chip.Bounds.Y+chip.Bounds.H/2))
		accent := design.GraphiteAccent()
		return channelDiff(c.R, accent.R) <= 3 && channelDiff(c.G, accent.G) <= 3 &&
			channelDiff(c.B, accent.B) <= 3
	}
	if !borderIsAccent("颜色 雾霾蓝") {
		t.Fatal("当前色（雾霾蓝）应有强调色描边")
	}
	if borderIsAccent("颜色 晚霞橙") {
		t.Fatal("非当前色（晚霞橙）不应有强调色描边")
	}
	if err := tt.Click("颜色 晚霞橙"); err != nil {
		t.Fatalf("点选晚霞橙：%v", err)
	}
	tt.Frame()
	if got := app.store.Settings().Background.Color; got != "#E8833A" {
		t.Fatalf("点选常用色未应用：%q", got)
	}
	if borderIsAccent("颜色 雾霾蓝") {
		t.Fatal("改选后原色块不应再带强调色描边")
	}
	if !borderIsAccent("颜色 晚霞橙") {
		t.Fatal("改选后晚霞橙应有强调色描边")
	}
}

// channelDiff 返回两个 8 位颜色通道值的绝对差。
func channelDiff(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}
