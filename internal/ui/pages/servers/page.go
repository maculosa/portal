// 文件：page.go
// 功能：全局服务器库页的展示层结构：常驻顶区（页头、状态徽章、页签栏）、
//       当前页签的滚动内容与常驻底部动作条。
//       只描述「长什么样」并读取传入的草稿，不持有会话状态、不读写存储。
// 作者：Portal
// 日期：2026-11-15

package servers

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/icon"
	"cc.banmao.portal/portal/internal/ui/pages/runview"
	"cc.banmao.portal/portal/internal/ui/serverstate"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// pageWidth 是明细内容列的限宽（滚动区另有左右 28 内边距）：超过它的窗宽只增加页边距。
// 字段宽度不再用固定像素，改由 widget.FormGrid 的 12 列按比例分配。

// 服务器库页用到的图标（随二进制发布的静态资源，包初始化时解析一次）。
var (
	plusIcon        = icon.Must("plus")
	saveIcon        = icon.Must("save")
	closeIcon       = icon.Must("close")
	plugIcon        = icon.Must("plug")
	terminalIcon    = icon.Must("terminal")
	arrowLeftIcon   = icon.Must("arrow-left")
	arrowRightIcon  = icon.Must("arrow-right")
	chevronUpIcon   = icon.Must("chevron-up")
	chevronDownIcon = icon.Must("chevron-down")
	folderOpenIcon  = icon.Must("folder-open")
	externalIcon    = icon.Must("external")
	copyIcon        = icon.Must("copy")
)

// Button 描述服务器库页上的一个「图标 + 文字」按钮。
type Button struct {
	Icon    *ui.SVG // 左侧图标，必填
	Action  string  // 快捷键动作 ID，空字符串表示没有快捷键
	Text    string  // 可见文字（不含快捷键）
	Label   string  // 无障碍名，空时用 Text
	Meaning string  // 气泡里的含义说明，空时用 Text
	Primary bool    // 是否主色按钮
}

// Host 是服务器库页视图依赖的宿主能力，由应用外壳（*App）实现。
type Host interface {
	// ServerController 返回服务器模块的控制器。
	ServerController() *serverstate.Controller
	// ServerShortcuts 注册服务器模块快捷键。
	ServerShortcuts(c *ui.Context, id string, creating bool)
	// ServerByID 返回服务器的只读视图。
	ServerByID(id string) (*domain.Server, bool)
	// Button 构建「图标 + 文字」按钮（含快捷键与气泡）。
	LibraryButton(c *ui.Context, b Button) ui.Element
	// IconButton 构建纯图标按钮。
	LibraryIconButton(c *ui.Context, ic *ui.SVG, action, label, meaning string) ui.Element
	// PrimaryIconButton 构建主色纯图标按钮。
	LibraryPrimaryIconButton(c *ui.Context, ic *ui.SVG, action, label, meaning string) ui.Element
	// OverflowMenu 构建「⋯」溢出菜单按钮。
	LibraryOverflowMenu(c *ui.Context, label, tooltip string, build func(m *ui.Menu))
	// MenuShortcut 返回动作在菜单里展示的快捷键（修饰键 + 按键）。
	MenuShortcut(action string) (ui.Modifiers, ui.Key)
	// LibraryStats 汇总服务器库顶部的四个指标。
	LibraryStats() LibraryStats
	// ServerRecentDeploys 返回某台服务器最近的部署记录（跨项目，最多 3 条）。
	ServerRecentDeploys(serverID string) []domain.DeployRecord
	// LibraryOpenURL 用系统浏览器打开一个管理面板地址。
	LibraryOpenURL(url string)
	// ServerTagSuggestions 返回全部服务器已用过的标签（去重）。
	ServerTagSuggestions() []string
	// OwnerOptions 返回归属下拉的选项（含空值占位与当前值）。
	OwnerOptions(current string) []string
	// SecretAvailable 报告系统钥匙串是否可用。
	SecretAvailable() bool
	// SecretCopyable 报告某个钥匙串引用是否存在且可复制。
	SecretCopyable(ref string) bool
	// AutoFillAllowed 报告是否允许「打开并登录」自动填充账号密码。
	AutoFillAllowed() bool
	// OpenPanel 打开服务器面板：按设置用系统浏览器或应用内窗口。
	OpenPanel(serverID, panelID, title, url string)
	// OpenPanelLogin 在应用内打开面板并填入账号与密码。
	OpenPanelLogin(serverID, panelID, title, url, account string)
	// PasswordRow 构建一行密码编辑（输入框 + 复制 + ⋯ 清除）。
	PasswordRow(c *ui.Context, draft *string, ref, what string)
	// CopySecret 复制一个钥匙串条目（锁定态先解锁）。
	CopySecret(ref, what string)
	// OpenProject 跳转到项目页。
	OpenProject(id string)
	// NotifySuccess 以成功样式提示一条消息。
	NotifySuccess(msg string)
	// ShowNewServer 跳转到新建服务器页。
	ShowNewServer()
	// ShowWelcome 回到欢迎页。
	ShowWelcome()
}

