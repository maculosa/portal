// 文件：page.go
// 功能：全局服务器库页的展示层结构：常驻顶区（页头、状态徽章、页签栏）、
//       当前页签的滚动内容与常驻底部动作条。
//       只描述「长什么样」并读取传入的草稿，不持有会话状态、不读写存储。
// 作者：Portal
// 日期：2026-11-15

package servers

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/icon"
	"cc.banmao.portal/portal/internal/ui/serverstate"
)

// pageWidth 是明细内容列的限宽（滚动区另有左右 28 内边距）：超过它的窗宽只增加页边距。
// 字段宽度不再用固定像素，改由 widget.FormGrid 的 12 列按比例分配。
const pageWidth float32 = 880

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
	LibraryButton(c *ui.Context, b Button) *ui.Element
	// IconButton 构建纯图标按钮。
	LibraryIconButton(c *ui.Context, ic *ui.SVG, action, label, meaning string) *ui.Element
	// PrimaryIconButton 构建主色纯图标按钮。
	LibraryPrimaryIconButton(c *ui.Context, ic *ui.SVG, action, label, meaning string) *ui.Element
	// OverflowMenu 构建「⋯」溢出菜单按钮。
	LibraryOverflowMenu(c *ui.Context, label, tooltip string, build func(m *ui.Menu))
	// MenuShortcut 返回动作在菜单里展示的快捷键（修饰键 + 按键）。
	MenuShortcut(action string) (ui.Modifiers, ui.Key)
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
	ui.Column(c).Grow(1).MinHeight(0).Children(func() {
		ui.Column(c).FillWidth().Shrink(0).AlignItems(ui.Center).Padding(20, 28, 0).Children(func() {
			ui.Column(c).FillWidth().MaxWidth(pageWidth).Gap(12).Children(func() {
				header(c, h, draft, creating)
				if !creating {
					badges(c, h, draft)
				}
				tabBar(c, h, id, tab)
			})
		})
		ui.Scroll(c).Grow(1).FillWidth().Padding(16, 28, 20).Children(func() {
			ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Column(c).FillWidth().MaxWidth(pageWidth).Gap(20).Children(func() {
					if tab == serverstate.TabPanels {
						panels(c, h, draft)
					} else {
						form(c, h, draft)
						credential(c, h, draft)
						asset(c, h, draft)
						spec(c, h, draft)
						notes(c, h, draft)
					}
				})
			})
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
		title = d.Name
	}
	ctl := h.ServerController()
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, title).FontSize(20).Bold().Grow(1)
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
