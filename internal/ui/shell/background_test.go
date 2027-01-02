// 文件：internal/ui/shell/background_test.go
// 功能：验证窗口背景的默认值、设置落盘、图片选择与缺失回退。
// 作者：Portal
// 日期：2026-11-16

package shell

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/storage"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/settingsstate"
)

// fakeImagePicker 返回预设路径，避免测试弹出真实对话框。
type fakeImagePicker struct {
	path string
	err  error
}

// PickImage 返回注入的路径与错误。
func (f fakeImagePicker) PickImage() (string, error) { return f.path, f.err }

// writeTestPNG 写出一张可解码的纯色 PNG，返回文件路径。
func writeTestPNG(t *testing.T) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			img.Set(x, y, color.RGBA{R: 30, G: 120, B: 200, A: 255})
		}
	}
	path := filepath.Join(t.TempDir(), "backdrop.png")
	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("创建测试图片：%v", err)
	}
	defer file.Close()
	if err := png.Encode(file, img); err != nil {
		t.Fatalf("编码测试图片：%v", err)
	}
	return path
}

// TestBackdropDefaultsToAurora 验证默认设置为极光背景。
func TestBackdropDefaultsToAurora(t *testing.T) {
	app, _ := testAppDir(t, t.TempDir(), config{})
	got := app.backdrop()
	if got.Mode != design.BackdropAurora {
		t.Fatalf("默认背景模式 = %q，期望极光", got.Mode)
	}
	if got.Opacity != 1 {
		t.Fatalf("默认背景不透明度 = %v，期望 1", got.Opacity)
	}
}

// TestApplyBackgroundPersists 验证切换预设后写入 portal.json。
func TestApplyBackgroundPersists(t *testing.T) {
	dir := t.TempDir()
	app, _ := testAppDir(t, dir, config{})
	app.applyBackground(domain.Background{
		Mode: design.BackdropPreset, Preset: "forest",
		Opacity: settingsstate.Float32Ptr(0.8),
	})

	reloaded, err := storage.Load(dir)
	if err != nil {
		t.Fatalf("重新加载：%v", err)
	}
	got := reloaded.Settings().Background
	if got.Mode != design.BackdropPreset || got.Preset != "forest" {
		t.Fatalf("预设未落盘：%+v", got)
	}
	if got.Opacity == nil || *got.Opacity != 0.8 {
		t.Fatalf("不透明度未落盘：%+v", got.Opacity)
	}
}

// TestPickBackgroundImage 验证选图后写入数据目录、更新设置并立即可绘制。
func TestPickBackgroundImage(t *testing.T) {
	dir := t.TempDir()
	path := writeTestPNG(t)
	app, _ := testAppDir(t, dir, config{imagePicker: fakeImagePicker{path: path}})
	app.pickBackgroundImage()

	if app.cropImage == nil {
		t.Fatal("选图后应进入剪裁会话")
	}
	if app.store.Settings().Background.Mode == design.BackdropImage {
		t.Fatal("剪裁确认前不应应用背景")
	}
	app.applyBackgroundCrop(0, 0, 1, 1)

	if !app.store.HasBackgroundImageFile(app.store.Settings().Background.Image) {
		t.Fatal("选图后数据目录里应存在背景图片")
	}
	got := app.store.Settings().Background
	if got.Mode != design.BackdropImage || !got.HasImage || got.Image == "" {
		t.Fatalf("图片设置未更新：%+v", got)
	}
	if len(app.store.Settings().BackgroundHistory) != 1 {
		t.Fatalf("选图后应写入一条历史：%+v", app.store.Settings().BackgroundHistory)
	}
	backdrop := app.backdrop()
	if backdrop.Image == nil {
		t.Fatal("选图后应缓存解码后的位图")
	}
	if backdrop.Mode != design.BackdropImage || backdrop.Missing {
		t.Fatalf("背景参数不正确：%+v", backdrop)
	}
	if app.settingsPending == "" {
		t.Fatal("选图成功应在设置窗口给出提示")
	}
}

