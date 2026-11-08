// 文件：tokens.go
// 功能：定义界面视觉基础令牌（字号、行高、间距、圆角、阴影、动效时长与行高）。
//       所有页面只引用这里的语义常量，避免字面量散落导致改版时全仓搜索。
// 作者：Portal
// 日期：2026-11-05

package shell

import "time"

// 字号阶梯（9 档）。fontMicro 仅用于徽标内文字与极密表格；
// 次要信息不得小于 fontCaption，正文默认 fontBody。
const (
	fontMicro   float32 = 9  // 极小的徽标文字
	fontCaption float32 = 11 // 元信息、副标题、快捷键提示
	fontSmall   float32 = 12 // 正文小号、表单值、列表副行
	fontBody    float32 = 13 // 正文默认、列表主行、按钮
	fontTitle   float32 = 15 // 页标题、选中项主标题
	fontHeading float32 = 17 // 区块大标题
	fontDisplay float32 = 20 // 概览页项目名
	fontHero    float32 = 24 // 欢迎页字标
	fontBanner  float32 = 32 // 引导页首屏字标
)

// 行高倍数（5 档）：按字号 × 倍数得到行盒高度。
const (
	lineTight   float32 = 1.20 // 标题
	lineSnug    float32 = 1.35 // 紧凑列表
	lineNormal  float32 = 1.45 // 正文默认
	lineRelaxed float32 = 1.60 // 长文
	lineLoose   float32 = 1.80 // 引导页说明
)

// 间距网格（4 基准，8 档）。只允许使用这些值，禁止 3/5/7/9 等非网格值。
const (
	spaceXXS float32 = 2  // 图标与文字间隙
	spaceXS  float32 = 4  // 紧凑内边距
	spaceSM  float32 = 8  // 列表行内边距、控件间距
	spaceMD  float32 = 12 // 卡片紧凑内边距、工具栏内边距
	spaceLG  float32 = 16 // 卡片标准内边距
	spaceXL  float32 = 20 // 区块间距
	space2XL float32 = 24 // 页面左右外边距
	space3XL float32 = 32 // 页面大外边距
)

// 圆角档位（5 档 + 胶囊）。
const (
	radiusSM   float32 = 4   // tag、徽标、行内 code
	radiusMD   float32 = 6   // 输入框、小按钮
	radiusLG   float32 = 8   // 按钮、列表项、控件
	radiusXL   float32 = 12  // 卡片、面板、弹层
	radius2XL  float32 = 20  // 结构面板：图标栏、侧栏、内容区
	radiusFull float32 = 999 // chip、状态点、头像
)

// 阴影层级（3 档）：静态卡片不加阴影，只有浮层才用 shadowFloat / shadowModal。
const (
	shadowLiftY      float32 = 2
	shadowLiftBlur   float32 = 8
	shadowLiftAlpha  float32 = 0.06
	shadowFloatY     float32 = 6
	shadowFloatBlur  float32 = 20
	shadowFloatAlpha float32 = 0.18
	shadowModalY     float32 = 12
	shadowModalBlur  float32 = 32
	shadowModalAlpha float32 = 0.24
)

// 动效时长（4 档）。桌面工具追求切换零等待，超过 200ms 的动画一律不用。
const (
	durFast  = 120 * time.Millisecond  // 悬停高亮、消失
	durBase  = 160 * time.Millisecond  // 面板出现、列表展开
	durSlow  = 200 * time.Millisecond  // 模态出现、Toast 进出
	durToast = 2400 * time.Millisecond // 成功提示自动消失
)

// 行高与关键区块高度（5 档）。
const (
	rowCompact     float32 = 28 // 紧凑列表、表格表头
	rowDefault     float32 = 32 // 内容区列表、表格行
	rowComfortable float32 = 36 // 侧栏项目 / 账号行
	rowLoose       float32 = 40 // 侧栏服务器行
	rowToolbar     float32 = 44 // 页内工具栏、动作条
)

// 按钮内图标尺寸：与 fontBody 视觉平衡，纯图标按钮与「图标 + 文字」按钮共用。
const iconInline float32 = 14

// 焦点环规格：宽度 2 DIP。偏移量由框架的 Painter.FocusRing 固定为 3 DIP，
// 这里保留常量供未来自绘时使用，避免调用点再写字面量。
const (
	focusRingWidth  float32 = 2
	focusRingOffset float32 = 1
)
