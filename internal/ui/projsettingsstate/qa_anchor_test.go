// 文件：internal/ui/projsettingsstate/qa_anchor_test.go
// 功能：QA 独立补充测试：锚点纯函数在锚线 ±1 DIP 细粒度、极大偏移与 pending 生命周期上的边界行为。
// 作者：Portal
// 日期：2026-12-28

package projsettingsstate

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
)

func TestQaAnchorPureThresholdFineSteps(t *testing.T) {
	// 在 0.25 DIP 步长单调向下扫过块 1 与块 2 的锚线临界点，结果只能单调不减且相邻切换。
	contentTops := []float32{20, 300, 620, 900, 1120}
	const maxY = 1100
	last := 0
	switchedAt := -1
	for y := float32(250); y <= 350; y += 0.25 {
		tops := make([]float32, len(contentTops))
		for i, ct := range contentTops {
			tops[i] = ct - y
		}
		got := ComputeActiveSection(tops, y, maxY, SpyAnchorY, SpyEdgeEps)
		if got < last || got > last+1 {
			t.Fatalf("细步长 y=%.2f 高亮跳变：got=%d last=%d", y, got, last)
		}
		if got != last && switchedAt < 0 {
			switchedAt = 1
		}
		last = got
	}
	// 块 1 内容顶为 300，top = 300 - y <= SpyAnchorY(24) 当 y >= 276。
	if last != 1 {
		t.Fatalf("y=350 时块 1 顶应已越过锚线，高亮应为 1，实际 %d", last)
	}

	// 极大偏移越界输入不 panic 且底部规则优先。
	if got := ComputeActiveSection([]float32{-1e9, -5e8, 1e6}, 1e9, 1e9, SpyAnchorY, SpyEdgeEps); got != 2 {
		t.Fatalf("极大底部偏移应选末项：%d", got)
	}
	// maxY 为负（异常值）时不应触发底部分支也不 panic。
	if got := ComputeActiveSection([]float32{20, 400, 800}, 50, -1, SpyAnchorY, SpyEdgeEps); got != 0 {
		t.Fatalf("maxY<0 应按 tops 规则返回 0，实际 %d", got)
	}
}

func TestQaAnchorPendingLifecycleAndChipRevealReset(t *testing.T) {
	c := NewController()
	c.EnsureProject(domain.Project{ID: "p1"})
	vp := ui.Rect{X: 0, Y: 100, W: 600, H: 500}
	rects := make([]ui.Rect, 5)
	for i := range rects {
		rects[i] = ui.Rect{X: 0, Y: 120 + float32(i)*300, W: 560, H: 250}
	}

	// SelectSection 清空 chipRevealID：让下一次紧凑导航激活项可再次居中。
	c.TakeCompactChipReveal(SectionTasks)
	c.SelectSection(SectionServers)
	if c.chipRevealID != "" {
		t.Fatalf("SelectSection 应重置 chipRevealID，实际 %q", c.chipRevealID)
	}

	// pending 期间第一次有效几何时立即发起 ScrollTo 并清零 anchorTries。
	c.anchorTries = 3
	c.UpdateAnchorScroll(rects, vp)
	if c.PendingAnchor() != "" || c.anchorTries != 0 || !c.Scroll.Scrolling() {
		t.Fatalf("有效几何时应一次执行 pending 并复位 anchorTries：pending=%q tries=%d", c.PendingAnchor(), c.anchorTries)
	}

	// 部分矩形无效（第 5 块 W=0）时不执行 pending，也不 panic。
	c.SelectSection(SectionDocs)
	rects[4].W = 0
	c.UpdateAnchorScroll(rects, vp)
	if c.PendingAnchor() != SectionDocs {
		t.Fatal("目标矩形无效时 pending 应保留等待重试")
	}
}