// TestMissingBackgroundImageFallsBack 验证图片文件缺失时回退极光，且只提示一次。
func TestMissingBackgroundImageFallsBack(t *testing.T) {
	app, _ := testAppDir(t, t.TempDir(), config{})
	app.store.SetBackground(domain.Background{Mode: design.BackdropImage, HasImage: true})
	app.persist()
	app.resetBackgroundCache()

	got := app.backdrop()
	if got.Mode != design.BackdropAurora {
		t.Fatalf("图片缺失应回退极光，得到 %q", got.Mode)
	}
	if !got.Missing {
		t.Fatal("图片缺失应标记 Missing")
	}
	if app.pending == "" {
		t.Fatal("图片缺失应提示一次")
	}

	// 第二次绘制不再重复提示。
	app.pending = ""
	app.backdrop()
	if app.pending != "" {
		t.Fatalf("图片缺失不应重复提示：%q", app.pending)
	}
}

// darkestLuminance 返回整幅图最暗像素的亮度（0 最黑、255 最白），
// 用来判断正文文字是否被背景层压掉。
func darkestLuminance(img *image.RGBA) int {
	best := 255
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			l := int((299*uint32(r>>8) + 587*uint32(g>>8) + 114*uint32(bl>>8)) / 1000)
			if l < best {
				best = l
			}
		}
	}
	return best
}

// TestWindowOpacity 验证窗口整体不透明度在 75%..100% 之间线性跟随背景不透明度。
func TestWindowOpacity(t *testing.T) {
	cases := []struct {
		background float32
		want       float64
	}{
		{-1, 0.75},
		{0, 0.75},
		{0.39, 0.8475},
		{0.5, 0.875},
		{0.8, 0.95},
		{1, 1},
		{1.5, 1},
	}
	for _, c := range cases {
		// float32 → float64 转换有精度误差，按容差比较。
		if got := settingsstate.WindowOpacity(c.background); math.Abs(got-c.want) > 1e-6 {
			t.Errorf("背景 %v 时窗口不透明度 = %v，期望 %v", c.background, got, c.want)
		}
	}
}

// TestWindowOpacityMonotonic 验证映射随背景不透明度单调递增：
// 滑杆任意一段拖动都应该有反馈，不能出现整段不变。
func TestWindowOpacityMonotonic(t *testing.T) {
	prev := settingsstate.WindowOpacity(0)
	for i := 1; i <= 100; i++ {
		got := settingsstate.WindowOpacity(float32(i) / 100)
		if got <= prev {
			t.Fatalf("背景 %d%% 处窗口不透明度未递增：%v → %v", i, prev, got)
		}
		prev = got
	}
}

// TestBackdropOpacityKeepsContentLegible 验证背景不透明度只作用于背景层：
// 背景淡出时正文不变淡，且设置窗口的内容不会被背景盖住。
func TestBackdropOpacityKeepsContentLegible(t *testing.T) {
	app, s := testApp(t, config{})
	if _, err := s.Add(mkProject(t, "demo"), "demo"); err != nil {
		t.Fatal(err)
	}

	app.applyBackground(domain.Background{})
	full := darkestLuminance(ui.NewTester(app.View, 1100, 720).Image())

	half := float32(0.39)
	app.applyBackground(domain.Background{Opacity: &half})
	faded := darkestLuminance(ui.NewTester(app.View, 1100, 720).Image())
	if faded > full+12 {
		t.Fatalf("背景不透明度把正文也变淡了：最暗像素 %d → %d", full, faded)
	}

	// 玻璃模式下设置窗口回退极光，背景层同样不能盖住内容。
	app.applyBackground(domain.Background{Mode: design.BackdropGlass})
	app.settingsOpen = true
	settings := darkestLuminance(ui.NewTester(app.settingsView, settingsWindowWidth, settingsWindowHeight).Image())
	if settings > 150 {
		t.Fatalf("设置窗口文字被背景层盖住了：最暗像素 %d", settings)
	}
}

