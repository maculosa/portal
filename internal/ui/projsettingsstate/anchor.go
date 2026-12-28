// 文件：internal/ui/projsettingsstate/anchor.go
// 功能：项目设置连续分块锚点滚动与滚动联动高亮（scroll-spy）的纯函数、阈值常量与控制器方法。
// 作者：Portal
// 日期：2026-12-28

package projsettingsstate

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
)

// 锚点滚动与 spy 判定参数（单位均为 DIP）。
const (
	// AnchorInset 是分块跳转后块顶相对滚动视口顶部的留白，与内容列上内边距 SpaceXL 一致。
	AnchorInset float32 = design.SpaceXL
	// SpyAnchorY 是 scroll-spy 判定当前阅读块的锚线高度（相对视口顶部）：
	// 比 AnchorInset 多 4 DIP 余量，块顶落在留白附近即视为到达该块，避免浮点残差抖回上一块。
	SpyAnchorY float32 = AnchorInset + 4
	// SpyEdgeEps 是顶部与底部边界判定容差（DIP），吸收弹簧动画收尾的亚像素误差。
	SpyEdgeEps float32 = 2
	// MaxAnchorRetries 是待执行锚点因首帧几何未测量而最多保留的帧数，防止异常情况下无限挂起。
	MaxAnchorRetries = 5
)

// AnchorTargetOffset 计算把分块顶部对齐到锚点留白位置所需的纵向滚动偏移。
//
// 参数：
//   - contentTop：分块顶部相对滚动内容起点的距离（DIP）；
//   - inset：期望保留的顶部留白（DIP）。
//
// 返回：max(0, contentTop - inset)，保证非负；ScrollTo 内部还会再夹紧到 [0, MaxY]。
func AnchorTargetOffset(contentTop, inset float32) float32 {
	return max(0, contentTop-inset)
}

// ComputeActiveSection 根据各分块相对滚动视口顶部的纵坐标计算应高亮的分块下标。
// 规则单调且无抖动，不依赖块高度相等：
//   - 空列表返回 -1（调用方忽略）；
//   - 顶部边界：scrollY <= edgeEps 恒返回 0；
//   - 底部边界：maxY > edgeEps 且 scrollY >= maxY - edgeEps 恒返回末项（末块高度不足一屏也能高亮）；
//   - 中间正常或不可滚动（maxY <= edgeEps）：返回满足 tops[i] <= anchorY 的最大下标，全部大于 anchorY 时返回 0。
//
// 本纯函数只做给定位置的 spy 计算；点击导航的「落地后保持点击高亮直到手动滚离」由控制器 clickHold 逻辑处理。
// 手动滚动滚到底（含从未点击直接滚到底）按上述底部规则返回末项。
//
// 参数：
//   - tops：各分块顶部相对滚动视口顶部的纵坐标（按分块顺序传入）；
//   - scrollY：当前纵向滚动偏移；
//   - maxY：最大纵向滚动偏移；
//   - anchorY：spy 锚线位置（相对视口顶部）；
//   - edgeEps：顶/底边界容差。
//
// 返回：应高亮的分块下标（0..len(tops)-1），空列表时为 -1。
func ComputeActiveSection(tops []float32, scrollY, maxY, anchorY, edgeEps float32) int {
	n := len(tops)
	if n == 0 {
		return -1
	}
	if scrollY <= edgeEps {
		return 0
	}
	if maxY > edgeEps && scrollY >= maxY-edgeEps {
		return n - 1
	}
	active := 0
	for i, top := range tops {
		if top <= anchorY {
			active = i
		}
	}
	return active
}

// AnchorHandle 返回第 i 个分块外层容器的跨帧句柄（供视图 Bind 与读取上一帧 Bounds）。
//
// 参数：
//   - i：分块下标（0..len(Sections())-1）。
//
// 返回：句柄指针；下标越界返回 nil。
func (c *Controller) AnchorHandle(i int) *ui.Handle {
	if i < 0 || i >= len(c.anchorHandles) {
		return nil
	}
	return &c.anchorHandles[i]
}

// LayoutHandle 返回页面根容器的跨帧句柄（供视图 Bind 并读取不随导航形态变化的内容区宽度）。
//
// 返回：根容器句柄指针。
func (c *Controller) LayoutHandle() *ui.Handle {
	return &c.layoutHandle
}

// PendingAnchor 返回当前待执行的锚点分块 ID（无待执行请求时为空串）。
//
// 返回：待跳转的分块 ID 或空串。
func (c *Controller) PendingAnchor() string {
	return c.pendingAnchor
}

// SyncActiveSection 滚动监听（scroll-spy）专用的高亮同步入口：只更新高亮分块 ID。
// 绝不写入 pendingAnchor、不调用 ScrollTo、不清除任何输入草稿或错误提示。
//
// 参数：
//   - id：要设为高亮的分块 ID；非法值忽略。
func (c *Controller) SyncActiveSection(id string) {
	if ValidSection(id) {
		c.Section = id
	}
}

