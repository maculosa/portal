// 文件：internal/ui/shell/qa_anchor_test.go
// 功能：QA 独立补充测试：手动滚动 spy 一致性、滚轮 glide、快速连续点击重定向、窄屏横向居中不影响纵向偏移与不可滚动场景。
// 作者：Portal
// 日期：2026-12-28

package shell

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/projsettingsstate"
)

// qaAnchorHarness 在包裹视图中捕获 Handle.Bounds 未裁剪的分块间距（内容坐标差，不随滚动或裁剪改变），
// 从而对任意当前 Scroll.Y 精确计算纯函数期望高亮下标。
type qaAnchorHarness struct {
	app    *App
	deltas [5]float32
}

func newQaAnchorHarness(t *testing.T, w, h int) (*qaAnchorHarness, *App, *projsettingsstate.Controller, *ui.Tester) {
	t.Helper()
	app, pid := tallProjectFixture(t)
	app.router.Push(projectRoute(pid, tabNames[projectSettingsTabIndex]))
	hn := &qaAnchorHarness{app: app}
	tt := ui.NewTester(func(c *ui.Context) {
		st := app.ProjSettingsController()
		r0 := st.AnchorHandle(0).Bounds(c)
		for i := 0; i < 5; i++ {
			ri := st.AnchorHandle(i).Bounds(c)
			if r0.W > 0 && ri.W > 0 {
				hn.deltas[i] = ri.Y - r0.Y
			}
		}
		app.View(c)
	}, w, h)
	return hn, app, app.ProjSettingsController(), tt
}

// expectedAtY 按当前 Scroll.Y 计算真实位置对应的活跃分块下标。
func (hn *qaAnchorHarness) expectedAtY(st *projsettingsstate.Controller) int {
	tops := make([]float32, 5)
	for i := range tops {
		tops[i] = projsettingsstate.AnchorInset - st.Scroll.Y + hn.deltas[i]
	}
	return projsettingsstate.ComputeActiveSection(
		tops, st.Scroll.Y, st.Scroll.MaxY, projsettingsstate.SpyAnchorY, projsettingsstate.SpyEdgeEps)
}

// TestQaReproManualScrollSpyLag 常驻回归测试（原 P1 复现用例）：
// 触控板单次手动滚动停止后（不做任何手动 tt.Frame() 或后续输入），高亮必须立即落在当前位置对应的分块。
func TestQaReproManualScrollSpyLag(t *testing.T) {
	hn, _, st, tt := newQaAnchorHarness(t, 1280, 860)
	sx, sy := anchorContentScrollPoint(t, tt)

	tt.Scroll(sx, sy, 0, 860) // 单次触控板式精确滚动，随后手指停下不再滚动
	if st.Scroll.Y < 800 {
		t.Fatalf("前置条件：Scroll.Y 应已到 ~860，实际 %.2f", st.Scroll.Y)
	}
	wantIdx := hn.expectedAtY(st)
	wantID := projsettingsstate.Sections()[wantIdx].ID
	if wantID != projsettingsstate.SectionTasks {
		t.Fatalf("测试几何预期 Y≈860 落点为任务分组，实际计算为 %q（检查 fixture 是否变动）", wantID)
	}
	if st.Section != wantID {
		t.Fatalf("滚动停在 Y=%.2f 时高亮应立即为 %q，实际为 %q（不应依赖额外 tt.Frame）",
			st.Scroll.Y, wantID, st.Section)
	}
}

// TestQaAnchorTouchpadScrollSpyConvergesWithFrame 验证手动滚动后经视图正常重绘帧 spy 计算结果与位置一致。
func TestQaAnchorTouchpadScrollSpyConvergesWithFrame(t *testing.T) {
	hn, _, st, tt := newQaAnchorHarness(t, 1280, 860)
	sx, sy := anchorContentScrollPoint(t, tt)

	prevIdx := 0
	for _, dy := range []float32{200, 200, 300, 400} {
		tt.Scroll(sx, sy, 0, dy)
		tt.Frame()
		wantIdx := hn.expectedAtY(st)
		if wantIdx < prevIdx {
			t.Fatalf("单调向下滚动高亮不得回退：prev=%d want=%d Y=%.2f", prevIdx, wantIdx, st.Scroll.Y)
		}
		if st.Section != projsettingsstate.Sections()[wantIdx].ID {
			t.Fatalf("重绘帧后高亮应与位置一致：Y=%.2f Section=%q wantIdx=%d", st.Scroll.Y, st.Section, wantIdx)
		}
		if st.PendingAnchor() != "" {
			t.Fatalf("手动滚动不得产生 pendingAnchor：%q", st.PendingAnchor())
		}
		prevIdx = wantIdx
	}
}