// TestSettingsWindowIgnoresContentOpacity 验证内容区调到 0% 时设置窗口仍然可读，
// 且玻璃模式会说明设置窗口为什么显示极光，并给出真实的窗口不透明度。
func TestSettingsWindowIgnoresContentOpacity(t *testing.T) {
	app, _ := testAppDir(t, t.TempDir(), config{})
	app.applyBackground(domain.Background{
		Mode: design.BackdropGlass, Opacity: settingsstate.Float32Ptr(0),
		ContentOpacity: settingsstate.Float32Ptr(0),
	})
	tt := ui.NewTester(app.settingsView, settingsWindowWidth, settingsWindowHeight)
	openSettingsSection(t, tt, "外观")
	if settings := darkestLuminance(tt.Image()); settings > 150 {
		t.Fatalf("内容区 0%% 不应让设置窗口文字消失：最暗像素 %d", settings)
	}
	for _, want := range []string{"液态玻璃透出主窗口后的系统材质", "当前 75%"} {
		if !tt.HasText(want) {
			t.Fatalf("玻璃模式应提示 %q：%q", want, tt.Texts())
		}
	}
}

// TestContentOpacityClamped 验证内容区不透明度允许 0（完全透明），未设置时返回 -1。
func TestContentOpacityClamped(t *testing.T) {
	app, _ := testAppDir(t, t.TempDir(), config{})
	if got := app.contentOpacity(); got != -1 {
		t.Fatalf("未设置时应返回 -1，得到 %v", got)
	}
	app.applyBackground(domain.Background{ContentOpacity: settingsstate.Float32Ptr(0)})
	if got := app.contentOpacity(); got != 0 {
		t.Fatalf("显式 0 应保持完全透明，得到 %v", got)
	}
	app.applyBackground(domain.Background{ContentOpacity: settingsstate.Float32Ptr(2)})
	if got := app.contentOpacity(); got != 1 {
		t.Fatalf("越界值应钳到 1，得到 %v", got)
	}
}

// TestClearBackgroundImage 验证清除图片后回到极光；历史仍保留，图片文件不丢失。
func TestClearBackgroundImage(t *testing.T) {
	dir := t.TempDir()
	path := writeTestPNG(t)
	app, _ := testAppDir(t, dir, config{imagePicker: fakeImagePicker{path: path}})
	app.pickBackgroundImage()
	app.applyBackgroundCrop(0, 0, 1, 1)
	name := app.store.Settings().Background.Image
	app.clearBackgroundImage()

	if !app.store.HasBackgroundImageFile(name) {
		t.Fatal("图片仍被历史引用，不应删除文件")
	}
	got := app.store.Settings().Background
	if got.Mode != design.BackdropAurora || got.HasImage || got.Image != "" {
		t.Fatalf("清除后应回退极光：%+v", got)
	}
	if app.backdrop().Image != nil {
		t.Fatal("清除后不应再持有图片缓存")
	}
	if len(app.store.Settings().BackgroundHistory) != 1 {
		t.Fatalf("历史应保留刚才的图片：%+v", app.store.Settings().BackgroundHistory)
	}
}

// TestDropBackgroundImage 验证拖入图片文件后进入剪裁，确认后设为背景并写入历史。
func TestDropBackgroundImage(t *testing.T) {
	path := writeTestPNG(t)
	app, _ := testAppDir(t, t.TempDir(), config{})
	app.dropBackgroundImage(path)

	if app.cropImage == nil {
		t.Fatal("拖入图片后应进入剪裁会话")
	}
	app.applyBackgroundCrop(0.1, 0.1, 0.8, 0.8)

	got := app.store.Settings().Background
	if got.Mode != design.BackdropImage || !got.HasImage || got.Image == "" {
		t.Fatalf("拖入图片后设置不正确：%+v", got)
	}
	if !app.store.HasBackgroundImageFile(got.Image) {
		t.Fatal("拖入的图片应保存到数据目录")
	}
	if len(app.store.Settings().BackgroundHistory) != 1 {
		t.Fatalf("拖入图片后应写入历史：%+v", app.store.Settings().BackgroundHistory)
	}
	if app.backdrop().Image == nil {
		t.Fatal("拖入图片后应缓存解码后的位图")
	}
}

// TestCancelBackgroundCrop 验证取消剪裁不会改动背景设置。
func TestCancelBackgroundCrop(t *testing.T) {
	path := writeTestPNG(t)
	app, _ := testAppDir(t, t.TempDir(), config{})
	app.dropBackgroundImage(path)
	app.cancelBackgroundCrop()
	if app.cropImage != nil {
		t.Fatal("取消后不应保留剪裁会话")
	}
	if app.store.Settings().Background.Mode == design.BackdropImage {
		t.Fatal("取消剪裁不应应用背景")
	}
}

