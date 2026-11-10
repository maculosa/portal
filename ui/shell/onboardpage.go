package shell

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/assets"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// 引导窗口尺寸与步骤数。
const (
	onboardWinWidth  = 860
	onboardWinHeight = 600
	onboardSteps     = 5
	// 两栏布局：左侧插图区 + 右侧内容区。
	onboardLeftW  = 380
	onboardRightW = 442 // 860 - 左栏 380 - 左右边距(14*2) - 栏间缝(10)
)

// 引导插图：assets 包在编译期嵌入 PNG，init 时解码为 Bitmap 供 ui.Image 渲染。
var (
	onboardWelcomeBmp  *ui.Bitmap
	onboardProjectsBmp *ui.Bitmap
	onboardServersBmp  *ui.Bitmap
	onboardAccountsBmp *ui.Bitmap
	onboardFinishBmp   *ui.Bitmap
)

func init() {
	onboardWelcomeBmp = decodeOnboardImg("onboard_welcome")
	onboardProjectsBmp = decodeOnboardImg("onboard_projects")
	onboardServersBmp = decodeOnboardImg("onboard_servers")
	onboardAccountsBmp = decodeOnboardImg("onboard_accounts")
	onboardFinishBmp = decodeOnboardImg("onboard_finish")
}

// decodeOnboardImg 按前缀匹配嵌入的 PNG 文件并解码为 Bitmap。
func decodeOnboardImg(prefix string) *ui.Bitmap {
	entries, err := assets.Onboard.ReadDir("onboard")
	if err != nil {
		panic("ui/shell: 读取引导插图目录失败：" + err.Error())
	}
	for _, e := range entries {
		if len(e.Name()) > len(prefix) && e.Name()[:len(prefix)+1] == prefix+"_" {
			data, err := assets.Onboard.ReadFile("onboard/" + e.Name())
			if err != nil {
				continue
			}
			bmp, err := ui.DecodeBitmap(data)
			if err != nil {
				continue
			}
			return bmp
		}
	}
	panic("ui/shell: 缺少引导插图 " + prefix + "_*.png")
}

// onboardView 构建首次使用引导窗口的根视图：两栏布局（插图 + 内容）。
func (a *App) onboardView(c *ui.Context) {
	applyGlassTheme(c)
	t := c.Theme()
	widget.GlassBackdrop(c).Children(func() {
		ui.Column(c).Grow(1).MinHeight(0).Children(func() {
			a.onboardTitleBarStrip(c)
			ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Padding(0, 14, 14).Gap(10).Children(func() {
				a.onboardLeftPanel(c, t)
				a.onboardRightPanel(c, t)
			})
		})
	})
	widget.GlassToastViewport(c)
}

// onboardLeftPanel 左侧插图区：强调色染的玻璃面板 + 步骤指示 + 插图。
func (a *App) onboardLeftPanel(c *ui.Context, t *ui.Theme) {
	widget.GlassPaneTinted(ui.Column(c).Width(onboardLeftW).Shrink(0), widget.GlassPaneRadius, t.Accent.Alpha(0.10)).
		Border(1, widget.GlassHairline(t)).Children(func() {
		// 顶部步骤指示圆点。
		a.onboardStepDots(c, t)
		// 居中插图。
		ui.Spacer(c)
		a.onboardIllustration(c)
		ui.Spacer(c)
		// 底部步骤编号。
		ui.Textf(c, "%d / %d", a.onboardStep+1, onboardSteps).
			FontSize(12).TextColor(t.TextMuted).Center().Padding(0, 0, 16, 0)
	})
}

// onboardIllustration 根据当前步骤渲染对应的插图。
func (a *App) onboardIllustration(c *ui.Context) {
	var bmp *ui.Bitmap
	switch a.onboardStep {
	case 0:
		bmp = onboardWelcomeBmp
	case 1:
		bmp = onboardProjectsBmp
	case 2:
		bmp = onboardServersBmp
	case 3:
		bmp = onboardAccountsBmp
	case 4:
		bmp = onboardFinishBmp
	}
	if bmp == nil {
		return
	}
	ui.Image(c, bmp).Size(320, 320).Fit(ui.Contain).Radius(24)
}

// onboardRightPanel 右侧内容区：标题 + 描述 + 功能要点。
func (a *App) onboardRightPanel(c *ui.Context, t *ui.Theme) {
	widget.GlassPane(ui.Column(c).Width(onboardRightW).Shrink(0), widget.GlassPaneRadius).
		Border(1, widget.GlassHairline(t)).Children(func() {
		ui.Column(c).Grow(1).MinHeight(0).Padding(32, 36, 24, 24).Children(func() {
			switch a.onboardStep {
			case 0:
				a.onboardWelcomeContent(c, t)
			case 1:
				a.onboardProjectsContent(c, t)
			case 2:
				a.onboardServersContent(c, t)
			case 3:
				a.onboardAccountsContent(c, t)
			case 4:
				a.onboardFinishContent(c, t)
			}
		})
		a.onboardNav(c, t)
	})
}