// Page 构建全局服务器页（/s/{id} 与 /s/new，详情 / 管理面板两个页签）：
// 常驻顶区（页头、状态徽章、页签栏）+ 当前页签的滚动内容 + 常驻底部动作条；
// 删除服务器放在动作条最左，与右侧的保存 / 取消同条但分区。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力实现；
//   - id：服务器 ID；"new" 表示新建。
func Page(c *ui.Context, h Host, id string) {
	ctl := h.ServerController()
	draft := ctl.DraftFor(id)
	if draft == nil {
		return // 外壳已先判断并渲染 Missing
	}
	tab := ctl.TabFor(id) // 页签状态在服务器模块里，切换不推路由
	creating := id == "new"
	h.ServerShortcuts(c, id, creating)
	// 页面分三部分：常驻顶区、当前页签的滚动内容、常驻底部动作条。
	// 页签栏不随内容滚走，长表单滚到中部也能直接切页签；
	// 「保存 / 取消」不随内容滚走：长表单改完顶部字段也能直接落盘。
	// 顶区与滚动区各自限宽居中且同宽（FillWidth + 同一 MaxWidth），页头与表单左缘对齐；
	// 滚动区铺满窗宽，滚动条贴窗口右缘，宽窗口下留白变成均匀的页边距。
	ui.Scroll(c).Grow(1).FillWidth().Children(func() {
		ui.Column(c).FillWidth().Shrink(0).Children(func() {
			ui.Row(c).FillWidth().Height(52).Shrink(0).Padding(0, 28).Children(func() {
				header(c, h, draft, creating)
			})
			if !creating {
				ui.Row(c).FillWidth().Height(26).Shrink(0).Padding(0, 28).
					Children(func() { badges(c, h, draft) })
			}
			ui.Row(c).FillWidth().Height(40).Shrink(0).Padding(0, 28).Children(func() {
				tabBar(c, h, id, tab)
			})
		})
		ui.Row(c).FillWidth().Gap(design.ColumnGap).AlignItems(ui.Start).
			Padding(design.ContentPadTop, 28, design.ContentPadBot, 28).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(design.CardGap).Children(func() {
				if tab == serverstate.TabPanels {
					panels(c, h, draft)
				} else {
					if !creating {
						assetHead(c, h, draft)
						statsGrid(c, h.LibraryStats())
						accessBlock(c, h, draft)
						recentDeploysBlock(c, h, draft)
					}
					form(c, h, draft)
					credential(c, h, draft)
					asset(c, h, draft)
					spec(c, h, draft)
				}
			})
			if !creating {
				ui.Column(c).Width(design.GitDetailWidth).Shrink(0).Gap(design.CardGap).
					Children(func() { sideCards(c, h, draft) })
			}
		})
		actions(c, h, draft, creating)
	})
}

// Missing 构建「服务器不存在」页，用于路由指向已删除的服务器。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力实现。
func Missing(c *ui.Context, h Host) {
	ui.Column(c).Grow(1).Center().Gap(12).Children(func() {
		ui.Text(c, "服务器不存在或已被移除").FontSize(18).Bold()
		ui.Row(c).Gap(8).Children(func() {
			if h.LibraryButton(c, Button{
				Icon: plusIcon, Action: serverstate.ActionNew, Text: "新建服务器",
				Meaning: "新建一台服务器", Primary: true,
			}).Clicked() {
				h.ShowNewServer()
			}
			if h.LibraryButton(c, Button{
				Icon: arrowLeftIcon, Text: "返回首页", Meaning: "回到项目欢迎页",
			}).Clicked() {
				h.ShowWelcome()
			}
		})
	})
}

