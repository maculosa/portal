// 文件：internal/ui/shell/background.go
// 功能：窗口背景的外壳逻辑：把设置转换成绘制参数、缓存解码后的图片、
//       选择 / 清除图片、维护最近使用历史、防抖落盘与图片缺失回退。
// 作者：Portal
// 日期：2026-11-16

package shell

import (
	"errors"
	"os"
	"time"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/settingsstate"
	"cc.banmao.portal/portal/internal/ui/widget"
)

const (
	// maxBackgroundImageBytes 是背景图片文件大小上限：解码后位图常驻内存，
	// 过大的图片会显著增加内存占用。
	maxBackgroundImageBytes = 12 << 20
	// backgroundPersistDelay 是背景设置落盘的防抖时长：滑杆拖动时避免每帧写盘。
	backgroundPersistDelay = 350 * time.Millisecond
)

// errBackgroundImageTooLarge 表示图片文件超过大小上限。
var errBackgroundImageTooLarge = errors.New("shell: background image too large")

// errBackgroundImageUnsupported 表示图片无法解码。
var errBackgroundImageUnsupported = errors.New("shell: unsupported background image")

// backdrop 返回本帧的窗口背景参数：归一化设置、解析预设与颜色，并按需加载图片。
// 每帧调用，图片只解码一次并缓存在 App 上。
//
// 返回：可直接交给 widget.GlassBackdropWith 的背景参数。
func (a *App) backdrop() widget.Backdrop {
	bg := settingsstate.NormalizeBackground(a.store.Settings().Background)
	out := widget.Backdrop{
		Mode:    bg.Mode,
		From:    colorOrTransparent(bg.Color),
		To:      colorOrTransparent(bg.Color2),
		Angle:   bg.Angle,
		Opacity: settingsstate.BackgroundOpacity(bg),
		Dim:     bg.Dim,
		Fit:     ui.Cover,
	}
	if bg.ImageFit == design.ImageFitContain {
		out.Fit = ui.Contain
	}
	switch bg.Mode {
	case design.BackdropPreset:
		preset, ok := design.BackdropPresetByID(bg.Preset)
		if !ok {
			out.Mode = design.BackdropAurora
			break
		}
		out.Preset = preset
	case design.BackdropImage:
		image, missing := a.backgroundImage(settingsstate.BackgroundImageName(bg))
		out.Image = image
		out.Missing = missing
		if image == nil {
			// 尚未选图或文件缺失都回退极光，避免只剩纯主题底色。
			out.Mode = design.BackdropAurora
		}
	}
	return out
}

// contentOpacity 返回内容面板不透明度；-1 表示未设置、沿用主题默认值。
// 0 是有效值，表示内容区完全透明。
//
// 返回：内容区不透明度。
func (a *App) contentOpacity() float32 {
	bg := settingsstate.NormalizeBackground(a.store.Settings().Background)
	if bg.ContentOpacity == nil {
		return -1
	}
	return *bg.ContentOpacity
}

// backgroundImage 返回缓存的当前背景图片；文件名变化时重新读取并解码。
//
// 参数：
//   - name：图片文件名；空串表示未选择图片。
//
// 返回：解码后的位图（nil 表示不可用）与是否缺失。
func (a *App) backgroundImage(name string) (*ui.Bitmap, bool) {
	if name == "" {
		a.resetBackgroundCache()
		return nil, false
	}
	if a.bgImageLoaded && a.bgImageName == name {
		return a.bgImage, a.bgMissing
	}
	a.bgImageLoaded = true
	a.bgImageName = name
	a.bgImage = nil
	a.bgMissing = false
	data, err := a.store.ReadBackgroundImageFile(name)
	if err == nil {
		image, decodeErr := ui.DecodeBitmap(data)
		if decodeErr != nil {
			err = decodeErr
		} else {
			a.bgImage = image
		}
	}
	if err == nil {
		return a.bgImage, false
	}
	a.bgMissing = true
	if !a.bgMissingNotified {
		a.bgMissingNotified = true
		a.notifyWarn("背景图片缺失或无法读取，已暂时回退默认背景")
	}
	return nil, true
}

