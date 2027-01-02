// 文件：internal/ui/pages/settings/types.go
// 功能：设置窗口的展示层结构与只读快照类型：分类 / 小节、按钮、应用选择、
//       导出入口、坚果云备份、快捷键行与整窗状态。
//       只描述「长什么样」，不持有会话状态、不读写存储。
// 作者：Portal
// 日期：2026-11-15

package settings

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// Sub 是分类里的一个小节：可选的小标题 + 说明 + 控件。
// 单小节的分类（通用、资产归属）通常不给小标题，避免与分类名重复；
// 需要表达二级层级时（外观 · 基础设置）仍给标题。
// Action 挂在小标题右侧，承载该小节里常驻会碍事的破坏性动作（如删除密码库）。
// Card 为真时标题、说明与控件收进一张同构卡片（外观页专用），其它分类保持原样。
type Sub struct {
	Title  string            // 小节标题；空则不占一行
	Hint   string            // 小节说明
	Card   bool              // 是否收进同构卡片（仅外观页）
	Body   func(*ui.Context) // 小节的控件
	Action func(*ui.Context) // 小标题右侧的动作（可选；卡片形态下渲染在卡头）
}

// Section 是设置窗口里的一个分类：左侧列表项 + 右侧内容（若干小节）。
type Section struct {
	ID    string  // 分类标识（会话态记住选中项）
	Group string  // 左侧列表的分组标题；空表示不归组（如「关于」）
	Label string  // 分类名（左侧列表与右侧标题共用）
	Icon  *ui.SVG // 左侧列表项前的图标（装饰）
	Hint  string  // 右侧标题下的一句说明
	// ContentMax 是右侧内容的最大宽度；0 表示不限制（外观页为 800，其余不限制）。
	ContentMax float32
	// HeaderAction 渲染在分类标题行右侧（外观页的「恢复默认外观」）；为空则不占位。
	HeaderAction func(*ui.Context)
	Action       func(*ui.Context) // 标题右侧的动作（可选，如「全部恢复默认」）
	Subs         []Sub             // 右侧的小节，按顺序排列
}

// SectionBody 构建右侧内容：分类名 + 说明 + 该分类的各小节，
// 底部是该分类的动作（如「全部恢复默认」），与微信设置的底部按钮位置一致。
//
// 参数：
//   - c：绘制上下文；
//   - sec：要渲染的分类；nil 时什么都不画。
func SectionBody(c *ui.Context, sec *Section) {
	if sec == nil {
		return
	}
	// 三级字号拉开层级：分类标题 Display、小节标题 Title、正文与说明 Small；
	// 小节之间的间距明显大于小节内部，扫读时能一眼分出段落。
	content := ui.Column(c).Gap(design.Space2XL)
	if sec.ContentMax > 0 {
		content.MaxWidth(sec.ContentMax)
	}
	content.Children(func() {
		sectionTitle(c, sec)
		for _, sub := range sec.Subs {
			if sub.Card {
				sectionCard(c, sub)
				continue
			}
			ui.Column(c).Gap(design.SpaceMD).Children(func() {
				if sub.Title != "" {
					ui.Row(c).AlignItems(ui.Center).Children(func() {
						ui.Text(c, sub.Title).FontSize(design.FontTitle).Bold()
						ui.Spacer(c)
						if sub.Action != nil {
							sub.Action(c)
						}
					})
				}
				if sub.Hint != "" {
					mutedHint(c, sub.Hint)
				}
				sub.Body(c)
			})
		}
		// 分类动作放在底部（如快捷键页的「全部恢复默认」）。
		if sec.Action != nil {
			sec.Action(c)
		}
	})
}

// sectionTitle 构建分类标题区：标题 + 说明，有 HeaderAction 时把动作放在标题行右侧。
// 没有动作的分类保持原来的单列排版，几何与加入 HeaderAction 之前一致。
//
// 参数：
//   - c：绘制上下文；
//   - sec：要渲染的分类。
func sectionTitle(c *ui.Context, sec *Section) {
	if sec.HeaderAction == nil {
		ui.Column(c).Gap(design.SpaceXS).Children(func() {
			ui.Text(c, sec.Label).FontSize(design.FontDisplay).Bold()
			mutedHint(c, sec.Hint)
		})
		return
	}
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(design.SpaceMD).Children(func() {
		ui.Column(c).Gap(design.SpaceXS).Grow(1).MinWidth(0).Children(func() {
			ui.Text(c, sec.Label).FontSize(design.FontDisplay).Bold()
			mutedHint(c, sec.Hint)
		})
		sec.HeaderAction(c)
	})
}