// tabBar 构建服务器页的页签栏：详情 / 管理面板。
// 点击只改页签状态、原地换内容，不推路由——页签切换不该有整页过场动画。
func tabBar(c *ui.Context, h Host, id, tab string) {
	index := 0
	if tab == serverstate.TabPanels {
		index = 1
	}
	if ui.Tabs(c, &index, "详情", "管理面板").Label("服务器页签").Changed() {
		if index == 1 {
			h.ServerController().SetTab(id, serverstate.TabPanels)
		} else {
			h.ServerController().SetTab(id, serverstate.TabDetail)
		}
	}
}

// header 构建标题行：名称、「测试连接」「在终端中打开」与 ⋯ 溢出菜单
// （删除服务器收进 ⋯，悬浮提示里带后果说明）。
func header(c *ui.Context, h Host, d *serverstate.Draft, creating bool) {
	title := "新建服务器"
	if !creating {
		title = "服务器"
	}
	ctl := h.ServerController()
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, title).FontSize(21).Bold().Grow(1)
		if !creating {
			stats := h.LibraryStats()
			headerChip(c, fmt.Sprintf("%d 台", stats.Servers), true)
			headerChip(c, fmt.Sprintf("%d 台在线", stats.Online), false)
			headerChip(c, "SSH 会话复用", false)
			headerChip(c, "rsync", false)
		}
		if creating {
			return
		}
		if h.LibraryIconButton(c, plugIcon, serverstate.ActionTest, "测试连接",
			"测试与这台服务器的 SSH 连接").Clicked() {
			ctl.TestConnection(d.ForID)
		}
		if h.LibraryIconButton(c, terminalIcon, serverstate.ActionTerminal, "在终端中打开",
			"为这台服务器打开系统终端").Clicked() {
			ctl.OpenTerminal(d.ForID)
		}
		h.LibraryOverflowMenu(c, "更多服务器操作", "更多服务器操作："+ctl.RemoveHint(d.ForID), func(m *ui.Menu) {
			if m.Item("删除服务器").Shortcut(h.MenuShortcut(serverstate.ActionRemove)).Chosen() {
				ctl.AskRemove(d.ForID)
			}
		})
	})
}

// headerChip 构建服务器库页头的胶囊徽标。
//
// 参数：
//   - c：绘制上下文；
//   - text：徽标文字；
//   - accent：是否使用强调色。
func headerChip(c *ui.Context, text string, accent bool) {
	fg := design.GraphiteText2()
	bg := design.GraphiteRaised()
	border := design.GraphiteLine()
	if accent {
		fg = design.GraphiteAccent()
		bg = design.GraphiteAccentSoft()
		border = design.GraphiteAccentLine()
	}
	ui.Row(c).Height(design.ChipHeight).Shrink(0).Radius(design.RadiusFull).
		Background(bg).Border(1, border).Padding(0, design.SpaceSM).
		AlignItems(ui.Center).Gap(design.SpaceXS).Children(func() {
		ui.Box(c).Width(5).Height(5).Radius(design.RadiusFull).Background(fg)
		ui.Text(c, text).FontSize(design.FontChip).TextColor(fg).SingleLine()
	})
}

// actions 构建常驻底部的动作条：右侧未保存指示与保存 / 取消；
// 顶部细分线铺满窗宽，把它与限宽居中的滚动内容分隔开。删除服务器已收进页头 ⋯，
// 底栏不再放破坏性按钮。只有存在未保存改动（或正在新建）时才出现「未保存指示 + 保存」
// 这一簇：干净状态下不占位、不暗示「还有东西没保存」，取消入口始终保留。
func actions(c *ui.Context, h Host, d *serverstate.Draft, creating bool) {
	t := c.Theme()
	ctl := h.ServerController()
	dirty := creating || ctl.DraftDirty(d)
	ui.Row(c).FillWidth().Padding(12, 28).Gap(8).AlignItems(ui.Center).Shrink(0).
		BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Background(t.Surface).Children(func() {
		ui.Spacer(c)
		if dirty {
			if !creating {
				ui.Text(c, "● 有未保存的更改").FontSize(12).TextColor(t.Danger).Shrink(0)
			}
			if h.LibraryPrimaryIconButton(c, saveIcon, serverstate.ActionSave, "保存",
				"保存这台服务器的配置").Key("server-save").Clicked() {
				ctl.Save(d)
			}
		}
		if h.LibraryIconButton(c, closeIcon, "", "取消", "放弃修改并返回服务器列表").
			Key("server-cancel").Clicked() {
			ctl.Cancel(creating)
		}
	})
}