// EndAnchorFrame 在 Page 末尾（ui.Scroll 已构建并 TrackScroll adopt 之后、本帧 layout 之前）记录滚动偏移。
// 下一帧 Page 开头读到的 Handle.Bounds 正是布局了该偏移的那一帧提交矩形，据此可换算内容空间坐标。
//
// MaxY 尚未测到（首帧为 0）时不对 Y 做上限夹紧，避免把合法偏移误压为 0；下帧实测 MaxY 后正常夹紧。
func (c *Controller) EndAnchorFrame() {
	y := max(0, c.Scroll.Y)
	if c.Scroll.MaxY > 0 {
		y = min(y, c.Scroll.MaxY)
	}
	c.lastBuildScrollY = y
}

// UpdateAnchorScroll 在 Page 构建导航与 ui.Scroll 之前调用，处理待执行锚点跳转并执行 scroll-spy。
// Handle.Bounds 属于布局了 lastBuildScrollY 的上一帧提交矩形，先把它们换算到内容空间：
//
//	contentTop[i] = (rects[i].Y - viewport.Y) + lastBuildScrollY
//
// 再按当前 c.Scroll.Y 计算 topsNow[i] = contentTop[i] - c.Scroll.Y。这样即使触控板单次滚动已立即改写
// Scroll.Y 而本帧布局尚未执行，topsNow 与 scrollY 仍严格同一时刻、同一坐标系，无需额外 Frame 即准确。
//
// 点击跳转的 clickHold 保持规则：glide 途中或仍停在点击落点（容差 SpyEdgeEps）内保持点击高亮；
// 用户手动滚离落点（或手动打断 glide 使其偏离落点）后释放 clickHold 并立即走正常 spy。
// 内容不可滚动（MaxY <= SpyEdgeEps）时不做保持，直接按当前位置 spy。
//
// 参数：
//   - rects：按 Sections() 顺序排列的 5 个分块上一帧提交矩形（无效矩形 W/H 为 0）；
//   - viewport：纵向滚动视口上一帧提交矩形。
func (c *Controller) UpdateAnchorScroll(rects []ui.Rect, viewport ui.Rect) {
	viewportReady := viewport.W > 0 && viewport.H > 0
	if c.pendingAnchor != "" {
		idx := sectionIndexOf(c.pendingAnchor)
		ready := idx >= 0 && viewportReady && len(rects) > idx &&
			rects[idx].W > 0 && rects[idx].H > 0
		if ready {
			contentTop := (rects[idx].Y - viewport.Y) + c.lastBuildScrollY
			targetY := AnchorTargetOffset(contentTop, AnchorInset)
			holdY := max(0, targetY)
			if c.Scroll.MaxY > 0 {
				holdY = min(holdY, c.Scroll.MaxY)
			}
			c.holdTargetY = holdY
			c.Scroll.ScrollTo(0, targetY, ui.Smooth)
			c.pendingAnchor = ""
			c.anchorTries = 0
			// 本帧跳过 spy：分块 Bounds 仍是跳转前的位置，不能把刚点击的高亮改回去。
			return
		}
		c.anchorTries++
		if c.anchorTries <= MaxAnchorRetries {
			return
		}
		c.pendingAnchor = ""
		c.anchorTries = 0
		c.clickHold = false // 未能解析目标几何而放弃跳转时不再保持点击锁定，交回正常 spy。
	}
	if c.Scroll.Scrolling() {
		return
	}
	if c.clickHold {
		if c.Scroll.MaxY > SpyEdgeEps && absF32(c.Scroll.Y-c.holdTargetY) <= SpyEdgeEps {
			return
		}
		c.clickHold = false
	}
	if !viewportReady || len(rects) != len(Sections()) {
		return
	}
	tops := make([]float32, len(rects))
	for i, r := range rects {
		if r.W <= 0 || r.H <= 0 {
			return
		}
		contentTop := (r.Y - viewport.Y) + c.lastBuildScrollY
		tops[i] = contentTop - c.Scroll.Y
	}
	active := ComputeActiveSection(tops, c.Scroll.Y, c.Scroll.MaxY, SpyAnchorY, SpyEdgeEps)
	if active >= 0 && active < len(Sections()) {
		c.SyncActiveSection(Sections()[active].ID)
	}
}

// absF32 返回 float32 绝对值。
func absF32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// TakeCompactChipReveal 判断窄屏当前高亮 chip 是否需要在本次激活变化时做一次横向居中。
// 每个高亮项只触发一次，避免每帧 ScrollIntoView 妨碍用户手动横向滚动导航条。
//
// 参数：
//   - id：当前高亮的分块 ID。
//
// 返回：本次应执行横向居中返回 true；同一高亮项已请求过返回 false。
func (c *Controller) TakeCompactChipReveal(id string) bool {
	if c.chipRevealID == id {
		return false
	}
	c.chipRevealID = id
	return true
}

// sectionIndexOf 返回分块 ID 在 Sections() 中的下标；非法 ID 返回 -1。
func sectionIndexOf(id string) int {
	for i, sec := range Sections() {
		if sec.ID == id {
			return i
		}
	}
	return -1
}
