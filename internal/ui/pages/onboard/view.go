// 文件：internal/ui/pages/onboard/view.go
// 功能：首次使用引导窗口的视图：两栏布局（左边插图 + 右边内容），底部上一步 / 下一步 /
//       跳过 / 开始使用，顶部步骤圆点；不持有步骤状态。
// 作者：Portal
// 日期：2026-11-15

package onboard

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/platform/keychain"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/onboardstate"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// View 构建首次使用引导窗口的根视图：两栏布局（插图 + 内容）。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力。
func View(c *ui.Context, h Host) {
	h.OnboardApplyGlassTheme(c)
	// 引导窗口是不透明独立窗口、没有系统玻璃材质，面板一律用着色器玻璃。
	widget.SetNativeGlass(false)
	t := c.Theme()
	step := h.OnboardStep()
	widget.GlassBackdrop(c).Children(func() {
		ui.Column(c).Grow(1).MinHeight(0).Children(func() {
			TitleBarStrip(c)
			ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Padding(0, 14, 14).Gap(10).Children(func() {
				leftPanel(c, t, step)
				rightPanel(c, t, h, step)
			})
		})
	})
	widget.GlassToastViewport(c)
}

// leftPanel 左侧插图区：强调色染的玻璃面板 + 步骤指示 + 插图。
//
// 参数：
//   - c：绘制上下文；
//   - t：当前主题；
//   - step：当前步骤。
func leftPanel(c *ui.Context, t *ui.Theme, step int) {
	widget.GlassPaneTinted(ui.Column(c).Width(onboardstate.LeftWidth).Shrink(0),
		widget.GlassPaneRadius, t.Accent.Alpha(0.10)).
		Border(1, widget.GlassHairline(t)).Children(func() {
		// 顶部步骤指示圆点。
		stepDots(c, t, step)
		// 居中插图：占满剩余高度，图标与光晕一起居中。
		illustration(c, step)
		// 底部步骤编号。
		ui.Row(c).FillWidth().Center().Padding(0, 0, 18, 0).Children(func() {
			ui.Textf(c, "%d / %d", step+1, onboardstate.Steps).
				FontSize(12).TextColor(t.TextMuted)
		})
	})
}

// illustration 渲染当前步骤的插图：同心圆光晕 + 强调色图标。
// 用矢量图形而非位图，保证深色版式下与 Graphite 原型一致。
//
// 参数：
//   - c：绘制上下文；
//   - step：当前步骤。
func illustration(c *ui.Context, step int) {
	t := c.Theme()
	accent := t.Accent
	ic := []*ui.SVG{folderIcon, folderIcon, serverIcon, personIcon, checkIcon}[step]
	ui.Box(c).FillWidth().Grow(1).Center().Draw(func(p *ui.Painter, r ui.Rect) {
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		for _, ring := range []struct {
			radius float32
			alpha  float32
		}{{150, 0.03}, {118, 0.05}, {84, 0.08}} {
			p.Fill(ui.Rect{X: cx - ring.radius, Y: cy - ring.radius,
				W: ring.radius * 2, H: ring.radius * 2},
				accent.Alpha(ring.alpha), ring.radius)
		}
		p.Stroke(ui.Rect{X: cx - 150, Y: cy - 150, W: 300, H: 300},
			accent.Alpha(0.22), 150, 1)
	}).Children(func() {
		ui.Icon(c, ic).FontSize(76).TextColor(accent)
	})
}

// rightPanel 右侧内容区：标题 + 描述 + 功能要点，底部导航。
//
// 参数：
//   - c：绘制上下文；
//   - t：当前主题；
//   - h：宿主能力；
//   - step：当前步骤。
func rightPanel(c *ui.Context, t *ui.Theme, h Host, step int) {
	widget.GlassPane(ui.Column(c).Width(onboardstate.RightWidth).Shrink(0), widget.GlassPaneRadius).
		Border(1, widget.GlassHairline(t)).Children(func() {
		ui.Column(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
			ui.Scroll(c).Grow(1).MinHeight(0).FillWidth().
				Padding(28, 32, 20, 32).Children(func() {
				stepChip(c, t, step)
				ui.Box(c).Height(6)
				switch step {
				case 0:
					welcomeContent(c, t)
				case 1:
					projectsContent(c, t)
				case 2:
					serversContent(c, t)
				case 3:
					accountsContent(c, t)
				case 4:
					finishContent(c, t)
				}
			})
		})
		nav(c, t, h, step)
	})
}