// LibraryStats 汇总服务器库顶部的四个指标。
type LibraryStats struct {
	Servers int           // 服务器总数
	Online  int           // 最近一次连接测试通过的台数
	Deploys int           // 本月部署次数
	Average time.Duration // 本月部署的平均耗时
}

// assetHead 构建资产头：图标方块、服务器名、连接目标与状态胶囊。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - d：编辑草稿（新建态不显示）。
func assetHead(c *ui.Context, h Host, d *serverstate.Draft) {
	srv, ok := h.ServerByID(d.ForID)
	if !ok {
		return
	}
	t := c.Theme()
	ui.Row(c).FillWidth().Height(38).AlignItems(ui.Center).Gap(design.SpaceMD).Children(func() {
		box := ui.Box(c).Size(38, 38).Radius(design.RadiusMD).Shrink(0).Clip().Center()
		box.Draw(func(p *ui.Painter, r ui.Rect) {
			p.FillGradient(r, ui.LinearGradient{
				Angle: 135,
				From:  design.GraphiteAccent().Alpha(.30),
				To:    design.GraphiteAccent().Alpha(.08),
			}, design.RadiusMD)
			p.Stroke(ui.Rect{X: r.X + 0.5, Y: r.Y + 0.5, W: r.W - 1, H: r.H - 1}, design.GraphiteAccentLine(), 1, design.RadiusMD)
		})
		box.Children(func() {
			ui.Icon(c, folderOpenIcon).FontSize(18).TextColor(design.GraphiteAccent())
		})
		ui.Column(c).Gap(2).MinWidth(0).Grow(1).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(design.SpaceSM).Children(func() {
				ui.Text(c, srv.Name).FontSize(design.FontHeading).FontWeight(600).
					TextColor(design.GraphiteText()).SingleLine()
				statusChip(c, t, serverstate.ServerStatusName(srv.Status))
			})
			ui.Row(c).AlignItems(ui.Center).Gap(design.SpaceSM).Children(func() {
				if target := serverstate.TargetText(srv); target != "" {
					ui.Text(c, target).Font("monospace").
						FontSize(design.FontMicro).TextColor(design.GraphiteText3())
				}
				if srv.Dir != "" {
					ui.Text(c, "目录 "+srv.Dir).Font("monospace").
						FontSize(design.FontMicro).TextColor(design.GraphiteText3())
				}
			})
		})
	})
}

// statusChip 构建服务器状态胶囊。
//
// 参数：
//   - c：绘制上下文；
//   - t：主题；
//   - label：状态显示名。
func statusChip(c *ui.Context, t *ui.Theme, label string) {
	color := design.GraphiteSuccess()
	if label != "运行中" {
		color = design.GraphiteWarning()
	}
	ui.Row(c).Height(20).Shrink(0).Radius(design.RadiusFull).AlignItems(ui.Center).
		Gap(design.SpaceXS).Padding(0, design.SpaceSM).
		Background(design.GraphiteAccentSoft()).Border(1, design.GraphiteAccentLine()).
		Children(func() {
			ui.Box(c).Size(5, 5).Radius(design.RadiusFull).Background(color)
			ui.Text(c, label).FontSize(design.FontMicro).TextColor(color)
		})
}

