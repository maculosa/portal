// 文件：internal/ui/shell/background.go
// 功能：窗口背景的外壳逻辑：把设置转换成绘制参数、缓存解码后的图片、
//       选择 / 清除图片、防抖落盘与图片缺失回退。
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
		image, missing := a.backgroundImage(bg.HasImage)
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

// backgroundImage 返回缓存的背景图片；首次调用时从数据目录读取并解码。
//
// 参数：
//   - expected：设置里是否标记了已选择图片。
//
// 返回：解码后的位图（nil 表示不可用）与是否缺失。
func (a *App) backgroundImage(expected bool) (*ui.Bitmap, bool) {
	if !expected {
		a.resetBackgroundCache()
		return nil, false
	}
	if a.bgImageLoaded {
		return a.bgImage, a.bgMissing
	}
	a.bgImageLoaded = true
	data, err := a.store.ReadBackgroundImage()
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

// resetBackgroundCache 清空解码后的图片缓存，下次绘制时按设置重新加载。
func (a *App) resetBackgroundCache() {
	a.bgImage = nil
	a.bgImageLoaded = false
	a.bgMissing = false
}

// applyBackground 应用窗口背景设置并安排落盘。
// 模式或图片标记变化时清空图片缓存，避免滑杆拖动反复解码大图。
//
// 参数：
//   - bg：新的背景设置。
func (a *App) applyBackground(bg domain.Background) {
	old := a.store.Settings().Background
	next := settingsstate.NormalizeBackground(bg)
	a.store.SetBackground(next)
	if old.Mode != next.Mode || old.HasImage != next.HasImage {
		a.resetBackgroundCache()
	}
	a.scheduleBackgroundPersist()
	a.invalidate()
}

// scheduleBackgroundPersist 在短延迟后落盘，连续改动只写最后一次。
// 窗口尚未创建（单元测试）时同步落盘，保证测试可以确定地观察结果。
func (a *App) scheduleBackgroundPersist() {
	if a.win == nil {
		a.persist()
		return
	}
	if a.bgPersistTimer != nil {
		a.bgPersistTimer.Stop()
	}
	a.bgPersistTimer = time.AfterFunc(backgroundPersistDelay, func() {
		a.postMain(func() {
			a.bgPersistTimer = nil
			a.persist()
		})
	})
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
		if err := a.store.SaveBackgroundImage(data); err != nil {
			a.notifySettingsError("保存背景图片失败：" + err.Error())
			return
		}
		bg := a.store.Settings().Background
		bg.Mode = design.BackdropImage
		bg.HasImage = true
		a.store.SetBackground(settingsstate.NormalizeBackground(bg))
		a.bgImage = image
		a.bgImageLoaded = true
		a.bgMissing = false
		a.bgMissingNotified = false
		a.persist()
		a.invalidate()
		a.notifySettingsSuccess("背景图片已更新")
	})
}

// clearBackgroundImage 删除已保存的图片并回退默认极光背景。
func (a *App) clearBackgroundImage() {
	if err := a.store.RemoveBackgroundImage(); err != nil {
		a.notifySettingsError("清除背景图片失败：" + err.Error())
		return
	}
	bg := a.store.Settings().Background
	bg.Mode = design.BackdropAurora
	bg.HasImage = false
	a.store.SetBackground(settingsstate.NormalizeBackground(bg))
	a.resetBackgroundCache()
	a.persist()
	a.invalidate()
	a.notifySettingsSuccess("已清除背景图片")
}

// colorOrTransparent 解析颜色文本；非法时返回透明色，由绘制层按主题底色处理。
func colorOrTransparent(value string) ui.Color {
	if color, ok := design.ParseHexColor(value); ok {
		return color
	}
	return ui.Transparent
}
