// 文件：internal/ui/shell/background.go
// 功能：窗口背景的外壳逻辑：把设置转换成绘制参数、缓存解码后的图片、
//       选择 / 清除图片、维护最近使用历史、防抖落盘与图片缺失回退。
// 作者：Portal
// 日期：2026-11-16

package shell

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
	"image/png"
	"math"
	"os"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
	xdraw "golang.org/x/image/draw"

	_ "golang.org/x/image/bmp" // 注册 BMP 解码，供剪裁使用
	_ "golang.org/x/image/webp"
	_ "image/gif" // 注册 GIF 解码，供剪裁使用
	_ "image/jpeg"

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
	out.Start, out.End = settingsstate.GradientRange(bg)
	if bg.ImageFit == design.ImageFitContain {
		out.Fit = ui.Contain
	}
	// 背景是应用级设置：同步结构面板的材质选择，Liquid Glass 模式下
	// 面板改用系统玻璃，其余模式沿用着色器玻璃以透过自绘背景。
	syncBackdropMaterial(bg.Mode)
	switch bg.Mode {
	case design.BackdropPreset:
		preset, ok := design.BackdropPresetByID(bg.Preset)
		if !ok {
			out.Mode = design.BackdropAurora
			break
		}
		out.Preset = preset
	case design.BackdropIllustration:
		out.Preset, _ = design.IllustrationPresetByID(bg.Preset)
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

// syncBackdropMaterial 把背景模式同步到结构面板的玻璃材质选择。
// 玻璃模式下窗口背景整层不绘制，面板必须改用系统玻璃才能看到材质；
// 其他模式下必须用着色器玻璃，否则系统材质会挡掉自绘壁纸。
//
// 参数：
//   - mode：design.Backdrop* 取值。
func syncBackdropMaterial(mode string) {
	widget.SetNativeGlass(mode == design.BackdropGlass)
}

// syncWindowOpacity 把背景不透明度同步到主窗口的整体不透明度。
// 拖动滑杆或调色时每次输入都会调用：按 8 位透明度的一级（1/255）量化，
// 值没有可见变化就不再调用原生接口。窗口尚未创建（单元测试）时直接跳过。
//
// 参数：
//   - background：背景不透明度，取值 0..1。
func (a *App) syncWindowOpacity(background float32) {
	if a.win == nil {
		return
	}
	next := math.Round(settingsstate.WindowOpacity(background)*255) / 255
	if next == a.winOpacity {
		return
	}
	a.winOpacity = next
	a.win.SetOpacity(next)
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

// backgroundPreviewImage 返回设置页外观分类用的当前背景图片快照：只在图片模式
// 且已保存图片文件时解码（与主窗口共用同一份缓存），非图片模式或未选图时为 nil。
// 不同步玻璃材质、不弹缺失提示，供状态快照每帧调用。
//
// 返回：解码后的位图；不可用时为 nil。
func (a *App) backgroundPreviewImage() *ui.Bitmap {
	bg := settingsstate.NormalizeBackground(a.store.Settings().Background)
	if bg.Mode != design.BackdropImage {
		return nil
	}
	name := settingsstate.BackgroundImageName(bg)
	if name == "" {
		return nil
	}
	image, _ := a.backgroundImage(name)
	return image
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

// historyImage 返回历史背景图片的缩略图位图。
// 首次使用时在后台读盘、解码并缩小到 historyThumbW×historyThumbH 左右，
// 生成前返回 nil（卡片先铺底色），完成后重绘；缓存里只留缩小后的位图。
//
// 参数：
//   - name：图片文件名。
//
// 返回：位图（nil 表示还在生成、缺失或不可解码）与是否缺失。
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
	if a.bgHistoryLoading[name] {
		return nil, false
	}
	if a.bgHistoryLoading == nil {
		a.bgHistoryLoading = make(map[string]bool)
	}
	a.bgHistoryLoading[name] = true
	var thumb *ui.Bitmap
	a.asyncRun(func() error {
		data, err := a.store.ReadBackgroundImageFile(name)
		if err != nil {
			return err
		}
		thumb, err = decodeThumbnail(data, historyThumbW, historyThumbH)
		return err
	}, func(err error) {
		delete(a.bgHistoryLoading, name)
		// 生成期间这条历史可能已被清掉，不再缓存它。
		if !a.backgroundHistoryUses(name) {
			return
		}
		if err != nil {
			if a.bgHistoryMissing == nil {
				a.bgHistoryMissing = make(map[string]bool)
			}
			a.bgHistoryMissing[name] = true
		} else {
			if a.bgHistoryImages == nil {
				a.bgHistoryImages = make(map[string]*ui.Bitmap)
			}
			a.bgHistoryImages[name] = thumb
		}
		a.invalidate()
	})
	// 没有窗口（单元测试）时 asyncRun 同步执行，结果此时已就绪。
	if image, ok := a.bgHistoryImages[name]; ok {
		return image, false
	}
	return nil, a.bgHistoryMissing[name]
}

// historyThumbW、historyThumbH 是历史缩略图的目标尺寸：卡片 78×46 的两倍，高分屏上仍清晰。
const historyThumbW, historyThumbH = 156, 92

// decodeThumbnail 解码图片并按「铺满」缩小到刚好覆盖 w×h；原图更小时不放大。
//
// 参数：
//   - data：图片字节；
//   - w、h：缩略图要覆盖的尺寸（像素）。
//
// 返回：缩略图位图与错误。
func decodeThumbnail(data []byte, w, h int) (*ui.Bitmap, error) {
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	b := src.Bounds()
	scale := max(float64(w)/float64(b.Dx()), float64(h)/float64(b.Dy()))
	if scale >= 1 {
		return ui.NewBitmap(src), nil
	}
	dw := max(1, int(math.Ceil(float64(b.Dx())*scale)))
	dh := max(1, int(math.Ceil(float64(b.Dy())*scale)))
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	xdraw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, b, xdraw.Src, nil)
	return ui.NewBitmap(dst), nil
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
	syncBackdropMaterial(next.Mode)
	a.syncWindowOpacity(settingsstate.BackgroundOpacity(next))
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
// 同一次调色（同一模式下连续换成历史里没有的新颜色）只占一条历史：
// 新颜色替换掉本次调色刚加入的那条，而不是逐条堆积，
// 否则拖几下取色器就会把上限内的图片记录挤出去，图片文件随之被清理。
//
// 参数：
//   - bg：当前背景设置。
func (a *App) recordBackgroundHistory(bg domain.Background) {
	next := settingsstate.NormalizeBackground(bg)
	key := settingsstate.BackgroundHistoryKey(next)
	history := a.store.Settings().BackgroundHistory
	isColor := next.Mode == design.BackdropSolid || next.Mode == design.BackdropGradient
	streak := a.bgColorStreak
	if !isColor || streak.Mode != next.Mode {
		streak = domain.Background{}
	}
	streakKey := ""
	if streak.Mode != "" {
		streakKey = settingsstate.BackgroundHistoryKey(streak)
	}
	if key != streakKey {
		existed := slices.ContainsFunc(history, func(b domain.Background) bool {
			return settingsstate.BackgroundHistoryKey(settingsstate.NormalizeBackground(b)) == key
		})
		if !existed && streakKey != "" {
			history = slices.DeleteFunc(slices.Clone(history), func(b domain.Background) bool {
				return settingsstate.BackgroundHistoryKey(settingsstate.NormalizeBackground(b)) == streakKey
			})
		}
		streak = domain.Background{}
		if isColor && !existed {
			streak = next
		}
	}
	a.bgColorStreak = streak
	a.store.SetBackgroundHistory(settingsstate.AppendBackgroundHistory(history, next))
	a.pruneBackgroundFiles()
}

// endBackgroundColorStreak 结束本次调色：先落盘尚在防抖中的改动（让它仍并入
// 当前这条历史），之后的新颜色会另起一条历史。
func (a *App) endBackgroundColorStreak() {
	if a.bgPersistTimer != nil {
		a.bgPersistTimer.Stop()
		a.bgPersistTimer = nil
		a.persistBackground()
	}
	a.bgColorStreak = domain.Background{}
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

// errBackgroundImageNotFile 表示拖入的路径不是文件（例如文件夹）。
var errBackgroundImageNotFile = errors.New("shell: background image must be a file")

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
		data, image, err = a.readBackgroundImage(path)
		return err
	}, func(err error) {
		a.finishBackgroundImageLoad(data, image, err)
	})
}