// accessBlock 构建「管理入口」只读区块：面板链接、SSH 目标与健康检查命令。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - d：服务器编辑会话。
func accessBlock(c *ui.Context, h Host, d *serverstate.Draft) {
	srv, ok := h.ServerByID(d.ForID)
	if !ok {
		return
	}
	ui.Column(c).FillWidth().Background(design.GraphitePanel()).
		Border(1, c.Theme().Border).Radius(design.RadiusLG).Children(func() {
		widget.PanelHead(c, "管理入口", "本机打开或复制", nil)
		ui.Column(c).FillWidth().Gap(2).Padding(design.SpaceSM, design.PanelPadX,
			design.PanelPadY, design.PanelPadX).Children(func() {
			for _, item := range srv.Panels {
				item := item
				open := item.URL != ""
				accessRow(c, h, "folder-open", item.Label, item.URL, open, func() {
					h.LibraryOpenURL(item.URL)
				})
			}
			target := serverstate.TargetText(srv)
			accessRow(c, h, "terminal", "SSH 终端", target, true, func() {
				c.WriteClipboard(target)
				h.NotifySuccess("已复制 SSH 目标：" + target)
			})
			dir := strings.TrimSpace(srv.Dir)
			if dir == "" {
				dir = "未设置远端目录"
			}
			accessRow(c, h, "folder", "远端目录", dir, true, func() {
				c.WriteClipboard(dir)
				h.NotifySuccess("已复制远端目录：" + dir)
			})
		})
	})
}

// accessRow 构建管理入口的一行：图标 + 名称 + 等宽值。
//
// 参数：
//   - c：绘制上下文；
//   - iconName：行首图标名；
//   - label：入口名称；
//   - value：等宽展示的地址或命令。
func accessRow(c *ui.Context, h Host, iconName, label, value string, actionable bool, run func()) {
	row := ui.ButtonBase(c).Label("打开"+label).FillWidth().Height(30).
		Gap(design.SpaceSM).AlignItems(ui.Center).Padding(0, design.SpaceSM)
	row.Draw(func(p *ui.Painter, r ui.Rect) {
		if row.Hovered() && actionable {
			p.Fill(r, design.GraphiteRaised(), design.RadiusSM)
		}
	})
	row.Children(func() {
		ui.Icon(c, icon.Must(iconName)).FontSize(13).TextColor(design.GraphiteText3()).
			Shrink(0)
		ui.Text(c, label).FontSize(12).TextColor(design.GraphiteText2()).
			Width(96).Shrink(0)
		ui.Text(c, value).Font("monospace").FontSize(11).
			TextColor(design.GraphiteText3()).SingleLine().Grow(1)
		if actionable {
			ui.Text(c, "↗").FontSize(11).TextColor(design.GraphiteDisabled())
		}
	})
	if actionable && row.Clicked() && run != nil {
		run()
	}
}

// recentDeploysBlock 构建「最近部署」只读区块：最多三条记录，带状态点与时间。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - d：服务器编辑会话。
func recentDeploysBlock(c *ui.Context, h Host, d *serverstate.Draft) {
	records := h.ServerRecentDeploys(d.ForID)
	ui.Column(c).FillWidth().Background(design.GraphitePanel()).
		Border(1, c.Theme().Border).Radius(design.RadiusLG).Children(func() {
		widget.PanelHead(c, "最近部署", "保留最近 20 条", nil)
		ui.Column(c).FillWidth().Gap(2).Padding(design.SpaceSM, design.PanelPadX,
			design.PanelPadY, design.PanelPadX).Children(func() {
			if len(records) == 0 {
				ui.Text(c, "还没有部署记录，部署一次就会保留在这里").
					FontSize(11).TextColor(design.GraphiteText3()).
					Padding(design.SpaceXS, 0)
				return
			}
			for _, rec := range records {
				color := design.GraphiteText3()
				state := "进行中"
				switch rec.Status {
				case domain.DeployStatusSucceeded:
					color = design.GraphiteSuccess()
					state = "成功"
				case domain.DeployStatusFailed:
					color = design.GraphiteDanger()
					state = "失败"
				}
				rec := rec
				ui.Row(c).FillWidth().Height(28).Gap(design.SpaceSM).
					AlignItems(ui.Center).Padding(0, design.SpaceXS).Children(func() {
					ui.Box(c).Size(5, 5).Radius(3).Background(color)
					ui.Text(c, rec.Release).Font("monospace").FontSize(11).
						TextColor(design.GraphiteText2()).SingleLine().Grow(1)
					ui.Text(c, state).FontSize(11).TextColor(color)
					ui.Text(c, rec.StartedAt.Format("01-02 15:04")).
						Font("monospace").FontSize(10).
						TextColor(design.GraphiteText3())
				})
			}
		})
	})
}