// sectionCard 构建外观页的同构卡片：卡头（标题 + 可选动作）+ 说明 + 内容。
// 卡片用不透明卡片底 + 1px 描边分层，没有玻璃与阴影，与「通用 · 默认应用」一致。
//
// 参数：
//   - c：绘制上下文；
//   - sub：要渲染的小节（Card 为真）。
func sectionCard(c *ui.Context, sub Sub) {
	t := c.Theme()
	card := ui.Column(c).FillWidth().Gap(design.SpaceMD).Padding(appearanceCardPad)
	card.Children(func() {
		ui.Column(c).Gap(design.SpaceXS).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(design.SpaceSM).Children(func() {
				if sub.Title != "" {
					ui.Text(c, sub.Title).FontSize(design.FontTitle).FontWeight(600).TextColor(t.Text)
				}
				ui.Spacer(c)
				if sub.Action != nil {
					sub.Action(c)
				}
			})
			if sub.Hint != "" {
				mutedHint(c, sub.Hint)
			}
		})
		sub.Body(c)
	})
	widget.Tile(card, t, design.RadiusXL)
}

// mutedHint 构建设置页的灰色说明。与 widget.FieldHint 不同，它随宽度换行，
// 放进 Row 时也只占剩余宽度，窄窗口下不会把行撑出内容区。
//
// 参数：
//   - c：绘制上下文；
//   - text：说明文字。
//
// 返回：文本元素，可继续链式设置。
func mutedHint(c *ui.Context, text string) ui.Element {
	return ui.Text(c, text).FontSize(design.FontSmall).TextColor(c.Theme().TextMuted).MinWidth(0)
}

// TitleBarStrip 在隐藏标题栏的窗口顶部留一条与窗口控件同高的透明窗口条：
// 红绿灯浮在极光背景上，整条都可以拖动窗口。
// 平台不上报标题栏高度（c.TitleBar() 为零）时不占位。
//
// 参数：
//   - c：绘制上下文。
func TitleBarStrip(c *ui.Context) {
	bar := c.TitleBar()
	height := bar.Height
	if height <= 0 {
		return // 平台不上报标题栏高度时不占位
	}
	t := c.Theme()
	ui.Row(c).FillWidth().Height(height).Shrink(0).DragWindow().
		Padding(0, design.SpaceLG).AlignItems(ui.Center).Gap(design.SpaceSM).
		BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
		// 红绿灯由系统绘制在左上角，这里留出让位间距。
		ui.Box(c).Width(70).Height(1).Shrink(0)
		ui.Text(c, "设置").FontSize(design.FontCaption).FontWeight(600).
			TextColor(design.GraphiteText2()).Shrink(0)
		ui.Spacer(c)
		ui.Text(c, "改动即时保存").FontSize(design.FontMicro).
			TextColor(design.GraphiteText3())
		ui.Text(c, "｜").FontSize(design.FontMicro).TextColor(design.GraphiteDisabled())
		ui.Text(c, "Esc 关闭窗口").FontSize(design.FontMicro).
			TextColor(design.GraphiteText3())
	})
}

// Button 描述设置视图上的一个「图标 + 文字」按钮。
type Button struct {
	Icon    *ui.SVG // 左侧图标，必填
	Action  string  // 快捷键动作 ID，空字符串表示没有快捷键
	Text    string  // 可见文字（不含快捷键）
	Label   string  // 无障碍名，空时用 Text
	Meaning string  // 气泡里的含义说明，空时用 Text
	Primary bool    // 是否主色按钮
}

// AppKind 是设置页「默认应用」的两类下拉。
type AppKind string

const (
	AppTerminal AppKind = "terminal" // 终端
	AppEditor   AppKind = "editor"   // 编辑器
)

// AppSetting 是一类应用选择的下拉快照。
type AppSetting struct {
	Kind      AppKind // 应用类别
	Label     string  // 字段标签，如「终端」
	Options   []string
	Value     string // 当前显示值
	Hint      string // 控件下方的说明
	Items     []AppItem
	DefaultID string
	HasHidden bool
}

type AppItem struct {
	ID     string
	Name   string
	Custom bool
}

// ExportRow 是一个导出入口的行快照。
type ExportRow struct {
	RowLabel       string // 行首标签，如「服务器」
	Title          string // 对话框标题与提示里的类别名
	CountUnit      string // 条目数小字里的量词，如「台」
	EmptyMsg       string // 条目数为 0 时的提示
	Total          int    // 当前可导出的条目数
	IncludeSecrets *bool  // 会话级「包含密码」开关；nil 表示该行没有开关
}

// BackupEntry 是云端一条备份的展示快照。
type BackupEntry struct {
	Name     string // 元数据文件名
	Meta     string // 大小与修改时间
	HasVault bool   // 是否含加密密码库
}

// Nutstore 是坚果云小节的只读快照与实时草稿引用。
type Nutstore struct {
	Account         string        // 账号输入框的会话镜像
	PasswordDraft   *string       // 应用密码输入框的实时草稿
	Running         bool          // 备份进行中
	ListLoading     bool          // 正在读取云端列表
	ListLoaded      bool          // 已经点过「查看云端备份」
	Restoring       bool          // 恢复进行中
	List            []BackupEntry // 云端备份列表
	HasPassword     bool          // 钥匙串里已有应用密码
	Ready           bool          // 账号与密码齐备，可以备份
	SecretAvailable bool          // 系统钥匙串是否可用
	AutoBackup      bool          // 是否每天自动备份
	StatusText      string        // 备份状态说明
}