// dropBackgroundImage 处理从 Finder / 资源管理器拖入的图片文件。
// 读取与解码在后台协程完成，保存与应用回到主线程执行。
//
// 参数：
//   - path：拖入文件的本地路径。
func (a *App) dropBackgroundImage(path string) {
	var data []byte
	var image *ui.Bitmap
	a.asyncRun(func() error {
		var err error
		data, image, err = a.readBackgroundImage(path)
		return err
	}, func(err error) {
		a.finishBackgroundImageLoad(data, image, err)
	})
}

// readBackgroundImage 读取并校验图片文件，解码为位图；只在后台协程调用。
//
// 参数：
//   - path：图片文件路径。
//
// 返回：原始字节、解码后的位图与错误。
func (a *App) readBackgroundImage(path string) ([]byte, *ui.Bitmap, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, nil, err
	}
	if info.IsDir() {
		return nil, nil, errBackgroundImageNotFile
	}
	if info.Size() > maxBackgroundImageBytes {
		return nil, nil, errBackgroundImageTooLarge
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	decoded, err := ui.DecodeBitmap(raw)
	if err != nil {
		return nil, nil, errBackgroundImageUnsupported
	}
	return raw, decoded, nil
}

// finishBackgroundImageLoad 在主线程处理图片加载结果：提示错误，或保存并应用。
//
// 参数：
//   - data：图片原始字节；
//   - image：解码后的位图；
//   - err：读取或解码错误。
func (a *App) finishBackgroundImageLoad(data []byte, image *ui.Bitmap, err error) {
	switch {
	case errors.Is(err, errBackgroundImageTooLarge):
		a.notifySettingsError("图片超过 12MB，请换一张更小的图片")
		return
	case errors.Is(err, errBackgroundImageUnsupported):
		a.notifySettingsError("无法识别该图片格式，支持 PNG / JPG / WebP / BMP / GIF")
		return
	case errors.Is(err, errBackgroundImageNotFile):
		a.notifySettingsError("请拖入图片文件，而不是文件夹")
		return
	case err != nil:
		a.notifySettingsError("读取背景图片失败：" + err.Error())
		return
	case data == nil:
		return // 用户取消
	}
	// 先进入剪裁会话，由用户在预览里确定取景范围后再保存。
	a.cropData = data
	a.cropImage = image
	a.cropID++
	a.invalidate()
}