// TestCropImageRect 验证归一化取景框换算成像素区域，并保证最小尺寸。
func TestCropImageRect(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 100, 80))
	sub := cropImageRect(src, 0.1, 0.25, 0.5, 0.5)
	if got := sub.Bounds(); got != image.Rect(10, 20, 60, 60) {
		t.Fatalf("取景框换算错误：%v", got)
	}
	tiny := cropImageRect(src, 0, 0, 0.001, 0.001)
	if b := tiny.Bounds(); b.Dx() < 8 || b.Dy() < 8 {
		t.Fatalf("极小取景框应至少保留 8 像素：%v", b)
	}
}

// TestDropBackgroundImageRejectsDirectory 验证拖入文件夹时给出中文提示且不改设置。
func TestDropBackgroundImageRejectsDirectory(t *testing.T) {
	app, _ := testAppDir(t, t.TempDir(), config{})
	app.settingsPending = ""
	app.dropBackgroundImage(t.TempDir())
	if app.settingsPending == "" {
		t.Fatal("拖入文件夹应给出提示")
	}
	if app.store.Settings().Background.Mode == design.BackdropImage {
		t.Fatal("拖入文件夹不应更改背景")
	}
}

// TestBackgroundColorStreakCollapses 验证一次连续调色只占一条历史，
// 不会把图片记录挤出上限、连带删掉图片文件。
func TestBackgroundColorStreakCollapses(t *testing.T) {
	app, _ := testAppDir(t, t.TempDir(), config{imagePicker: fakeImagePicker{path: writeTestPNG(t)}})
	app.pickBackgroundImage()
	app.applyBackgroundCrop(0, 0, 1, 1)
	imgName := app.store.Settings().Background.Image

	for i := range settingsstate.BackgroundHistoryLimit + 4 {
		app.applyBackground(domain.Background{Mode: design.BackdropSolid, Color: fmt.Sprintf("#1020%02X", i)})
	}
	history := app.store.Settings().BackgroundHistory
	if len(history) != 2 || history[0].Color != fmt.Sprintf("#1020%02X", settingsstate.BackgroundHistoryLimit+3) {
		t.Fatalf("连续调色应只留最后一个颜色和图片：%+v", history)
	}
	if !app.store.HasBackgroundImageFile(imgName) {
		t.Fatal("连续调色不应删除历史里的图片文件")
	}

	// 关闭设置窗口后，新颜色另起一条历史。
	app.closeSettingsWindow()
	app.applyBackground(domain.Background{Mode: design.BackdropSolid, Color: "#ABCDEF"})
	if got := len(app.store.Settings().BackgroundHistory); got != 3 {
		t.Fatalf("结束调色后新颜色应新增一条历史，得到 %d 条", got)
	}
}

// TestBackgroundHistoryLifecycle 验证历史的记录、回选、去重与清空。
func TestBackgroundHistoryLifecycle(t *testing.T) {
	app, _ := testAppDir(t, t.TempDir(), config{})
	solid := domain.Background{Mode: design.BackdropSolid, Color: "#112233"}
	gradient := domain.Background{Mode: design.BackdropGradient, Color: "#AABBCC", Color2: "#DDEEFF"}

	app.applyBackground(solid)
	app.applyBackground(gradient)
	history := app.store.Settings().BackgroundHistory
	if len(history) != 2 || history[0].Mode != design.BackdropGradient {
		t.Fatalf("历史顺序不正确：%+v", history)
	}

	// 再次使用纯色：移动到最前并更新不透明度。
	solidAgain := solid
	solidAgain.Opacity = settingsstate.Float32Ptr(0.4)
	app.applyBackground(solidAgain)
	history = app.store.Settings().BackgroundHistory
	if len(history) != 2 || history[0].Mode != design.BackdropSolid {
		t.Fatalf("重复背景应置顶且不新增：%+v", history)
	}
	if settingsstate.BackgroundOpacity(history[0]) != 0.4 {
		t.Fatalf("重复背景应更新参数：%+v", history[0])
	}

	// 回选渐变（此时在下标 1）。
	app.applyBackgroundHistory(1)
	got := app.store.Settings().Background
	if got.Mode != design.BackdropGradient || got.Color != "#AABBCC" {
		t.Fatalf("回选历史失败：%+v", got)
	}

	// 清空历史。
	app.clearBackgroundHistory()
	if len(app.store.Settings().BackgroundHistory) != 0 {
		t.Fatalf("清空后历史应为空：%+v", app.store.Settings().BackgroundHistory)
	}
}