// onboardWelcomeContent 步骤 0 右侧内容：Portal 品牌 + 四张功能卡片。
func (a *App) onboardWelcomeContent(c *ui.Context, t *ui.Theme) {
	ui.Column(c).Gap(20).Children(func() {
		ui.Column(c).Gap(4).Children(func() {
			ui.Text(c, "Portal").FontSize(32).Bold()
			ui.Text(c, "项目 · 服务器 · 账号资产管理工具").FontSize(14).TextColor(t.TextMuted)
		})
		ui.Column(c).Gap(10).Children(func() {
			ui.Row(c).Gap(10).Children(func() {
				onboardFeatureCard(c, t, folderIcon, "本地项目", "管理代码库、运行任务、查看 Git 历史")
				onboardFeatureCard(c, t, serverIcon, "远端服务器", "SSH 执行命令、一键部署到线上")
			})
			ui.Row(c).Gap(10).Children(func() {
				onboardFeatureCard(c, t, personIcon, "账号凭据", "集中管理域名与登录凭据")
				onboardFeatureCard(c, t, backupIcon, "云端备份", "一键备份到坚果云，自动同步")
			})
		})
	})
}

// onboardProjectsContent 步骤 1 右侧内容。
func (a *App) onboardProjectsContent(c *ui.Context, t *ui.Theme) {
	ui.Column(c).Gap(16).Children(func() {
		ui.Column(c).Gap(6).Children(func() {
			ui.Text(c, "管理本地项目").FontSize(24).Bold()
			ui.Text(c, "把常用的代码库添加到 Portal，集中管理任务、文档与版本").
				FontSize(14).TextColor(t.TextMuted).Wrap()
		})
		onboardFeatureList(c, t,
			"添加项目文件夹，自动探测 Git 与任务",
			"运行构建、测试、部署等命令",
			"查看 Git 历史、编辑 Markdown 文档",
		)
	})
}

// onboardServersContent 步骤 2 右侧内容。
func (a *App) onboardServersContent(c *ui.Context, t *ui.Theme) {
	ui.Column(c).Gap(16).Children(func() {
		ui.Column(c).Gap(6).Children(func() {
			ui.Text(c, "连接远端服务器").FontSize(24).Bold()
			ui.Text(c, "通过 SSH 管理远端服务器，执行命令与部署代码").
				FontSize(14).TextColor(t.TextMuted).Wrap()
		})
		onboardFeatureList(c, t,
			"添加服务器，配置 SSH 连接信息",
			"一键部署代码到远端目录",
			"管理宝塔 / 1Panel 等面板",
			"记录服务器规格与到期时间",
		)
	})
}

// onboardAccountsContent 步骤 3 右侧内容。
func (a *App) onboardAccountsContent(c *ui.Context, t *ui.Theme) {
	ui.Column(c).Gap(16).Children(func() {
		ui.Column(c).Gap(6).Children(func() {
			ui.Text(c, "集中管理账号").FontSize(24).Bold()
			ui.Text(c, "把域名与登录凭据集中管理，密码安全存储在系统钥匙串").
				FontSize(14).TextColor(t.TextMuted).Wrap()
		})
		onboardFeatureList(c, t,
			"添加服务域名与登录凭据",
			"密码存入系统钥匙串，不落盘",
			"按项目引用账号，多人协作",
		)
	})
}

// onboardFinishContent 步骤 4 右侧内容：汇总 + 行动号召。
func (a *App) onboardFinishContent(c *ui.Context, t *ui.Theme) {
	ui.Column(c).Gap(16).Children(func() {
		ui.Column(c).Gap(6).Children(func() {
			ui.Text(c, "一切就绪").FontSize(28).Bold()
			ui.Text(c, "以下是你可以立即上手的事情").FontSize(14).TextColor(t.TextMuted)
		})
		onboardFeatureList(c, t,
			"添加项目文件夹开始管理代码",
			"配置服务器实现一键部署",
			"录入账号凭据集中管理",
			"开启坚果云备份保护数据",
		)
	})
}

// onboardTitleBarStrip 引导窗口顶部的可拖拽窗口条。
func (a *App) onboardTitleBarStrip(c *ui.Context) {
	bar := c.TitleBar()
	if bar.Height <= 0 {
		return
	}
	ui.Row(c).FillWidth().Height(bar.Height).Shrink(0).DragWindow()
}

// onboardStepDots 构建步骤指示器：当前步骤高亮，其余暗淡。
func (a *App) onboardStepDots(c *ui.Context, t *ui.Theme) {
	ui.Row(c).Center().Gap(8).Padding(16).Children(func() {
		for i := 0; i < onboardSteps; i++ {
			size := float32(6)
			bg := t.SurfaceHover
			if i == a.onboardStep {
				size = 8
				bg = t.Accent
			}
			ui.Row(c).Width(size).Height(size).Radius(999).Background(bg)
		}
	})
}