// resetBackgroundCache 清空当前图片与历史缩略图缓存，下次绘制时按设置重新加载。
func (a *App) resetBackgroundCache() {
	a.bgImage = nil
	a.bgImageName = ""
	a.bgImageLoaded = false
	a.bgMissing = false
	a.bgHistoryImages = nil
	a.bgHistoryMissing = nil
}

// historyImage 返回历史背景图片的缩略图位图；首次使用时解码并缓存。
//
// 参数：
//   - name：图片文件名。
//
// 返回：位图（nil 表示缺失或不可解码）与是否缺失。
func (a *App) historyImage(name string) (*ui.Bitmap, bool) {
	if name == "" {
		return nil, true
	}
	if image, ok := a.bgHistoryImages[name]; ok {
		return image, false
	}
	if a.bgHistoryMissing[name] {
		return nil, true
	}
	if a.bgHistoryImages == nil {
		a.bgHistoryImages = make(map[string]*ui.Bitmap)
	}
	if a.bgHistoryMissing == nil {
		a.bgHistoryMissing = make(map[string]bool)
	}
	data, err := a.store.ReadBackgroundImageFile(name)
	if err == nil {
		image, decodeErr := ui.DecodeBitmap(data)
		if decodeErr == nil {
			a.bgHistoryImages[name] = image
			return image, false
		}
	}
	a.bgHistoryMissing[name] = true
	return nil, true
}

// applyBackground 应用窗口背景设置并安排落盘。
// 模式或图片变化时清空当前图片缓存，避免滑杆拖动反复解码大图。
//
// 参数：
//   - bg：新的背景设置。
func (a *App) applyBackground(bg domain.Background) {
	old := a.store.Settings().Background
	next := settingsstate.NormalizeBackground(bg)
	a.store.SetBackground(next)
	if old.Mode != next.Mode || settingsstate.BackgroundImageName(old) != settingsstate.BackgroundImageName(next) {
		a.resetBackgroundCache()
	}
	a.scheduleBackgroundPersist()
	a.invalidate()
}

// scheduleBackgroundPersist 在短延迟后落盘并记录历史，连续改动只写最后一次。
// 窗口尚未创建（单元测试）时同步执行，保证测试可以确定地观察结果。
func (a *App) scheduleBackgroundPersist() {
	if a.win == nil {
		a.persistBackground()
		return
	}
	if a.bgPersistTimer != nil {
		a.bgPersistTimer.Stop()
	}
	a.bgPersistTimer = time.AfterFunc(backgroundPersistDelay, func() {
		a.postMain(func() {
			a.bgPersistTimer = nil
			a.persistBackground()
		})
	})
}

// persistBackground 把当前背景写入最近使用历史，然后落盘。
// 放在防抖末尾调用，拖动颜色或滑杆时只会产生一条历史记录。
func (a *App) persistBackground() {
	a.recordBackgroundHistory(a.store.Settings().Background)
	a.persist()
}

// recordBackgroundHistory 把背景快照写入历史最前面，并清理不再引用的图片文件与缓存。
//
// 参数：
//   - bg：当前背景设置。
func (a *App) recordBackgroundHistory(bg domain.Background) {
	history := settingsstate.AppendBackgroundHistory(a.store.Settings().BackgroundHistory, bg)
	a.store.SetBackgroundHistory(history)
	a.pruneBackgroundFiles()
}

// pruneBackgroundFiles 删除历史与当前设置都不再引用的版本化图片文件，并同步清理缩略图缓存。
func (a *App) pruneBackgroundFiles() {
	settings := a.store.Settings()
	keep := make(map[string]bool)
	if name := settingsstate.BackgroundImageName(settings.Background); name != "" {
		keep[name] = true
	}
	for _, entry := range settingsstate.NormalizeBackgroundHistory(settings.BackgroundHistory) {
		if name := settingsstate.BackgroundImageName(entry); name != "" {
			keep[name] = true
		}
	}
	names := make([]string, 0, len(keep))
	for name := range keep {
		names = append(names, name)
	}
	_ = a.store.PruneBackgroundImages(names)
	for name := range a.bgHistoryImages {
		if !keep[name] {
			delete(a.bgHistoryImages, name)
		}
	}
	for name := range a.bgHistoryMissing {
		if !keep[name] {
			delete(a.bgHistoryMissing, name)
		}
	}
}

