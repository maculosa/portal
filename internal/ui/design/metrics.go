// 文件：metrics.go
// 功能：定义 Graphite v2 原型里的页面级尺寸令牌（标题字号、页签高度、侧栏与图标栏
//       的条目尺寸）。比 tokens.go 的通用阶梯更贴近原型，专供外壳与页面骨架引用。
// 作者：Portal
// 日期：2026-11-25

package design

// 页面头部与页签（对齐 docs/prototypes/portal-main-graphite.html 的 .page-title / .tabs）。
const (
	FontPageTitle float32 = 21 // 页头项目名字号（.page-title）
	FontEyebrow   float32 = 10 // 页头面包屑 / 分组标签（.eyebrow）
	FontTab       float32 = 13 // 页签文字（.tab）
	FontChip      float32 = 10 // 页头芯片（.chip）

	PageHeadPadTop float32 = 14 // 页头距卡片顶部的距离
	PageHeadPadX   float32 = 24 // 页头左右内边距，与内容区对齐
	TabBarHeight   float32 = 43 // 页签行高度
	TabUnderline   float32 = 2  // 选中页签的强调下划线厚度
	TabGap         float32 = 24 // 页签之间的水平间距
	ChipHeight     float32 = 21 // 页头芯片高度
	PathRowHeight  float32 = 20 // 路径行高度
)

// 侧栏（对齐 .sidebar / .side-head / .side-search / .project）。
const (
	SidebarWidth       float32 = 248 // 侧栏默认宽度
	SidebarPadX        float32 = 12  // 侧栏左右内边距
	SidebarHeadPadTop  float32 = 17  // 标题行上内边距
	SidebarHeadHeight  float32 = 34  // 标题行高度
	SidebarSearchH     float32 = 32  // 搜索框高度
	SidebarGroupHeight float32 = 26  // 分组标题高度
	SidebarGroupFont   float32 = 10  // 分组标题字号
	SidebarRowHeight   float32 = 40  // 项目 / 服务器 / 账号行高度
	SidebarFootHeight  float32 = 36  // 侧栏底部统计行高度
)

// 内容区（对齐 .board / .panel / .fact）。
const (
	ContentPadTop  float32 = 16 // 内容区上内边距
	ContentPadX    float32 = 24 // 内容区左右内边距
	ContentPadBot  float32 = 20 // 内容区下内边距
	CardGap        float32 = 14 // 卡片之间的垂直间距
	ColumnGap      float32 = 16 // 主栏与右栏的间距
	GitDetailWidth         = 330

	SideColumnW    float32 = 340 // 概览 / 服务器库右栏固定宽度
	FactHeight     float32 = 72  // 概览摘要卡高度
	RunPanelHeight float32 = 252 // 运行概览卡固定高度
	PanelPadX      float32 = 16  // 卡片左右内边距
	PanelPadY      float32 = 14  // 卡片上下内边距
	PanelTitleFont float32 = 13.5
	MetaFont       float32 = 10 // 卡片内的小字元信息（.panel-title p 等）
)
