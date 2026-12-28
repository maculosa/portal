// 文件：internal/ui/projsettingsstate/anchor_test.go
// 功能：锚点偏移与 ComputeActiveSection 边界纯函数、点击/spy 路径分离、pending 重试与项目切换单测。
// 作者：Portal
// 日期：2026-12-28

package projsettingsstate

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
)

func TestAnchorTargetOffset(t *testing.T) {
	cases := []struct {
		name              string
		contentTop, inset float32
		want              float32
	}{
		{"负起点夹紧到0", -100, 20, 0},
		{"小于留白夹紧到0", 12, 20, 0},
		{"等于留白为0", 20, 20, 0},
		{"正常偏移", 520, 20, 500},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := AnchorTargetOffset(tc.contentTop, tc.inset); got != tc.want {
				t.Fatalf("AnchorTargetOffset(%v, %v) = %v，期望 %v", tc.contentTop, tc.inset, got, tc.want)
			}
		})
	}
}

func TestComputeActiveSectionBoundaries(t *testing.T) {
	const anchorY, eps = SpyAnchorY, SpyEdgeEps // 24, 2
	cases := []struct {
		name          string
		tops          []float32
		scrollY, maxY float32
		want          int
	}{
		{"空列表返回-1", nil, 0, 0, -1},
		{"首块在顶部", []float32{20, 300, 600}, 0, 1000, 0},
		{"滚动小于负值也回首项", []float32{20, 300, 600}, -5, 1000, 0},
		{"接近顶部在容差内", []float32{18, 280, 580}, eps, 1000, 0},
		{"恰好越过顶部容差走锚线", []float32{16, 290, 590}, eps + 0.5, 1000, 0},
		{"第二块精确落在锚线", []float32{-500, anchorY, 400, 700}, 520, 1500, 1},
		{"第三块精确落在锚线", []float32{-1200, -600, anchorY, 260, 560}, 1220, 2000, 2},
		{"块间缝隙取上方最近块", []float32{-300, -40, 260, 560, 860}, 360, 1200, 1},
		{"全部大于锚线兜底首项", []float32{60, 360, 660}, 50, 1000, 0},
		{"滚到底末块很矮仍选末项", []float32{-1500, -1100, -700, -300, 40}, 1500, 1500, 4},
		{"接近底部容差内选末项", []float32{-1500, -1100, -700, -300, 40}, 1500 - eps + 0.5, 1500, 4},
		{"未达底部末块未过线选上一块", []float32{-1500, -1100, -700, -300, 40}, 1490, 1500, 3},
		{"不可滚动maxY为0首块在顶", []float32{20, 300, 600}, 0, 0, 0},
		{"不可滚动走tops规则", []float32{-5, -30, 200}, 3, 0, 1},
		{"不可滚动但全部大于锚线取0", []float32{50, 300, 600}, 3, 0, 0},
		{"单块列表任意位置为0", []float32{20}, 0, 0, 0},
		{"单块列表滚到底仍为0", []float32{-80}, 100, 100, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ComputeActiveSection(tc.tops, tc.scrollY, tc.maxY, anchorY, eps); got != tc.want {
				t.Fatalf("ComputeActiveSection(%v, %v, %v) = %d，期望 %d",
					tc.tops, tc.scrollY, tc.maxY, got, tc.want)
			}
		})
	}
}

func TestComputeActiveSectionMonotonicSweep(t *testing.T) {
	// 模拟 5 块高度不等（末块仅 60 DIP 高）从顶部滚到底再滚回顶部，高亮下标必须单调无回跳。
	contentTops := []float32{20, 420, 860, 1240, 1520}
	const maxY = 1380
	lastDown := 0
	for y := float32(0); y <= maxY; y += 7 {
		tops := make([]float32, len(contentTops))
		for i, ct := range contentTops {
			tops[i] = ct - y
		}
		got := ComputeActiveSection(tops, y, maxY, SpyAnchorY, SpyEdgeEps)
		if got < lastDown || got < 0 || got >= len(contentTops) {
			t.Fatalf("向下滚动 y=%.0f 高亮回跳：got=%d last=%d", y, got, lastDown)
		}
		lastDown = got
	}
	if lastDown != 4 {
		t.Fatalf("滚到底应高亮末项，实际 %d", lastDown)
	}
	prevUp := lastDown
	for y := float32(maxY); y >= 0; y -= 7 {
		tops := make([]float32, len(contentTops))
		for i, ct := range contentTops {
			tops[i] = ct - y
		}
		got := ComputeActiveSection(tops, y, maxY, SpyAnchorY, SpyEdgeEps)
		if got > prevUp || got < 0 {
			t.Fatalf("向上滚动 y=%.0f 高亮非单调：got=%d prev=%d", y, got, prevUp)
		}
		prevUp = got
	}
	if prevUp != 0 {
		t.Fatalf("回到顶部应高亮首项，实际 %d", prevUp)
	}
}