// TestBackgroundHistoryMissingImage 验证历史图片缺失时拒绝回选并提示。
func TestBackgroundHistoryMissingImage(t *testing.T) {
	app, _ := testAppDir(t, t.TempDir(), config{})
	entry := domain.Background{Mode: design.BackdropImage, HasImage: true, Image: "background-missing"}
	app.store.SetBackgroundHistory([]domain.Background{entry})
	items := app.backgroundHistoryItems()
	if len(items) != 1 || !items[0].Missing || items[0].Image != nil {
		t.Fatalf("缺失图片的历史项应标记 Missing：%+v", items)
	}

	app.pending = ""
	app.settingsPending = ""
	app.applyBackgroundHistory(0)
	if app.settingsPending == "" {
		t.Fatal("回选缺失图片应给出提示")
	}
	if app.store.Settings().Background.Mode == design.BackdropImage {
		t.Fatal("缺失图片不应被应用到当前背景")
	}
}

// TestBackgroundSettingsView 验证设置页「窗口背景」能渲染并切换内置预设。
func TestBackgroundSettingsView(t *testing.T) {
	app, _ := testAppDir(t, t.TempDir(), config{})
	tt := ui.NewTester(app.settingsView, settingsWindowWidth, settingsWindowHeight)
	openSettingsSection(t, tt, "外观")
	for _, want := range []string{"窗口背景", "背景类型", "整体不透明度", "内容区不透明度"} {
		if !tt.HasText(want) {
			t.Fatalf("窗口背景小节应显示 %q：%q", want, tt.Texts())
		}
	}

	if err := tt.Click("极光（默认）"); err != nil {
		t.Fatalf("展开背景类型下拉：%v", err)
	}
	if err := tt.Click("内置预设"); err != nil {
		t.Fatalf("选择内置预设：%v", err)
	}
	for _, preset := range design.BackdropPresets() {
		if !tt.HasText(preset.Label) {
			t.Fatalf("预设色块应显示 %q：%q", preset.Label, tt.Texts())
		}
	}
	if err := tt.Click("背景预设 深海"); err != nil {
		t.Fatalf("点击深海预设：%v", err)
	}
	got := app.store.Settings().Background
	if got.Mode != design.BackdropPreset || got.Preset != "ocean" {
		t.Fatalf("点击预设后设置不正确：%+v", got)
	}
	if !tt.HasText("最近使用") {
		t.Fatalf("应用背景后应显示最近使用：%q", tt.Texts())
	}
}

// TestSettingsResetAppearance 验证「恢复默认外观」清掉主题与背景自定义，并保留背景历史。
func TestSettingsResetAppearance(t *testing.T) {
	app, _ := testAppDir(t, t.TempDir(), config{})
	app.store.SetTheme(settingsstate.ThemeDark)
	app.SettingsSetAccentColor("#E8833A")
	app.applyBackground(domain.Background{
		Mode: design.BackdropSolid, Color: "#112233",
		Opacity: settingsstate.Float32Ptr(0.3),
	})
	app.SettingsResetAppearance()

	if got := app.store.Settings().Theme; got != "" {
		t.Fatalf("主题应恢复跟随系统，得到 %q", got)
	}
	if got := app.store.Settings().AccentColor; got != "" {
		t.Fatalf("主色调应恢复默认，得到 %q", got)
	}
	bg := app.store.Settings().Background
	if bg.Mode != design.BackdropAurora || bg.Opacity != nil {
		t.Fatalf("背景应恢复默认：%+v", bg)
	}
	if len(app.store.Settings().BackgroundHistory) == 0 {
		t.Fatal("恢复默认外观不应清空背景历史")
	}
}