// TestQaAnchorMouseWheelGlideDrivesSpy 验证鼠标滚轮（非 Precise，带 150ms 滚轮 glide）滚动后随 Advance 推进 spy 更新且与最终位置一致。
func TestQaAnchorMouseWheelGlideDrivesSpy(t *testing.T) {
	hn, _, st, tt := newQaAnchorHarness(t, 1280, 860)
	sx, sy := anchorContentScrollPoint(t, tt)

	tt.Wheel(sx, sy, 0, 900)
	for i := 0; i < 12; i++ {
		tt.Advance(40 * time.Millisecond)
	}
	tt.Frame()
	wantIdx := hn.expectedAtY(st)
	wantID := projsettingsstate.Sections()[wantIdx].ID
	if st.Scroll.Y < 400 || st.Section != wantID {
		t.Fatalf("鼠标滚轮滚动后 spy 应与最终位置一致：Y=%.2f Section=%q want=%q", st.Scroll.Y, st.Section, wantID)
	}
	if st.Scroll.Scrolling() {
		t.Fatal("滚轮 glide 结束后不应残留 ScrollTo glide")
	}
}

// TestQaAnchorRapidClickRetargetsGlide 验证连续快速点击不同导航项：最后一次点击接管 glide，
// 最终收敛到最后点击的目标分块锚点且无残留 pendingAnchor。
func TestQaAnchorRapidClickRetargetsGlide(t *testing.T) {
	app, pid := tallProjectFixture(t)
	tt := openProjSettings(t, app, pid, 1280, 860)
	st := app.ProjSettingsController()
	r0Init, _ := tt.Find("设置分块：基本信息")

	if err := tt.Click("设置分类：文档排除"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(60 * time.Millisecond)
	if !st.Scroll.Scrolling() {
		t.Fatalf("点击文档排除后 60ms 应在 glide 途中：Y=%.2f", st.Scroll.Y)
	}
	if err := tt.Click("设置分类：基本信息"); err != nil {
		t.Fatal(err)
	}
	if st.Section != projsettingsstate.SectionBasic {
		t.Fatalf("第二次点击应立即改高亮为基本信息：Section=%q", st.Section)
	}
	tt.Advance(50 * time.Millisecond)
	if !st.Scroll.Scrolling() {
		t.Fatalf("第二次跳转应在 glide 途中：Y=%.2f", st.Scroll.Y)
	}
	if err := tt.Click("设置分类：任务分组"); err != nil {
		t.Fatal(err)
	}
	if st.Section != projsettingsstate.SectionTasks {
		t.Fatalf("第三次点击应立即高亮任务分组：%q", st.Section)
	}
	settleSettingsScroll(tt, st)

	if st.PendingAnchor() != "" || st.Scroll.Scrolling() {
		t.Fatalf("连续点击结束后不得残留 pending 或 glide：pending=%q scrolling=%v",
			st.PendingAnchor(), st.Scroll.Scrolling())
	}
	tasksRect, ok := tt.Find("设置分块：任务分组")
	if !ok {
		t.Fatal("缺少任务分组分块")
	}
	// 任务分组块顶应停在初始块 0 顶部附近（即视口顶 + AnchorInset），而非文档排除或基本信息位置。
	if abs32(tasksRect.Y-r0Init.Y) > 2 {
		t.Fatalf("最后点击的任务分区块顶应停在锚点留白处：tasksY=%.2f initialBasicY=%.2f Section=%q",
			tasksRect.Y, r0Init.Y, st.Section)
	}
	if st.Section != projsettingsstate.SectionTasks {
		t.Fatalf("最终高亮应保持任务分组：%q", st.Section)
	}
}

// TestQaAnchorSpyThresholdBoundaryNoOscillation 验证块顶相对锚线上下 ±1 DIP 处重复重绘高亮稳定不抖动。
func TestQaAnchorSpyThresholdBoundaryNoOscillation(t *testing.T) {
	for delta, want := range map[float32]int{-1: 0, 0: 1, 1: 1} {
		tops := []float32{-580, projsettingsstate.SpyAnchorY - delta, 300, 700, 1100}
		got := projsettingsstate.ComputeActiveSection(tops, 600, 1600,
			projsettingsstate.SpyAnchorY, projsettingsstate.SpyEdgeEps)
		if got != want {
			t.Fatalf("块顶=anchorY-(%.0f) 时应为 %d，实际 %d", delta, want, got)
		}
	}

	app, pid := tallProjectFixture(t)
	tt := openProjSettings(t, app, pid, 1280, 860)
	st := app.ProjSettingsController()
	jumpToSettingsSection(t, tt, st, projsettingsstate.SectionTasks, "任务分组")

	tasksR, _ := tt.Find("设置分块：任务分组")
	r0, _ := tt.Find("设置分块：基本信息")
	// 第 2 块当前内容顶坐标 = AnchorInset + (tasksR.Y - r0.Y)。
	tasksContentTop := projsettingsstate.AnchorInset + (tasksR.Y - r0.Y)
	// 使块 1 相对视口顶部恰好落在 SpyAnchorY 的滚动偏移。
	baseY := tasksContentTop - projsettingsstate.SpyAnchorY

	for _, off := range []float32{-1, 1, -1, 1} {
		st.Scroll.Y = baseY + off
		tt.Frame()
		firstSection := st.Section
		tt.Frame()
		tt.Frame()
		if st.Section != firstSection || st.PendingAnchor() != "" {
			t.Fatalf("固定偏移处连续重绘高亮不应抖动：off=%.0f first=%q then=%q", off, firstSection, st.Section)
		}
	}
}

// TestQaAnchorCompactChipRevealDoesNotShiftVerticalY 验证窄屏 chip 触发 ScrollIntoView 横向居中时，
// 纵向内容偏移严格等于手动滚动偏移，且多次 Frame 后不漂移。
func TestQaAnchorCompactChipRevealDoesNotShiftVerticalY(t *testing.T) {
	app, pid := tallProjectFixture(t)
	tt := openProjSettings(t, app, pid, 1280, 860)
	st := app.ProjSettingsController()

	tt.SetSize(960, 860)
	tt.Frame()
	tt.Frame()
	assertNavSetUnique(t, tt)

	chip0, _ := tt.Find("设置分类：基本信息")
	chip1, _ := tt.Find("设置分类：任务分组")
	if abs32(chip0.Y-chip1.Y) > 2 || chip1.X <= chip0.X {
		t.Fatalf("960 窗口应进入横向紧凑 chip 导航：chip0=%+v chip1=%+v", chip0, chip1)
	}

	sx, sy := anchorContentScrollPoint(t, tt)
	yBefore := st.Scroll.Y
	dy := float32(560)
	expectedY := min(yBefore+dy, st.Scroll.MaxY)
	tt.Scroll(sx, sy, 0, dy)
	yAfter := st.Scroll.Y
	if abs32(yAfter-expectedY) > 0.5 {
		t.Fatalf("手动纵向滚动量应精确生效、不被 chip ScrollIntoView 改变：got=%.2f want=%.2f", yAfter, expectedY)
	}
	for i := 0; i < 5; i++ {
		tt.Frame()
		tt.Advance(40 * time.Millisecond)
	}
	if abs32(st.Scroll.Y-yAfter) > 0.5 {
		t.Fatalf("chip 横向居中后连续帧纵向偏移不得漂移：before=%.2f after=%.2f", yAfter, st.Scroll.Y)
	}

	for i := 0; i < 10 && st.Scroll.Y < st.Scroll.MaxY-1; i++ {
		tt.Scroll(sx, sy, 0, 2000)
	}
	tt.Frame()
	if st.Section != projsettingsstate.SectionDocs || abs32(st.Scroll.Y-st.Scroll.MaxY) > 1 {
		t.Fatalf("窄屏手动滚到底（含 1 帧重绘收敛）应高亮文档排除并停在 MaxY：Section=%q Y=%.2f MaxY=%.2f",
			st.Section, st.Scroll.Y, st.Scroll.MaxY)
	}
}

// TestQaAnchorNonScrollableContentBehavior 验证内容总高度不足一屏（MaxY≈0）时 spy 与点击锚点行为稳定不报错。
func TestQaAnchorNonScrollableContentBehavior(t *testing.T) {
	app, pid := tallProjectFixture(t)
	tt := openProjSettings(t, app, pid, 1280, 12000)
	st := app.ProjSettingsController()
	if st.Scroll.MaxY > 1 {
		t.Fatalf("12000 DIP 窗口下应不可滚动或 MaxY 极小：MaxY=%.2f", st.Scroll.MaxY)
	}
	sx, sy := anchorContentScrollPoint(t, tt)
	tt.Scroll(sx, sy, 0, 500)
	tt.Frame()
	if st.Scroll.Y != 0 || st.Section != projsettingsstate.SectionBasic {
		t.Fatalf("不可滚动时手动滚动后应保持 Y=0 与高亮首块：Y=%.2f Section=%q", st.Scroll.Y, st.Section)
	}
	if err := tt.Click("设置分类：文档排除"); err != nil {
		t.Fatal(err)
	}
	settleSettingsScroll(tt, st)
	// 不可滚动时块 0 顶在 AnchorInset，锚线处无后续块越过，期望活跃下标恒为 0。
	expected := 0
	if st.PendingAnchor() != "" || st.Scroll.Scrolling() ||
		st.Section != projsettingsstate.Sections()[expected].ID {
		t.Fatalf("不可滚动时点击锚点应快速收敛到 spy 一致状态：Section=%q expectedIdx=%d Y=%.2f",
			st.Section, expected, st.Scroll.Y)
	}
}