func TestSelectSectionClickVersusSpyPaths(t *testing.T) {
	p := domain.Project{ID: "p1", Name: "项目一", Tasks: []domain.Task{{ID: "t1", Name: "构建"}}}
	c := NewController()
	c.EnsureProject(p)
	c.Basic.Name = "未保存名称"
	c.BasicErr = "名称错误"
	c.NewGroupTask = "未提交分组"
	c.GroupErrTask = "分组错误"
	c.DocRuleDraft = "docs/draft"
	c.DocRuleErr = "排除错误"
	c.OpenRename(GroupKindTask, "旧组")

	c.SelectSection("bogus")
	if c.Section != SectionBasic || c.PendingAnchor() != "" {
		t.Fatal("非法导航点击应完全忽略")
	}

	c.SelectSection(SectionDocs)
	if c.Section != SectionDocs || c.PendingAnchor() != SectionDocs {
		t.Fatalf("点击应立即改高亮并登记 pending：%q %q", c.Section, c.PendingAnchor())
	}
	if c.Basic.Name != "未保存名称" || c.BasicErr != "名称错误" ||
		c.NewGroupTask != "未提交分组" || c.GroupErrTask != "分组错误" ||
		c.DocRuleDraft != "docs/draft" || c.DocRuleErr != "排除错误" || !c.RenameOpen {
		t.Fatalf("点击导航不得清空草稿、错误或打断重命名弹层：%+v", c)
	}

	// spy 更新只改高亮，不动 pending、草稿或弹层。
	c.SyncActiveSection(SectionServers)
	if c.Section != SectionServers || c.PendingAnchor() != SectionDocs || c.DocRuleDraft != "docs/draft" {
		t.Fatalf("SyncActiveSection 越界修改了状态：Section=%q pending=%q", c.Section, c.PendingAnchor())
	}
	c.SyncActiveSection("invalid")
	if c.Section != SectionServers {
		t.Fatal("非法 spy 高亮应忽略")
	}

	// 同项目 EnsureProject 不重置高亮、pending 与滚动位置。
	c.Scroll.Y = 320
	c.EnsureProject(p)
	if c.Section != SectionServers || c.PendingAnchor() != SectionDocs || c.Scroll.Y != 320 {
		t.Fatalf("同项目 EnsureProject 不应重置视图状态：%+v", c)
	}

	// 切到另一个项目：高亮、pending、滚动偏移、草稿与弹层全部重置。
	c.Scroll.X = 12
	c.EnsureProject(domain.Project{ID: "p2", Name: "项目二"})
	if c.Section != SectionBasic || c.PendingAnchor() != "" || c.Scroll.X != 0 || c.Scroll.Y != 0 {
		t.Fatalf("切项目应重置高亮、pending 与滚动位置：Section=%q pending=%q X=%v Y=%v",
			c.Section, c.PendingAnchor(), c.Scroll.X, c.Scroll.Y)
	}
	if c.Basic.Name != "项目二" || c.DocRuleDraft != "" || c.NewGroupTask != "" || c.RenameOpen {
		t.Fatalf("切项目应重建草稿并关闭弹层：%+v", c)
	}

	// 重复点击当前已高亮项仍会登记 pending（支持再次滚回锚点）。
	c.SyncActiveSection(SectionTasks)
	c.pendingAnchor = ""
	c.SelectSection(SectionTasks)
	if c.PendingAnchor() != SectionTasks {
		t.Fatal("重复点击已高亮项应重新登记锚点请求")
	}
}