// statsGrid 构建顶部四张指标卡：服务器、在线、本月部署与平均耗时。
func statsGrid(c *ui.Context, st LibraryStats) {
	t := c.Theme()
	ui.Row(c).FillWidth().Gap(design.SpaceMD).Children(func() {
		statCard(c, t, "服务器", fmt.Sprintf("%d", st.Servers), "台")
		statCard(c, t, "在线", fmt.Sprintf("%d / %d", st.Online, st.Servers), "台连接正常")
		statCard(c, t, "本月部署", fmt.Sprintf("%d", st.Deploys), "次")
		avg := "—"
		if st.Average > 0 {
			avg = runview.ElapsedText(st.Average)
		}
		statCard(c, t, "平均耗时", avg, "本月部署")
	})
}

// statCard 构建一张指标卡：标签、主值与副标题。
func statCard(c *ui.Context, t *ui.Theme, label, value, sub string) {
	widget.Panel(ui.Column(c).Grow(1).Padding(design.PanelPadY, design.PanelPadX), t).
		Children(func() {
			ui.Text(c, label).FontSize(design.FontMicro).TextColor(design.GraphiteText3())
			ui.Text(c, value).Font("monospace").FontSize(design.FontDisplay).
				FontWeight(600).TextColor(t.Text)
			ui.Text(c, sub).FontSize(design.FontMicro).TextColor(design.GraphiteText3())
		})
}

// sideCards 构建服务器详情的右栏：连接健康、关联项目与备注。
func sideCards(c *ui.Context, h Host, d *serverstate.Draft) {
	t := c.Theme()
	ctl := h.ServerController()
	test := ctl.TestOf(d.ForID)
	health := "未知"
	color := design.GraphiteText3()
	latency, checked := "—", "—"
	if test != nil {
		if test.Running {
			health, color = "测试中", design.GraphiteAccent()
		} else if test.Err == "" {
			health, color = "正常", design.GraphiteSuccess()
		} else {
			health, color = "连接失败", design.GraphiteDanger()
		}
		latency = runview.ElapsedText(test.Elapsed)
		if !test.At.IsZero() {
			checked = test.At.Local().Format("15:04:05")
		}
	}
	widget.Panel(ui.Column(c).FillWidth().Padding(design.PanelPadY, design.PanelPadX), t).
		Children(func() {
			ui.Row(c).Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "连接健康").FontSize(design.PanelTitleFont).FontWeight(600).
					TextColor(t.Text).Grow(1)
				ui.Text(c, health).FontSize(design.FontMicro).TextColor(color)
			})
			kv(c, "SSH 延迟", latency)
			kv(c, "最近测试", checked)
		})
	refs := ctl.Referring(d.ForID)
	widget.Panel(ui.Column(c).FillWidth().Padding(design.PanelPadY, design.PanelPadX), t).
		Children(func() {
			ui.Text(c, "关联项目").FontSize(design.PanelTitleFont).FontWeight(600).
				TextColor(t.Text)
			if len(refs) == 0 {
				ui.Text(c, "还没有项目引用这台服务器").FontSize(design.FontMicro).
					TextColor(design.GraphiteText3())
				return
			}
			ui.Row(c).Wrap().Gap(design.SpaceXS).Children(func() {
				for _, p := range refs {
					ui.Text(c, p.Name).FontSize(design.FontMicro).
						TextColor(design.GraphiteText2()).Padding(2, 8).
						Radius(design.RadiusSM).Background(design.GraphiteRaised()).
						Border(1, t.Border)
				}
			})
		})
	widget.Panel(ui.Column(c).FillWidth().Padding(design.PanelPadY, design.PanelPadX), t).
		Children(func() {
			ui.Text(c, "备注").FontSize(design.PanelTitleFont).FontWeight(600).
				TextColor(t.Text)
			ui.Text(c, "Markdown，自动保存").FontSize(design.FontMicro).
				TextColor(design.GraphiteText3())
			ui.TextArea(c, &d.Notes).Label("服务器备注").Height(140).
				FontSize(design.FontSmall).FillWidth()
		})
}

// kv 构建右栏的一行：标签与等宽值。
func kv(c *ui.Context, label, value string) {
	ui.Row(c).FillWidth().Gap(design.SpaceSM).Children(func() {
		ui.Text(c, label).FontSize(design.FontMicro).TextColor(design.GraphiteText3()).Grow(1)
		ui.Text(c, value).Font("monospace").FontSize(design.FontMicro).
			TextColor(design.GraphiteText2())
	})
}