// saveAndApplyBackground 保存图片字节为新的背景文件并立即应用。
//
// 参数：
//   - data：图片原始字节；
//   - image：解码后的位图。
func (a *App) saveAndApplyBackground(data []byte, image *ui.Bitmap) {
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
}

// applyBackgroundCrop 按归一化取景框剪裁待处理图片并应用为背景。
//
// 参数：
//   - x、y、w、h：取景框在图片中的归一化位置与尺寸（0~1）。
func (a *App) applyBackgroundCrop(x, y, w, h float32) {
	if a.cropData == nil {
		return
	}
	img, _, err := image.Decode(bytes.NewReader(a.cropData))
	if err != nil {
		a.notifySettingsError("无法解析图片，请换一张图片")
		return
	}
	sub := cropImageRect(img, x, y, w, h)
	var buf bytes.Buffer
	if err := png.Encode(&buf, sub); err != nil {
		a.notifySettingsError("剪裁图片失败：" + err.Error())
		return
	}
	decoded, err := ui.DecodeBitmap(buf.Bytes())
	if err != nil {
		a.notifySettingsError("剪裁后的图片无法识别：" + err.Error())
		return
	}
	a.clearBackgroundCrop()
	a.saveAndApplyBackground(buf.Bytes(), decoded)
}

// cancelBackgroundCrop 放弃当前剪裁会话。
func (a *App) cancelBackgroundCrop() {
	a.clearBackgroundCrop()
	a.invalidate()
}

// clearBackgroundCrop 清空待剪裁的图片数据。
func (a *App) clearBackgroundCrop() {
	a.cropData = nil
	a.cropImage = nil
}

// cropImageRect 按归一化取景框裁剪图片，至少保留 8×8 像素。
//
// 参数：
//   - src：源图片；
//   - x、y、w、h：归一化取景框。
//
// 返回：裁剪后的图片。
func cropImageRect(src image.Image, x, y, w, h float32) image.Image {
	b := src.Bounds()
	width, height := b.Dx(), b.Dy()
	clamp := func(v float32) float32 { return min(max(v, 0), 1) }
	x, y, w, h = clamp(x), clamp(y), clamp(w), clamp(h)
	x0 := b.Min.X + int(x*float32(width))
	y0 := b.Min.Y + int(y*float32(height))
	x1 := b.Min.X + int((x+w)*float32(width))
	y1 := b.Min.Y + int((y+h)*float32(height))
	if x1-x0 < 8 {
		x1 = min(x0+8, b.Max.X)
	}
	if y1-y0 < 8 {
		y1 = min(y0+8, b.Max.Y)
	}
	return cropSubImage(src, image.Rect(x0, y0, x1, y1))
}

// cropSubImage 返回图片的指定区域，支持子图时零拷贝。
func cropSubImage(src image.Image, r image.Rectangle) image.Image {
	if sub, ok := src.(interface {
		SubImage(image.Rectangle) image.Image
	}); ok {
		return sub.SubImage(r)
	}
	dst := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(dst, dst.Bounds(), src, r.Min, draw.Src)
	return dst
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