func TestUpdateAnchorScrollRetriesAndSpy(t *testing.T) {
	viewport := ui.Rect{X: 300, Y: 120, W: 800, H: 600}
	rects := []ui.Rect{
		{X: 300, Y: 140, W: 760, H: 380},
		{X: 300, Y: 552, W: 760, H: 320},
		{X: 300, Y: 904, W: 760, H: 280},
		{X: 300, Y: 1216, W: 760, H: 280},
		{X: 300, Y: 1528, W: 760, H: 220},
	}

	t.Run("首帧无效几何不跑spy也不崩溃", func(t *testing.T) {
		c := NewController()
		c.EnsureProject(domain.Project{ID: "p1"})
		c.UpdateAnchorScroll(nil, ui.Rect{})
		if c.Section != SectionBasic || c.PendingAnchor() != "" {
			t.Fatal("无几何时不应改动高亮或 pending")
		}
	})

	t.Run("pending在无效几何时按上限重试后放弃", func(t *testing.T) {
		c := NewController()
		c.EnsureProject(domain.Project{ID: "p1"})
		c.SelectSection(SectionDocs)
		for frame := 1; frame <= MaxAnchorRetries; frame++ {
			c.UpdateAnchorScroll(nil, ui.Rect{})
			if c.PendingAnchor() != SectionDocs {
				t.Fatalf("第 %d 帧不应提前丢弃 pending", frame)
			}
			if c.Section != SectionDocs {
				t.Fatalf("等待几何期间应保持点击高亮，第 %d 帧变成 %q", frame, c.Section)
			}
		}
		// 超过重试上限且几何仍无效：放弃 pending、不发起 ScrollTo。
		c.UpdateAnchorScroll(nil, ui.Rect{})
		if c.PendingAnchor() != "" || c.anchorTries != 0 || c.Scroll.Scrolling() {
			t.Fatalf("超过重试上限应清理 pending 且不发起 ScrollTo：%q", c.PendingAnchor())
		}
	})

	t.Run("目标下标非法的pending重试耗尽后放弃并走spy", func(t *testing.T) {
		c := NewController()
		c.EnsureProject(domain.Project{ID: "p1"})
		c.pendingAnchor = "ghost-section"
		for i := 0; i < MaxAnchorRetries; i++ {
			c.UpdateAnchorScroll(rects, viewport)
			if c.PendingAnchor() != "ghost-section" || c.Scroll.Scrolling() {
				t.Fatal("非法 pending 目标在重试期内不应触发 ScrollTo")
			}
		}
		c.UpdateAnchorScroll(rects, viewport)
		if c.PendingAnchor() != "" || c.Scroll.Scrolling() || c.Section != SectionBasic {
			t.Fatalf("非法 pending 放弃后应落入正常 spy：pending=%q Section=%q", c.PendingAnchor(), c.Section)
		}
	})

	t.Run("有效几何时发起平滑跳转并跳过本帧spy", func(t *testing.T) {
		c := NewController()
		c.EnsureProject(domain.Project{ID: "p1"})
		// rects 是布局于 lastBuildScrollY=0 的上一帧矩形（relTop 即 contentTop：20/412/784/...）。
		c.Scroll.Y = 100
		c.Scroll.MaxY = 2000
		c.SelectSection(SectionServers)
		c.UpdateAnchorScroll(rects, viewport)
		if c.PendingAnchor() != "" || !c.Scroll.Scrolling() {
			t.Fatalf("有效几何应发起 glide 并清空 pending：pending=%q scrolling=%v",
				c.PendingAnchor(), c.Scroll.Scrolling())
		}
		// contentTop(servers) = 904-120+0 = 784，targetY = 784-20 = 764（与当前已变的 Y=100 无关）。
		if c.holdTargetY != 764 {
			t.Fatalf("pending 目标应按内容空间计算 targetY=764，实际 holdTargetY=%.2f", c.holdTargetY)
		}
		if c.Section != SectionServers {
			t.Fatalf("发起 glide 当帧不得被旧 rects 的 spy 改走高亮：%q", c.Section)
		}
		c.UpdateAnchorScroll(rects, viewport)
		if c.Section != SectionServers {
			t.Fatal("glide 期间 spy 不应覆盖点击高亮")
		}
	})

	t.Run("手动滚动时spy同步高亮且不清草稿不登记pending", func(t *testing.T) {
		c := NewController()
		c.EnsureProject(domain.Project{ID: "p1"})
		c.DocRuleDraft = "keep-me"
		c.Scroll.MaxY = 1660
		contentTops := []float32{20, 412, 764, 1076, 1388}
		rectsAt := func(buildY float32) []ui.Rect {
			out := make([]ui.Rect, 5)
			for i := range out {
				out[i] = ui.Rect{X: 300, Y: viewport.Y + contentTops[i] - buildY, W: 760, H: 250}
			}
			return out
		}
		// rects 是 buildY=0 的提交矩形，Scroll.Y 已被触控板立即改为 784（布局尚未跑）。
		c.lastBuildScrollY = 0
		c.Scroll.Y = 784 // contentTops-784 = {-764,-372,-20,292,604} -> servers 在锚线内 -> index 2
		c.UpdateAnchorScroll(rectsAt(0), viewport)
		if c.Section != SectionServers || c.PendingAnchor() != "" || c.DocRuleDraft != "keep-me" {
			t.Fatalf("spy 应只把高亮改为 servers：Section=%q pending=%q draft=%q",
				c.Section, c.PendingAnchor(), c.DocRuleDraft)
		}
		// 模拟真实 Page 构建结束记录偏移 784，下一帧 rects 来自 Y=784 布局而当前 Y 已回 0。
		c.EndAnchorFrame()
		if c.lastBuildScrollY != 784 {
			t.Fatalf("EndAnchorFrame 应记录构建偏移 784：%.2f", c.lastBuildScrollY)
		}
		committedAt784 := rectsAt(784)
		c.Scroll.Y = 0
		c.UpdateAnchorScroll(committedAt784, viewport)
		if c.Section != SectionBasic {
			t.Fatalf("回到顶部应高亮基本信息：%q", c.Section)
		}
		// 底部边界（lastBuildScrollY=0 的 rects 配当前已滚到 MaxY-1 的 Y，底部规则立即生效）。
		c.Scroll.MaxY = 1660
		c.lastBuildScrollY = 0
		c.Scroll.Y = c.Scroll.MaxY - 1
		c.UpdateAnchorScroll(rectsAt(0), viewport)
		if c.Section != SectionDocs {
			t.Fatalf("滚到底末块未达锚线也应高亮末项：%q", c.Section)
		}
		// 矩形无效或长度不符时 spy 跳过。
		c.Section = SectionTasks
		c.UpdateAnchorScroll(rectsAt(0)[:3], viewport)
		badRects := rectsAt(0)
		badRects[0].W = 0
		c.UpdateAnchorScroll(badRects, viewport)
		if c.Section != SectionTasks {
			t.Fatal("无效分块矩形不应触发 spy 改高亮")
		}
	})
}