// stepChip 构建右侧内容顶部的步骤徽标：序号 + 步骤名。
//
// 参数：
//   - c：绘制上下文；
//   - t：当前主题；
//   - step：当前步骤。
func stepChip(c *ui.Context, t *ui.Theme, step int) {
	names := []string{"欢迎", "项目", "服务器", "账号", "完成"}
	ui.Row(c).Height(22).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Row(c).Height(20).Padding(0, 7).Radius(999).
			Background(design.GraphiteAccentSoft()).Border(1, design.GraphiteAccentLine()).
			AlignItems(ui.Center).Children(func() {
			ui.Textf(c, "%02d", step+1).Font("monospace").FontSize(10).
				TextColor(t.Accent)
		})
		ui.Text(c, names[step]).FontSize(12).TextColor(design.GraphiteText2())
	})
}

// welcomeContent 步骤 0 右侧内容：Portal 品牌 + 四张功能卡片。
//
// 参数：
//   - c：绘制上下文；
//   - t：当前主题。
func welcomeContent(c *ui.Context, t *ui.Theme) {
	ui.Column(c).Gap(20).Children(func() {
		ui.Column(c).Gap(4).Children(func() {
			ui.Text(c, "Portal").FontSize(32).Bold()
			ui.Text(c, "项目 · 服务器 · 账号资产管理工具").FontSize(14).TextColor(t.TextMuted)
		})
		ui.Column(c).Gap(10).Children(func() {
			ui.Row(c).Gap(10).Children(func() {
				featureCard(c, t, folderIcon, "本地项目", "管理代码库、运行任务、查看 Git 历史")
				featureCard(c, t, serverIcon, "远端服务器", "SSH 执行命令、一键部署到线上")
			})
			ui.Row(c).Gap(10).Children(func() {
				featureCard(c, t, personIcon, "账号凭据", "集中管理域名与登录凭据")
				featureCard(c, t, backupIcon, "云端备份", "一键备份到坚果云，自动同步")
			})
		})
		widget.Tile(ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).
			Padding(12), t, widget.GlassCardRadius).Children(func() {
			ui.Icon(c, lockIcon).FontSize(14).TextColor(t.Accent)
			ui.Text(c, "数据只保存在本机。密码写入系统钥匙串或本地密码库，不进入项目配置。").
				FontSize(11).TextColor(t.TextMuted).Wrap().Grow(1)
		})
	})
}

// projectsContent 步骤 1 右侧内容。
//
// 参数：
//   - c：绘制上下文；
//   - t：当前主题。
func projectsContent(c *ui.Context, t *ui.Theme) {
	ui.Column(c).Gap(16).Children(func() {
		ui.Column(c).Gap(6).Children(func() {
			ui.Text(c, "管理本地项目").FontSize(24).Bold()
			ui.Text(c, "把常用的代码库添加到 Portal，集中管理任务、文档与版本").
				FontSize(14).TextColor(t.TextMuted).Wrap()
		})
		featureList(c, t,
			"添加项目文件夹，自动探测 Git 与任务",
			"运行构建、测试、部署等命令",
			"查看 Git 历史、编辑 Markdown 文档",
		)
	})
}

// serversContent 步骤 2 右侧内容。
//
// 参数：
//   - c：绘制上下文；
//   - t：当前主题。
func serversContent(c *ui.Context, t *ui.Theme) {
	ui.Column(c).Gap(16).Children(func() {
		ui.Column(c).Gap(6).Children(func() {
			ui.Text(c, "连接远端服务器").FontSize(24).Bold()
			ui.Text(c, "通过 SSH 管理远端服务器，执行命令与部署代码").
				FontSize(14).TextColor(t.TextMuted).Wrap()
		})
		featureList(c, t,
			"添加服务器，配置 SSH 连接信息",
			"一键部署代码到远端目录",
			"管理宝塔 / 1Panel 等面板",
			"记录服务器规格与到期时间",
		)
	})
}

// accountsContent 步骤 3 右侧内容。
//
// 参数：
//   - c：绘制上下文；
//   - t：当前主题。
func accountsContent(c *ui.Context, t *ui.Theme) {
	ui.Column(c).Gap(16).Children(func() {
		ui.Column(c).Gap(6).Children(func() {
			ui.Text(c, "集中管理账号").FontSize(24).Bold()
			ui.Text(c, "把域名与登录凭据集中管理，密码安全存储在"+keychain.StoreName()).
				FontSize(14).TextColor(t.TextMuted).Wrap()
		})
		featureList(c, t,
			"添加服务域名与登录凭据",
			"密码存入"+keychain.StoreName()+"，不落盘",
			"按项目引用账号，多人协作",
		)
	})
}