// TestBackgroundNamedColorsApply 验证纯色模式可通过中文色板选色，且没有透明度入口。
func TestBackgroundNamedColorsApply(t *testing.T) {
	app, _ := testAppDir(t, t.TempDir(), config{})
	app.store.SetBackground(domain.Background{Mode: design.BackdropSolid, Color: "#6B8AAE"})
	tt := ui.NewTester(app.settingsView, settingsWindowWidth, settingsWindowHeight)
	openSettingsSection(t, tt, "外观")
	if err := tt.Click("背景色 自定义颜色"); err != nil {
		t.Fatalf("打开背景取色器：%v", err)
	}
	for _, want := range []string{"常用颜色", "背景色"} {
		if !tt.HasText(want) {
			t.Fatalf("纯色模式应显示 %q：%q", want, tt.Texts())
		}
	}
	if err := tt.Click("颜色 晚霞橙"); err != nil {
		t.Fatalf("点击命名颜色失败：%v", err)
	}
	if got := app.store.Settings().Background.Color; got != "#E8833A" {
		t.Fatalf("点击晚霞橙后颜色 = %q，期望 #E8833A", got)
	}
}

// TestBackgroundGradientView 验证渐变模式显示可拖拽预览与起止颜色编辑。
func TestBackgroundGradientView(t *testing.T) {
	app, _ := testAppDir(t, t.TempDir(), config{})
	app.store.SetBackground(domain.Background{
		Mode: design.BackdropGradient, Color: "#E8833A", Color2: "#22304A",
		Angle: 135, GradientStart: 0.1, GradientEnd: 0.85,
	})
	tt := ui.NewTester(app.settingsView, settingsWindowWidth, settingsWindowHeight)
	openSettingsSection(t, tt, "外观")
	tt.Scroll(settingsWindowWidth/2, settingsWindowHeight/2, 0, 500)

	for _, want := range []string{"预览（拖动圆点调整位置）", "起始色", "结束色"} {
		if !tt.HasText(want) {
			t.Fatalf("渐变模式应显示 %q：%q", want, tt.Texts())
		}
	}

	if err := tt.Click("起始色 自定义颜色"); err != nil {
		t.Fatalf("打开起始色取色器：%v", err)
	}
	// 只有一套取色器：默认编辑起始色，切换后改为编辑结束色。
	if _, ok := tt.Find("起始色 饱和度和明度"); !ok {
		t.Fatalf("默认应编辑起始色：%q", tt.Texts())
	}
	if _, ok := tt.Find("结束色 饱和度和明度"); ok {
		t.Fatalf("不应同时显示结束色的取色器")
	}
	if got := strings.Count(strings.Join(tt.Texts(), "\n"), "常用颜色"); got != 1 {
		t.Fatalf("常用颜色应只出现一次，得到 %d 次", got)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if err := tt.Click("结束色"); err != nil {
		t.Fatalf("切换到结束色：%v", err)
	}
	if err := tt.Click("结束色 自定义颜色"); err != nil {
		t.Fatalf("打开结束色取色器：%v", err)
	}
	if _, ok := tt.Find("结束色 饱和度和明度"); !ok {
		t.Fatalf("切换后应编辑结束色：%q", tt.Texts())
	}
	if _, ok := tt.Find("起始色 饱和度和明度"); ok {
		t.Fatalf("切换后不应再显示起始色的取色器")
	}
}

func TestBackgroundTypesAndPresets(t *testing.T) {
	app, _ := testAppDir(t, t.TempDir(), config{})
	tt := ui.NewTester(app.settingsView, settingsWindowWidth, 1200)
	openSettingsSection(t, tt, "外观")
	for _, mode := range []string{
		design.BackdropPaper, design.BackdropFrosted, design.BackdropBrutal, design.BackdropGlass,
		design.BackdropSolid, design.BackdropGradient, design.BackdropImage, design.BackdropIllustration,
	} {
		// 下拉的入口是当前值本身：点它展开选项，再点目标模式。
		current := settingsstate.BackgroundModeLabel(app.store.Settings().Background.Mode)
		if err := tt.Click(current); err != nil {
			t.Fatal(err)
		}
		if err := tt.Click(settingsstate.BackgroundModeLabel(mode)); err != nil {
			t.Fatal(err)
		}
		if app.store.Settings().Background.Mode != mode {
			t.Fatalf("背景类型未应用：%q", mode)
		}
		presets := []design.Preset(nil)
		switch mode {
		case design.BackdropGradient:
			presets = design.GradientPresets()
		case design.BackdropIllustration:
			presets = design.IllustrationPresets()
		}
		for _, preset := range presets {
			if err := tt.Click("背景预设 " + preset.Label); err != nil {
				t.Fatal(err)
			}
			if got := app.store.Settings().Background; got.Preset != preset.ID {
				t.Fatalf("预设未应用：%+v", got)
			}
			// Graphite v2 恒为深色：设置页渐变预设按当前主题取深色端点落盘，
			// 因此绘制参数的 From 应为预设的 DarkFrom（而非旧浅色主题的 LightFrom）。
			if mode == design.BackdropGradient && app.backdrop().From != preset.DarkFrom {
				t.Fatal("渐变预设未传递至绘制参数")
			}
			if mode == design.BackdropIllustration && app.backdrop().Preset.ID != preset.ID {
				t.Fatal("插画预设未传递至绘制参数")
			}
		}
	}
}

// TestBackgroundCropView 验证选图后进入剪裁界面。
func TestBackgroundCropView(t *testing.T) {
	app, _ := testAppDir(t, t.TempDir(), config{})
	app.dropBackgroundImage(writeTestPNG(t))
	tt := ui.NewTester(app.settingsView, settingsWindowWidth, settingsWindowHeight)
	openSettingsSection(t, tt, "外观")

	for _, want := range []string{"剪裁背景图片", "应用剪裁", "取消"} {
		if !tt.HasText(want) {
			t.Fatalf("剪裁界面应显示 %q：%q", want, tt.Texts())
		}
	}
}

// TestBackgroundCropLocksWindowAspect 验证铺满时取景框默认与主窗口同比例，
// 可切到自由比例；完整显示时不锁比例、也不显示比例切换。
func TestBackgroundCropLocksWindowAspect(t *testing.T) {
	app, _ := testAppDir(t, t.TempDir(), config{})
	app.mainSize = [2]float32{1000, 500}
	app.dropBackgroundImage(writeTestPNG(t))
	tt := newSettingsTester(app)
	openSettingsSection(t, tt, "外观")

	// 测试图是正方形，主窗口 2:1：取景框归一化后也是 2:1。
	near := func(a, b [4]float32) bool {
		for i := range a {
			if math.Abs(float64(a[i]-b[i])) > 1e-4 {
				return false
			}
		}
		return true
	}
	if got := app.formsCtl.Crop.Rect; !near(got, [4]float32{0.05, 0.275, 0.9, 0.45}) {
		t.Fatalf("取景框应按主窗口 2:1 居中，得到 %v", got)
	}
	if err := tt.Click("自由比例"); err != nil {
		t.Fatalf("切到自由比例：%v", err)
	}
	if got := app.formsCtl.Crop.Rect; !near(got, [4]float32{0.05, 0.05, 0.9, 0.9}) {
		t.Fatalf("自由比例应回到 90%% 取景框，得到 %v", got)
	}

	app.cancelBackgroundCrop()
	bg := app.store.Settings().Background
	bg.ImageFit = design.ImageFitContain
	app.store.SetBackground(bg)
	app.dropBackgroundImage(writeTestPNG(t))
	tt.Frame()
	if tt.HasText("主窗口比例") {
		t.Fatalf("完整显示不会再裁图，不应提供比例切换：%q", tt.Texts())
	}
}

// TestBackgroundImageModeShowsDropZone 验证图片模式显示拖放区与选择入口。
func TestBackgroundImageModeShowsDropZone(t *testing.T) {
	app, _ := testAppDir(t, t.TempDir(), config{})
	app.store.SetBackground(domain.Background{Mode: design.BackdropImage})
	tt := ui.NewTester(app.settingsView, settingsWindowWidth, settingsWindowHeight)
	openSettingsSection(t, tt, "外观")

	for _, want := range []string{"将图片拖到这里", "或点击从本地选择"} {
		if !tt.HasText(want) {
			t.Fatalf("图片模式应显示 %q：%q", want, tt.Texts())
		}
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "拖入或选择背景图片"); !ok {
		t.Fatalf("图片模式应有可点击的拖放区：%q", tt.Texts())
	}
}

// TestDecodeThumbnailDownscales 验证历史缩略图只保留刚好铺满卡片的尺寸，
// 原图更小时不放大。
func TestDecodeThumbnailDownscales(t *testing.T) {
	encode := func(w, h int) []byte {
		var buf strings.Builder
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		if err := png.Encode(&buf, img); err != nil {
			t.Fatal(err)
		}
		return []byte(buf.String())
	}
	thumb, err := decodeThumbnail(encode(1000, 500), historyThumbW, historyThumbH)
	if err != nil {
		t.Fatalf("解码大图：%v", err)
	}
	if w, h := thumb.Size(); w != 184 || h != 92 {
		t.Errorf("1000×500 应缩到 184×92，得到 %d×%d", w, h)
	}
	small, err := decodeThumbnail(encode(4, 4), historyThumbW, historyThumbH)
	if err != nil {
		t.Fatalf("解码小图：%v", err)
	}
	if w, h := small.Size(); w != 4 || h != 4 {
		t.Errorf("小图不应放大，得到 %d×%d", w, h)
	}
	if _, err := decodeThumbnail([]byte("not an image"), historyThumbW, historyThumbH); err == nil {
		t.Error("无法解码的内容应报错")
	}
}

// TestSettingsStatusOnlyCurrentSection 验证状态快照只组装当前分类的列表数据。
func TestSettingsStatusOnlyCurrentSection(t *testing.T) {
	app, _ := testApp(t, config{})
	app.appsCtl.Set(appCandidates())

	prefs := app.SettingsStatus(settingsstate.SectionPrefs)
	if len(prefs.Apps) == 0 {
		t.Error("通用应包含默认应用下拉")
	}
	if prefs.ShortcutGroups != nil || prefs.ExportRows != nil || prefs.Version != "" {
		t.Errorf("通用不应组装其他分类的数据：%+v", prefs)
	}

	keys := app.SettingsStatus(settingsstate.SectionKeys)
	if len(keys.ShortcutGroups) == 0 || keys.Apps != nil {
		t.Errorf("快捷键分类应只含快捷键分组：groups=%d apps=%d", len(keys.ShortcutGroups), len(keys.Apps))
	}
	for _, g := range keys.ShortcutGroups {
		if len(g.Rows) == 0 {
			t.Errorf("分组 %q 不应为空", g.Title)
		}
	}

	backup := app.SettingsStatus(settingsstate.SectionBackup)
	if len(backup.ExportRows) == 0 || backup.Nutstore.PasswordDraft == nil {
		t.Error("备份与导出应包含导出行与坚果云状态")
	}
	if about := app.SettingsStatus(settingsstate.SectionAbout); about.Version == "" {
		t.Error("关于页应包含版本号")
	}
}

// TestSettingsNarrowWindowWraps 验证最窄的设置窗口里，预设色块与归属 chip 换行，不被挤窄也不溢出。
func TestSettingsNarrowWindowWraps(t *testing.T) {
	app, _ := testAppDir(t, t.TempDir(), config{})
	for i := 0; i < 8; i++ {
		app.store.AddOwner(fmt.Sprintf("归属公司名称%d", i))
	}
	app.store.SetBackground(domain.Background{Mode: design.BackdropPreset, Preset: "ocean"})
	w := settingsstate.MinWindowWidth
	tt := ui.NewTester(app.settingsView, w, settingsTestViewportHeight)

	openSettingsSection(t, tt, "外观")
	for _, p := range design.BackdropPresets() {
		r, ok := tt.Find("背景预设 " + p.Label)
		if !ok {
			t.Fatalf("找不到预设 %q", p.Label)
		}
		if r.X+r.W > float32(w) || r.W < 78 {
			t.Fatalf("预设 %q 应换行保持原宽、不溢出窗口：%+v", p.Label, r)
		}
	}

	openSettingsSection(t, tt, "资产归属")
	for i := 0; i < 8; i++ {
		name := fmt.Sprintf("移除归属 归属公司名称%d", i)
		r, ok := tt.Find(name)
		if !ok {
			t.Fatalf("找不到 %q", name)
		}
		if r.X+r.W > float32(w) {
			t.Fatalf("%q 溢出窗口：%+v", name, r)
		}
	}
}