// onboardNav 构建底部导航栏：左侧跳过、右侧上一步/下一步/开始使用。
func (a *App) onboardNav(c *ui.Context, t *ui.Theme) {
	ui.Row(c).FillWidth().Padding(20, 24).AlignItems(ui.Center).
		BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
		// 左侧：跳过（仅非最后一步显示）。
		if a.onboardStep < onboardSteps-1 {
			if a.iconButton(c, buttonSpec{
				icon: closeIcon, text: "跳过", label: "跳过引导", meaning: "跳过首次引导，直接进入应用",
			}).Clicked() {
				a.onboardSkip()
			}
		} else {
			ui.Spacer(c).Width(60)
		}
		ui.Spacer(c)
		// 右侧：上一步 + 下一步/开始使用。
		if a.onboardStep > 0 {
			if a.iconButton(c, buttonSpec{
				icon: arrowLeftIcon, text: "上一步", meaning: "回到上一个引导步骤",
			}).Clicked() {
				a.onboardPrev()
			}
		}
		if a.onboardStep == onboardSteps-1 {
			if a.iconButton(c, buttonSpec{
				icon: checkIcon, text: "开始使用", meaning: "完成引导并进入应用", primary: true,
			}).Clicked() {
				a.finishOnboard()
			}
		} else {
			if a.iconButton(c, buttonSpec{
				icon: arrowRightIcon, text: "下一步", meaning: "继续下一个引导步骤", primary: true,
			}).Clicked() {
				a.onboardNext()
			}
		}
	})
}

// showOnboardWindow 创建并显示首次使用引导窗口。
func (a *App) showOnboardWindow() {
	w := mygo.NewWindow(mygo.WindowOptions{
		Title:           "",
		Width:           onboardWinWidth,
		Height:          onboardWinHeight,
		MinWidth:        onboardWinWidth,
		MinHeight:       onboardWinHeight,
		TitleBarStyle:   mygo.TitleBarHidden,
		DisableResize:   true,
		DisableMinimize: true,
		DisableMaximize: true,
		Content:         ui.View(a.onboardView),
	})
	a.onboardWin = w
	a.onboardStep = 0
	w.OnClosed(func() {
		a.onboardWin = nil
		a.store.SetOnboarded()
		_ = a.store.Save()
		if a.win != nil {
			a.win.Show()
			a.win.Focus()
		}
	})
}

// onboardNext 前进一步；最后一步点击时完成引导。
func (a *App) onboardNext() {
	if a.onboardStep >= onboardSteps-1 {
		a.finishOnboard()
		return
	}
	a.onboardStep++
	a.invalidate()
}

// onboardPrev 回退一步。
func (a *App) onboardPrev() {
	if a.onboardStep > 0 {
		a.onboardStep--
		a.invalidate()
	}
}

// onboardSkip 跳过引导：标记完成并关闭窗口。
func (a *App) onboardSkip() {
	a.finishOnboard()
}

// finishOnboard 完成引导：关闭窗口（OnClosed 回调负责标记与显示主窗口）。
func (a *App) finishOnboard() {
	if a.onboardWin != nil {
		a.onboardWin.Close()
	}
}

// replayOnboard 在设置页触发：关闭设置窗口，重新弹出引导窗口。
func (a *App) replayOnboard() {
	a.closeSettingsWindow()
	a.onboardStep = 0
	a.showOnboardWindow()
}

// onboardFeatureCard 构建欢迎页里的一张功能卡片。
func onboardFeatureCard(c *ui.Context, t *ui.Theme, icon *ui.SVG, title, desc string) {
	widget.Tile(ui.Column(c).Width(180).Gap(6).Padding(14), t, widget.GlassCardRadius).
		Children(func() {
			ui.Icon(c, icon).FontSize(18).TextColor(t.Accent)
			ui.Text(c, title).FontSize(13).Bold()
			ui.Text(c, desc).FontSize(11).TextColor(t.TextMuted).Wrap()
		})
}

// onboardFeatureList 构建功能要点列表（带勾选标记）。
func onboardFeatureList(c *ui.Context, t *ui.Theme, items ...string) {
	widget.Tile(ui.Column(c).Gap(10).Padding(16), t, widget.GlassCardRadius).
		Children(func() {
			for _, item := range items {
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "✓").FontSize(13).TextColor(t.Accent)
					ui.Text(c, item).FontSize(13).TextColor(t.Text).Wrap()
				})
			}
		})
}

// blendColor 将颜色 c 与白色按比例混合，返回更浅的版本（用于左侧面板背景）。
// ratio 0 = 白色，ratio 1 = 原色。
func blendColor(c ui.Color, ratio float32) ui.Color {
	w := uint8(255)
	return ui.Color{
		R: uint8(float32(c.R)*ratio + float32(w)*(1-ratio)),
		G: uint8(float32(c.G)*ratio + float32(w)*(1-ratio)),
		B: uint8(float32(c.B)*ratio + float32(w)*(1-ratio)),
		A: c.A,
	}
}