// ShortcutRow 是一行快捷键的展示快照。
type ShortcutRow struct {
	ID          string // 动作 ID
	Label       string // 动作名
	Description string
	Keys        string // 生效键位显示文本，如「⌘R」
	Custom      bool   // 是否有自定义
	Recording   bool   // 是否正在录制
}

// ShortcutGroup 是一个快捷键分组（小节）。
type ShortcutGroup struct {
	Title string        // 分组名
	Rows  []ShortcutRow // 该组的动作行
}

// PresetSwatch 是一个内置背景预设的色块快照：浅色 / 深色各一组渐变两端色。
type PresetSwatch struct {
	ID    string // 预设 ID
	Label string // 显示名
	Light [2]ui.Color
	Dark  [2]ui.Color
}

// BackgroundCrop 是等待用户确定取景范围的图片。
type BackgroundCrop struct {
	ID     int       // 会话编号，用于识别新选中的图片
	Image  ui.Bitmap // 解码后的原图
	Aspect float32   // 背景铺满时主窗口的宽 / 高；0 表示完整显示、不必锁定比例
}

// BackgroundHistoryItem 是一条可回选的背景历史。
type BackgroundHistoryItem struct {
	Background domain.Background // 历史快照
	Label      string            // 展示名：预设名 / 纯色 / 渐变 / 图片
	Preset     design.Preset     // 已解析的预设，仅预设模式使用
	Image      *ui.Bitmap        // 图片模式的缩略图；缺失时为 nil
	Missing    bool              // 图片文件是否已丢失
}

// LLMStatus 是「每日推荐的大模型」小节的只读快照与草稿引用。
type LLMStatus struct {
	Enabled         bool    // 是否启用大模型生成每日推荐
	ProviderLabel   string  // 模型厂商下拉的当前显示名（预设名或「自定义（手动填写）」）
	Endpoint        string  // 大模型服务地址
	Model           string  // 模型名
	KeyDraft        *string // API Key 输入框的实时草稿
	HasKey          bool    // 密码存储里已有 API Key
	SecretAvailable bool    // 密码存储是否可用
	VaultLocked     bool    // 密码库是否处于锁定态
	EndpointValid   bool    // 地址格式是否合法（为空时也视为合法）
}

// BookmarkStatus 是「书签与分享」小节的只读快照。
type BookmarkStatus struct {
	ShareTTL       string // 新建分享的默认有效期草稿（分钟）
	ShareMaxVisits string // 新建分享的默认次数上限草稿（0 表示不限）
	SharePort      string // 本地分享服务的固定端口草稿（0 表示自动）
	LayoutLabel    string // 书签列表展示方式的当前显示名（卡片视图 / 列显示）
	ShareRunning   bool   // 内置分享服务是否正在运行
	ShareAddr      string // 分享服务当前监听的地址；未运行为空
	ShareLinks     int    // 当前有效（未过期、未失效、未用完）的分享链接数
}

// Status 是设置窗口的只读状态快照。
// 列表类字段（应用候选、背景历史、导出、坚果云、快捷键、关于页统计）只在对应分类
// 显示时才填，其余分类下为零值，避免每帧为看不见的分类组装数据。
type Status struct {
	Apps                []AppSetting // 终端与编辑器下拉
	TaskNotifyOn        bool         // 任务结束是否发系统通知
	PanelLinksInBrowser bool
	LinksInBrowser      bool   // 「打开域名」是否交给系统默认浏览器
	AutoFillPassword    bool   // 是否允许「打开并登录」自动填充账号密码
	ThemeLabel          string // 主题下拉的当前显示值
	AccentColor         string
	Background          domain.Background       // 窗口背景设置（已归一化）
	Markdown            domain.MarkdownStyle    // Markdown 预览显示设置（已归一化）
	MarkdownCustom      bool                    // Markdown 预览是否有自定义项
	BackgroundPresets   []PresetSwatch          // 内置预设色块
	BackgroundMissing   bool                    // 图片模式但本地图片缺失
	BackgroundImage     *ui.Bitmap              // 当前背景图片快照（图片模式预览与缩略图用；仅外观分类填写）
	BackgroundHistory   []BackgroundHistoryItem // 最近使用的背景
	BackgroundCrop      *BackgroundCrop         // 等待剪裁的图片；nil 表示没有剪裁会话
	Owners              []string                // 资产归属清单
	ExportRows          []ExportRow             // 三个导出入口
	Nutstore            Nutstore                // 坚果云小节
	ShortcutGroups      []ShortcutGroup         // 快捷键分组
	ShortcutRecording   bool                    // 是否有动作正在录制
	HasCustomShortcuts  bool                    // 是否存在自定义键位
	Version             string                  // 应用版本
	DataPath            string                  // 数据文件路径
	ProjectCount        int                     // 项目数
	ServerCount         int                     // 服务器数
	AccountCount        int                     // 账号数
	UpdateCheckable     bool                    // 是否接入了更新插件
	LLM                 LLMStatus               // 大模型小节
	Bookmark            BookmarkStatus          // 书签与分享小节
}
