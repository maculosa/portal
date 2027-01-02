// 文件：internal/ui/pages/settings/background_preview.go
// 功能：「窗口背景」的效果预览带：按当前设置绘制背景层（含整体不透明度与
//       内容面板合成），以及各背景类型的一句说明。
// 作者：Portal
// 日期：2027-01-02

package settings

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/settingsstate"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// backgroundModeHint 返回背景类型下拉下方的一句说明：说明该模式是什么、
// 能调什么，顶替原先散在模式面板里的长段说明。
//
// 参数：
//   - mode：design.Backdrop* 取值。
//
// 返回：该模式的一句说明。
func backgroundModeHint(mode string) string {
	switch mode {
	case design.BackdropPreset:
		return "渐变打底加三团柔光，五套配色可选。"
	case design.BackdropIllustration:
		return "矢量场景插画，四套可选。"
	case design.BackdropSolid:
		return "单一颜色铺满主窗口。"
	case design.BackdropGradient:
		return "两种颜色沿指定角度过渡。"
	case design.BackdropImage:
		return "使用本机图片，可调填充方式与暗化。"
	case design.BackdropPaper:
		return "温暖纸底与细纤维纹理。"
	case design.BackdropFrosted:
		return "柔和彩色背景经过窗口内模糊，不依赖系统液态玻璃。"
	case design.BackdropBrutal:
		return "粗边框、硬阴影和高对比几何色块。"
	case design.BackdropGlass:
		// 设置窗口是不透明窗口、没有系统玻璃，这里显示的是极光；说明一下，
		// 免得用户以为切换没生效。
		return "液态玻璃透出主窗口后的系统材质；旧系统为磨砂，设置窗口显示极光预览。"
	default:
		return "默认背景：石墨底与极弱的左缘环境光。"
	}
}

// backgroundPreviewBlock 构建「效果预览」标题行与预览带：标题行左是块名、
// 右是一句即时更新的说明，下方是占满卡片内宽的预览带。
//
// 参数：
//   - c：绘制上下文；
//   - st：本帧状态快照。
func backgroundPreviewBlock(c *ui.Context, st Status) {
	t := c.Theme()
	ui.Column(c).FillWidth().Gap(design.SpaceSM).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, "效果预览").FontSize(design.FontBody).FontWeight(600).TextColor(t.Text)
			ui.Spacer(c)
			ui.Text(c, "随下方设置即时更新").FontSize(design.FontSmall).TextColor(t.TextMuted)
		})
		backgroundPreview(c, st)
	})
}

// backgroundPreview 构建背景效果预览带：底层按当前设置绘制背景（模式 / 颜色 /
// 角度 / 图片 / 暗化），整体不透明度淡向主题底色，再叠一层内容面板与三行文字示意。
// 内容面板用 design.ContentSurfaceAlpha 绘制：今天不透明，将来恢复半透明会自动生效。
//
// 参数：
//   - c：绘制上下文；
//   - st：本帧状态快照。
//
// 返回：预览带元素（可继续链式设置宽度约束）。
func backgroundPreview(c *ui.Context, st Status) ui.Element {
	t := c.Theme()
	bg := st.Background
	box := ui.Box(c).Key("background-preview").FillWidth().Height(appearancePreviewH).
		Radius(design.RadiusLG).Clip().Role(ui.RoleImage).Label("背景效果预览")
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		opacity := settingsstate.BackgroundOpacity(bg)
		start, end := settingsstate.GradientRange(bg)
		backdrop := widget.Backdrop{
			Mode: bg.Mode, From: previewColor(bg.Color), To: previewColor(bg.Color2),
			Angle: bg.Angle, Start: start, End: end,
			Image: st.BackgroundImage, Fit: backdropFit(bg.ImageFit), Dim: bg.Dim,
		}
		switch bg.Mode {
		case design.BackdropPreset:
			backdrop.Preset, _ = design.BackdropPresetByID(bg.Preset)
		case design.BackdropIllustration:
			backdrop.Preset, _ = design.IllustrationPresetByID(bg.Preset)
		}
		p.Fill(r, t.Background, 0)
		widget.PaintBackdropPreview(p, r, backdrop, t)
		if opacity < 1 {
			p.Fill(r, t.Background.Alpha(1-opacity), 0)
		}
		gutter := float32(6)
		pane := ui.Rect{X: r.X + gutter, Y: r.Y + gutter, W: r.W - 2*gutter, H: r.H - 2*gutter}
		content := design.ContentSurfaceAlpha(t,
			settingsstate.BackgroundContentOpacity(bg, defaultContentOpacity(t.Dark)))
		p.Fill(pane, content, design.RadiusLG)
		p.Stroke(pane, t.Border, design.RadiusLG, 1)
		bar := func(x, y, w, h float32, color ui.Color, radius float32) {
			p.Fill(ui.Rect{X: pane.X + x, Y: pane.Y + y, W: w, H: h}, color, radius)
		}
		bar(12, 12, 64, 6, t.Text.Alpha(0.82), 3)
		bar(12, 26, 150, 4, t.Text.Alpha(0.42), 2)
		bar(12, 36, 96, 4, t.Text.Alpha(0.42), 2)
	})
	box.DrawOver(func(p *ui.Painter, r ui.Rect) { p.Stroke(r, t.Border, design.RadiusLG, 1) })
	return box
}

// backdropFit 把图片填充方式设置换成绘制用的填充方式；未知值按铺满处理。
//
// 参数：
//   - value：design.ImageFit* 取值。
//
// 返回：ui.Cover 或 ui.Contain。
func backdropFit(value string) ui.Fit {
	if value == design.ImageFitContain {
		return ui.Contain
	}
	return ui.Cover
}