// pickBackgroundImage 在后台弹出图片选择对话框，读取并校验后保存到数据目录。
// 系统对话框会阻塞到用户作答，因此不能在点击回调里同步调用。
func (a *App) pickBackgroundImage() {
	var data []byte
	var image *ui.Bitmap
	a.asyncRun(func() error {
		path, err := a.imagePicker.PickImage()
		if err != nil || path == "" {
			return err
		}
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		if info.Size() > maxBackgroundImageBytes {
			return errBackgroundImageTooLarge
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		decoded, err := ui.DecodeBitmap(raw)
		if err != nil {
			return errBackgroundImageUnsupported
		}
		data, image = raw, decoded
		return nil
	}, func(err error) {
		switch {
		case errors.Is(err, errBackgroundImageTooLarge):
			a.notifySettingsError("图片超过 12MB，请换一张更小的图片")
			return
		case errors.Is(err, errBackgroundImageUnsupported):
			a.notifySettingsError("无法识别该图片格式，支持 PNG / JPG / WebP / BMP / GIF")
			return
		case err != nil:
			a.notifySettingsError("读取背景图片失败：" + err.Error())
			return
		case data == nil:
			return // 用户取消
		}
		name, err := a.store.SaveBackgroundImageVersion(data)
		if err != nil {
			a.notifySettingsError("保存背景图片失败：" + err.Error())
			return
		}
		bg := a.store.Settings().Background
		bg.Mode = design.BackdropImage
		bg.HasImage = true
		bg.Image = name
		bg = settingsstate.NormalizeBackground(bg)
		a.store.SetBackground(bg)
		a.bgImage = image
		a.bgImageName = name
		a.bgImageLoaded = true
		a.bgMissing = false
		a.bgMissingNotified = false
		a.persistBackground()
		a.invalidate()
		a.notifySettingsSuccess("背景图片已更新")
	})
}

// clearBackgroundImage 把当前背景回退默认极光；图片文件若仍被历史引用会被保留。
func (a *App) clearBackgroundImage() {
	bg := a.store.Settings().Background
	oldName := settingsstate.BackgroundImageName(bg)
	bg.Mode = design.BackdropAurora
	bg.HasImage = false
	bg.Image = ""
	a.store.SetBackground(settingsstate.NormalizeBackground(bg))
	a.resetBackgroundCache()
	a.persistBackground()
	// 旧版固定文件名不在版本化清理范围内；没有历史引用时顺手删掉，避免留下孤儿文件。
	if oldName == "background" && !a.backgroundHistoryUses(oldName) {
		_ = a.store.RemoveBackgroundImage()
	}
	a.invalidate()
	a.notifySettingsSuccess("已清除背景图片")
}

// backgroundHistoryUses 报告历史里是否仍引用了指定图片文件。
//
// 参数：
//   - name：图片文件名。
//
// 返回：存在引用时为真。
func (a *App) backgroundHistoryUses(name string) bool {
	for _, entry := range a.store.Settings().BackgroundHistory {
		if settingsstate.BackgroundImageName(entry) == name {
			return true
		}
	}
	return false
}

// applyBackgroundHistory 回选一条历史背景；图片文件缺失时给出提示。
//
// 参数：
//   - index：历史列表下标（与设置页展示顺序一致）。
func (a *App) applyBackgroundHistory(index int) {
	history := settingsstate.NormalizeBackgroundHistory(a.store.Settings().BackgroundHistory)
	if index < 0 || index >= len(history) {
		return
	}
	entry := history[index]
	if name := settingsstate.BackgroundImageName(entry); name != "" && !a.store.HasBackgroundImageFile(name) {
		a.notifySettingsError("该背景图片已丢失，无法恢复，请重新选择图片")
		return
	}
	a.applyBackground(entry)
	a.notifySettingsSuccess("已应用历史背景")
}

// clearBackgroundHistory 清空最近使用记录，并删除不再被当前背景引用的图片文件。
func (a *App) clearBackgroundHistory() {
	a.store.SetBackgroundHistory(nil)
	a.pruneBackgroundFiles()
	a.persist()
	a.invalidate()
	a.notifySettingsSuccess("已清空背景历史")
}

// colorOrTransparent 解析颜色文本；非法时返回透明色，由绘制层按主题底色处理。
func colorOrTransparent(value string) ui.Color {
	if color, ok := design.ParseHexColor(value); ok {
		return color
	}
	return ui.Transparent
}