// finishContent 步骤 4 右侧内容：汇总 + 行动号召。
//
// 参数：
//   - c：绘制上下文；
//   - t：当前主题。
func finishContent(c *ui.Context, t *ui.Theme) {
	ui.Column(c).Gap(16).Children(func() {
		ui.Column(c).Gap(6).Children(func() {
			ui.Text(c, "一切就绪").FontSize(28).Bold()
			ui.Text(c, "以下是你可以立即上手的事情").FontSize(14).TextColor(t.TextMuted)
		})
		featureList(c, t,
			"添加项目文件夹开始管理代码",
			"配置服务器实现一键部署",
			"录入账号凭据集中管理",
			"开启坚果云备份保护数据",
		)
	})
}

// TitleBarStrip 引导窗口顶部的可拖拽窗口条。
//
// 参数：
//   - c：绘制上下文。
func TitleBarStrip(c *ui.Context) {
	bar := c.TitleBar()
	if bar.Height <= 0 {
		return
	}
	ui.Row(c).FillWidth().Height(bar.Height).Shrink(0).DragWindow()
}

// stepDots 构建步骤指示器：当前步骤高亮，其余暗淡。
//
// 参数：
//   - c：绘制上下文；
//   - t：当前主题；
//   - step：当前步骤。
func stepDots(c *ui.Context, t *ui.Theme, step int) {
	ui.Row(c).Center().Gap(8).Padding(16).Children(func() {
		for i := 0; i < onboardstate.Steps; i++ {
			size := float32(6)
			bg := design.GraphiteDisabled()
			if i == step {
				size = 8
				bg = t.Accent
			}
			ui.Row(c).Width(size).Height(size).Radius(999).Background(bg)
		}
	})
}

// nav 构建底部导航栏：左侧跳过、右侧上一步/下一步/开始使用。
//
// 参数：
//   - c：绘制上下文；
//   - t：当前主题；
//   - h：宿主能力；
//   - step：当前步骤。
func nav(c *ui.Context, t *ui.Theme, h Host, step int) {
	ui.Row(c).FillWidth().Padding(20, 24).AlignItems(ui.Center).
		BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
		// 左侧：跳过（仅非最后一步显示）。
		if !onboardstate.IsLast(step) {
			if h.OnboardButton(c, Button{
				Icon: closeIcon, Text: "跳过", Label: "跳过引导", Meaning: "跳过首次引导，直接进入应用",
			}).Clicked() {
				h.OnboardSkip()
			}
		} else {
			ui.Spacer(c).Width(60)
		}
		ui.Spacer(c)
		// 右侧：上一步 + 下一步/开始使用。
		if step > 0 {
			if h.OnboardButton(c, Button{
				Icon: arrowLeftIcon, Text: "上一步", Meaning: "回到上一个引导步骤",
			}).Clicked() {
				h.OnboardPrev()
			}
		}
		if onboardstate.IsLast(step) {
			if h.OnboardButton(c, Button{
				Icon: checkIcon, Text: "开始使用", Meaning: "完成引导并进入应用", Primary: true,
			}).Clicked() {
				h.OnboardFinish()
			}
		} else {
			if h.OnboardButton(c, Button{
				Icon: arrowRightIcon, Text: "下一步", Meaning: "继续下一个引导步骤", Primary: true,
			}).Clicked() {
				h.OnboardNext()
			}
		}
	})
}

// featureCard 构建欢迎页里的一张功能卡片。
//
// 参数：
//   - c：绘制上下文；
//   - t：当前主题；
//   - ic：卡片图标；
//   - title：卡片标题；
//   - desc：卡片说明。
func featureCard(c *ui.Context, t *ui.Theme, ic *ui.SVG, title, desc string) {
	widget.Tile(ui.Column(c).Width(180).Gap(6).Padding(14), t, widget.GlassCardRadius).
		Children(func() {
			ui.Icon(c, ic).FontSize(18).TextColor(t.Accent)
			ui.Text(c, title).FontSize(13).Bold()
			ui.Text(c, desc).FontSize(11).TextColor(t.TextMuted).Wrap()
		})
}

// featureList 构建功能要点列表（带勾选标记）。
//
// 参数：
//   - c：绘制上下文；
//   - t：当前主题；
//   - items：要点文本。
func featureList(c *ui.Context, t *ui.Theme, items ...string) {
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