func TestAnchorContentSpaceStaleBoundsAndClickHold(t *testing.T) {
	viewport := ui.Rect{X: 300, Y: 120, W: 800, H: 600}
	contentTops := []float32{20, 412, 764, 1076, 1388}
	rectsAt := func(buildY float32) []ui.Rect {
		out := make([]ui.Rect, 5)
		for i := range out {
			out[i] = ui.Rect{X: 300, Y: viewport.Y + contentTops[i] - buildY, W: 760, H: 250}
		}
		return out
	}

	t.Run("上一帧矩形配当前已变ScrollY时spy与pending均按内容空间计算", func(t *testing.T) {
		c := NewController()
		c.EnsureProject(domain.Project{ID: "p1"})
		c.Scroll.MaxY = 2000
		c.Scroll.Y = 300
		c.EndAnchorFrame() // 记录上一帧构建偏移 300，对应 rectsAt(300)
		lastRects := rectsAt(300)

		// 触控板立即改 Y=700 但布局未跑（rects 仍是 300 时的位置）：spy 当帧即应判到 tasks。
		c.Scroll.Y = 700
		c.UpdateAnchorScroll(lastRects, viewport)
		// contentTops - 700 = {-680, -288, 64, 376, 688}，越过 tasks 未越过 servers(64>24) -> tasks。
		if c.Section != SectionTasks {
			t.Fatalf("单次滚动后未重排时 spy 应立即按 Y=700 算出 tasks：%q", c.Section)
		}

		// pending 跳转同样用内容空间而非当前 Y + 旧 relTop：选 servers（contentTop=764 -> targetY=744）。
		c.Scroll.Y = 150 // 模拟与 lastBuildScrollY=300 又不同的当前偏移
		c.SelectSection(SectionServers)
		c.UpdateAnchorScroll(lastRects, viewport)
		if c.holdTargetY != 744 {
			t.Fatalf("pending targetY 应为 contentTop(764)-inset(20)=744，实际 holdTargetY=%.2f", c.holdTargetY)
		}
	})

	t.Run("EndAnchorFrame夹紧与切项目归零", func(t *testing.T) {
		c := NewController()
		c.EnsureProject(domain.Project{ID: "p1"})
		c.Scroll.MaxY = 500
		c.Scroll.Y = 620
		c.EndAnchorFrame()
		if c.lastBuildScrollY != 500 {
			t.Fatalf("超过 MaxY 时应夹紧到 500：%.2f", c.lastBuildScrollY)
		}
		c.Scroll.MaxY = 0
		c.Scroll.Y = 40
		c.EndAnchorFrame()
		if c.lastBuildScrollY != 40 {
			t.Fatalf("MaxY 未测到(0)时不应把合法 Y 夹为 0：%.2f", c.lastBuildScrollY)
		}
		c.Scroll.Y = -10
		c.EndAnchorFrame()
		if c.lastBuildScrollY != 0 {
			t.Fatalf("负 Y 应夹到 0：%.2f", c.lastBuildScrollY)
		}
		c.lastBuildScrollY = 300
		c.clickHold = true
		c.holdTargetY = 300
		c.Scroll.Y = 300
		c.EnsureProject(domain.Project{ID: "p2"})
		if c.lastBuildScrollY != 0 || c.clickHold || c.holdTargetY != 0 || c.Scroll.Y != 0 {
			t.Fatal("切项目应归零 lastBuildScrollY、clickHold、holdTargetY 与 Scroll.Y")
		}
	})

	t.Run("clickHold保持到手动滚离落点与不可滚动规则", func(t *testing.T) {
		c := NewController()
		c.EnsureProject(domain.Project{ID: "p1"})
		c.Scroll.MaxY = 2000
		c.lastBuildScrollY = 0
		// 手动指定保持状态（不经 ScrollTo，保证 Scrolling 为 false 直接测落地分支）。
		c.Section = SectionServers
		c.clickHold = true
		c.holdTargetY = 764
		c.Scroll.Y = 764.5 // 距落点 <= SpyEdgeEps(2)
		c.UpdateAnchorScroll(rectsAt(0), viewport)
		if c.Section != SectionServers || !c.clickHold {
			t.Fatalf("停在点击落点附近应保持点击高亮 servers：Section=%q hold=%v", c.Section, c.clickHold)
		}
		// 用户手动滚离落点到 Y=1150：contentTops - 1150 中 accounts(-74<=24) 为最大满足块 -> spy 改高亮 accounts。
		c.Scroll.Y = 1150
		c.UpdateAnchorScroll(rectsAt(0), viewport)
		if c.clickHold || c.Section != SectionAccounts {
			t.Fatalf("手动滚离落点后应释放 clickHold 并走 spy(accounts)：hold=%v Section=%q", c.clickHold, c.Section)
		}
		// 不可滚动（MaxY<=SpyEdgeEps）时不做点击保持，交回 spy（初始块在锚线处高亮 basic）。
		c.Scroll.MaxY = 0
		c.Scroll.Y = 0
		c.Section = SectionDocs
		c.clickHold = true
		c.holdTargetY = 0
		c.UpdateAnchorScroll(rectsAt(0), viewport)
		if c.clickHold || c.Section != SectionBasic {
			t.Fatalf("不可滚动时不应保持点击锁定，应走 spy 得 basic：hold=%v Section=%q", c.clickHold, c.Section)
		}
	})
}

func TestAnchorHandleAndChipReveal(t *testing.T) {
	c := NewController()
	if c.LayoutHandle() == nil {
		t.Fatal("LayoutHandle 不应返回 nil")
	}
	if c.AnchorHandle(-1) != nil || c.AnchorHandle(5) != nil {
		t.Fatal("越界 AnchorHandle 应返回 nil")
	}
	for i := 0; i < len(Sections()); i++ {
		if c.AnchorHandle(i) == nil {
			t.Fatalf("第 %d 个 AnchorHandle 不应为 nil", i)
		}
	}
	if !c.TakeCompactChipReveal(SectionTasks) || c.TakeCompactChipReveal(SectionTasks) {
		t.Fatal("同一高亮 chip 只应请求一次横向居中")
	}
	if !c.TakeCompactChipReveal(SectionDocs) {
		t.Fatal("切换到新的高亮 chip 应再次允许横向居中")
	}
}
