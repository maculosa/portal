// 文件：tokens.go
// 功能：定义界面视觉基础令牌（字号、行高、间距、圆角、阴影、动效时长与行高）。
//       所有页面只引用这里的语义常量，避免字面量散落导致改版时全仓搜索。
// 作者：Portal
// 日期：2026-11-05

package design

import "time"

// 字号阶梯（9 档）。FontMicro 仅用于徽标内文字与极密表格；
// 次要信息不得小于 FontCaption，正文默认 FontBody。
const (
	FontMicro   float32 = 9  // 极小的徽标文字
	FontCaption float32 = 11 // 元信息、副标题、快捷键提示
	FontSmall   float32 = 12 // 正文小号、表单值、列表副行
	FontBody    float32 = 13 // 正文默认、列表主行、按钮
	FontTitle   float32 = 15 // 页标题、选中项主标题
	FontHeading float32 = 17 // 区块大标题
	FontDisplay float32 = 20 // 概览页项目名
	FontHero    float32 = 24 // 欢迎页字标
	FontBanner  float32 = 32 // 引导页首屏字标
)

// 行高倍数（5 档）：按字号 × 倍数得到行盒高度。
const (
	LineTight   float32 = 1.20 // 标题
	LineSnug    float32 = 1.35 // 紧凑列表
	LineNormal  float32 = 1.45 // 正文默认
	LineRelaxed float32 = 1.60 // 长文
	LineLoose   float32 = 1.80 // 引导页说明
)

// 间距网格（4 基准，8 档）。只允许使用这些值，禁止 3/5/7/9 等非网格值。
const (
	SpaceXXS float32 = 2  // 图标与文字间隙
	SpaceXS  float32 = 4  // 紧凑内边距
	SpaceSM  float32 = 8  // 列表行内边距、控件间距
	SpaceMD  float32 = 12 // 卡片紧凑内边距、工具栏内边距
	SpaceLG  float32 = 16 // 卡片标准内边距
	SpaceXL  float32 = 20 // 区块间距
	Space2XL float32 = 24 // 页面左右外边距
	Space3XL float32 = 32 // 页面大外边距
)

// 圆角档位（6 档 + 胶囊）。数值对齐 Graphite v2 原型 :root 的 --radius-*。
const (
	RadiusXS   float32 = 4   // tag、徽标、行内 code（RadiusSM 的语义别名）
	RadiusSM   float32 = 4   // tag、徽标、行内 code
	RadiusMD   float32 = 6   // 输入框、小按钮
	RadiusLG   float32 = 8   // 按钮、列表项、控件
	RadiusXL   float32 = 12  // 卡片、面板、弹层
	Radius2XL  float32 = 18  // 结构面板：图标栏、侧栏、内容区
	RadiusFull float32 = 999 // chip、状态点、头像
)

// 阴影层级（3 档）：静态卡片不加阴影，只有浮层才用 ShadowFloat / ShadowModal。
const (
	ShadowLiftY      float32 = 2
	ShadowLiftBlur   float32 = 8
	ShadowLiftAlpha  float32 = 0.06
	ShadowFloatY     float32 = 6
	ShadowFloatBlur  float32 = 20
	ShadowFloatAlpha float32 = 0.18
	ShadowModalY     float32 = 12
	ShadowModalBlur  float32 = 32
	ShadowModalAlpha float32 = 0.24
)

// 动效时长（4 档）。桌面工具追求切换零等待，超过 200ms 的动画一律不用。
const (
	DurFast  = 120 * time.Millisecond  // 悬停高亮、消失
	DurBase  = 160 * time.Millisecond  // 面板出现、列表展开
	DurSlow  = 200 * time.Millisecond  // 模态出现、Toast 进出
	DurToast = 2400 * time.Millisecond // 成功提示自动消失
)

// 行高与关键区块高度（5 档）。
const (
	RowCompact     float32 = 28 // 紧凑列表、表格表头
	RowDefault     float32 = 32 // 内容区列表、表格行
	RowComfortable float32 = 36 // 侧栏项目 / 账号行
	RowLoose       float32 = 40 // 侧栏服务器行
	RowToolbar     float32 = 44 // 页内工具栏、动作条
)

// IconInline 是按钮内图标尺寸：与 FontBody 视觉平衡，纯图标按钮与「图标 + 文字」按钮共用。
const IconInline float32 = 14

// 焦点环规格：宽度 2 DIP。偏移量由框架的 Painter.FocusRing 固定为 3 DIP，
// 这里保留常量供未来自绘时使用，避免调用点再写字面量。
const (
	FocusRingWidth  float32 = 2
	FocusRingOffset float32 = 1
)
