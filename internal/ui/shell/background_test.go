// 文件：internal/ui/shell/background_test.go
// 功能：验证窗口背景的默认值、设置落盘、图片选择与缺失回退。
// 作者：Portal
// 日期：2026-11-16

package shell

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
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
	openSettingsSection(t, tt, "通用设置")
	for _, want := range []string{"窗口背景", "背景类型", "背景不透明度", "内容区不透明度"} {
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
