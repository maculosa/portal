// 文件：internal/ui/shell/projsettings_anchor_test.go
// 功能：项目设置页锚点连续分块、平滑滚动与 scroll-spy 高亮、手动接管、跨分块草稿保留与宽窄响应式导航测试。
// 作者：Portal
// 日期：2026-12-28

package shell

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/projsettingsstate"
)

// settingsSectionLabels 与 projsettingsstate.Sections() 一一对应的显示名。
func settingsSectionLabels() [5]string {
	return [5]string{"基本信息", "任务分组", "服务器分组", "账号分组", "文档排除"}
}

// tallProjectFixture 构造一个有足够纵向内容的项目，避免测试中后段非末分块被 MaxY 夹紧到底。
func tallProjectFixture(t *testing.T) (*App, string) {
	t.Helper()
	app, s := testApp(t, config{confirm: func(_, _ string) bool { return true }})
	p, err := s.Add(mkProject(t, "anchor-src"), "锚点项目")
	if err != nil {
		t.Fatal(err)
	}
	s.Update(p.ID, func(p *domain.Project) {
		for i := 0; i < 8; i++ {
			name := fmt.Sprintf("分组%02d", i)
			p.TaskGroups = append(p.TaskGroups, name)
		}
		p.Tasks = []domain.Task{
			{ID: "ta1", Name: "构建任务", Command: "make build", Group: "分组00"},
			{ID: "ta2", Name: "发布任务", Command: "make deploy", Group: "分组01"},
		}
	})
	return app, p.ID
}

// countAccessName 统计无障碍树里指定 Name 出现的次数（验证宽窄切换只渲染一套 5 个导航按钮）。
func countAccessName(tt *ui.Tester, name string) int {
	n := 0
	for _, a := range tt.AccessAll() {
		if a.Name == name {
			n++
		}
	}
	return n
}

// assertNavSetUnique 断言 5 个「设置分类：...」导航按钮都恰好存在一次。
func assertNavSetUnique(t *testing.T, tt *ui.Tester) {
	t.Helper()
	for _, label := range settingsSectionLabels() {
		if n := countAccessName(tt, "设置分类："+label); n != 1 {
			t.Fatalf("导航按钮「设置分类：%s」应恰好出现 1 次，实际 %d 次", label, n)
		}
	}
}

// anchorContentScrollPoint 返回内容滚动视口内一个落在内边距、不压输入框/下拉框的触控板滚动坐标。
func anchorContentScrollPoint(t *testing.T, tt *ui.Tester) (float32, float32) {
	t.Helper()
	r, ok := tt.Find("设置分块：基本信息")
	if !ok {
		t.Fatal("应找到基本信息分块")
	}
	// 分块左侧留有 Space2XL(24) 内边距，取分块左边线外 10 DIP 处避免命中表单控件。
	return r.X - 10, 320
}

func TestSettingsAnchorContinuousBlocksAndWideNav(t *testing.T) {
	app, pid := tallProjectFixture(t)
	tt := openProjSettings(t, app, pid, 1280, 860)
	st := app.ProjSettingsController()
	assertNavSetUnique(t, tt)

	// 宽布局：左侧 5 个导航按钮同一 X、Y 严格递增；右侧 5 个分块同一 X、Y 严格递增且位于左栏右侧。
	var prevNavY float32 = -1
	var navX float32
	labels := settingsSectionLabels()
	for i, label := range labels {
		r, ok := tt.Find("设置分类：" + label)
		if !ok || r.W <= 0 || r.H <= 0 {
			t.Fatalf("宽窗左栏导航项 %q 不可见：%+v ok=%v", label, r, ok)
		}
		if i == 0 {
			navX = r.X
		} else if abs32(r.X-navX) > 1 || r.Y <= prevNavY {
			t.Fatalf("宽窗左栏应竖直排列：%q X=%.1f prevY=%.1f Y=%.1f", label, r.X, prevNavY, r.Y)
		}
		prevNavY = r.Y
	}

	var prevBlockY float32 = -1
	var firstBlockX, firstBlockY float32
	for i, label := range labels {
		r, ok := tt.Find("设置分块：" + label)
		if !ok {
			t.Fatalf("缺少分块容器 %q", label)
		}
		if i == 0 {
			firstBlockX, firstBlockY = r.X, r.Y
		} else if abs32(r.X-firstBlockX) > 1 || r.Y <= prevBlockY {
			t.Fatalf("5 个分块应在同一纵向流内依次递增：%q X=%.1f prevY=%.1f Y=%.1f", label, r.X, prevBlockY, r.Y)
		}
		prevBlockY = r.Y
	}
	if firstBlockX-navX < 180 {
		t.Fatalf("右侧分块应在左子导航右侧：blockX=%.1f navX=%.1f", firstBlockX, navX)
	}
	if st.Scroll.MaxY <= 0 {
		t.Fatalf("连续分块总高度应超出视口产生纵向可滚动区域，MaxY=%.2f", st.Scroll.MaxY)
	}
	// 未滚出视口的标题均已挂载；离屏分块由 tt.Scroll/Handle 布局树保留（非虚拟列表）。
	if !tt.HasText("修改名称、描述、归属与标签") || !tt.HasText("给项目任务分组") {
		t.Fatal("前部连续分块标题应已挂载")
	}
	if firstBlockY <= 0 {
		t.Fatalf("首分块顶部应位于视口内：%.1f", firstBlockY)
	}
}

func TestSettingsAnchorClickSmoothGlideAndHighlightLock(t *testing.T) {
	app, pid := tallProjectFixture(t)
	tt := openProjSettings(t, app, pid, 1280, 860)
	st := app.ProjSettingsController()
	basicBlock0, _ := tt.Find("设置分块：基本信息") // Y=0 时块顶 = 视口顶 + AnchorInset

	// 点击「任务分组」：高亮立即变化，glide 途中不被中间位置 spy 改走，结束后块顶贴近留白锚线。
	beforeY := st.Scroll.Y
	if err := tt.Click("设置分类：任务分组"); err != nil {
		t.Fatal(err)
	}
	if st.Section != projsettingsstate.SectionTasks {
		t.Fatalf("点击后应立即高亮任务分组：%s", st.Section)
	}
	// 第一段小步推进：应已发起平滑滚动且还在途中（非瞬时跳到位）。
	tt.Advance(50 * time.Millisecond)
	if !st.Scroll.Scrolling() {
		t.Fatalf("50ms 时应仍在平滑滚动途中：Y=%.2f", st.Scroll.Y)
	}
	midY := st.Scroll.Y
	targetGuess := st.Scroll.MaxY // 任务分组在中前段，真实目标远小于 MaxY；下面用有限步数证明中间态
	if midY <= beforeY || midY >= targetGuess {
		t.Fatalf("平滑滚动途中偏移应处于起点与终点之间：before=%.2f mid=%.2f", beforeY, midY)
	}
	tt.Advance(60 * time.Millisecond)
	if !st.Scroll.Scrolling() || st.Section != projsettingsstate.SectionTasks {
		t.Fatalf("glide 期间高亮应锁定在点击项：Scrolling=%v Section=%q Y=%.2f",
			st.Scroll.Scrolling(), st.Section, st.Scroll.Y)
	}
	settleSettingsScroll(tt, st)
	tasksBlock, _ := tt.Find("设置分块：任务分组")
	if st.Section != projsettingsstate.SectionTasks || st.PendingAnchor() != "" {
		t.Fatalf("glide 完成后应保持任务分组高亮：%q pending=%q", st.Section, st.PendingAnchor())
	}
	if abs32(tasksBlock.Y-basicBlock0.Y) > 2 {
		t.Fatalf("任务分组块顶应停在顶部留白锚线附近：got Y=%.2f want≈%.2f", tasksBlock.Y, basicBlock0.Y)
	}

	// 再点击「文档排除」（末块，允许 MaxY 底部夹紧）：多帧推进直到到位。
	prevY := st.Scroll.Y
	if err := tt.Click("设置分类：文档排除"); err != nil {
		t.Fatal(err)
	}
	if st.Section != projsettingsstate.SectionDocs {
		t.Fatalf("点击文档排除应立即高亮：%q", st.Section)
	}
	sawMid := false
	for i := 0; i < 60; i++ {
		tt.Advance(40 * time.Millisecond)
		if st.Scroll.Y > prevY+1 && st.Scroll.Scrolling() {
			sawMid = true
		}
		if st.PendingAnchor() == "" && !st.Scroll.Scrolling() {
			break
		}
	}
	tt.Frame()
	tt.Frame()
	if !sawMid {
		t.Fatal("向下跳到文档排除应经过多帧中间态而非瞬时到位")
	}
	if st.Scroll.Y <= prevY || abs32(st.Scroll.Y-st.Scroll.MaxY) > 2 {
		t.Fatalf("文档排除跳转应到达底部目标位置：Y=%.2f MaxY=%.2f", st.Scroll.Y, st.Scroll.MaxY)
	}
	if st.Section != projsettingsstate.SectionDocs {
		t.Fatalf("到达文档排除后高亮应为文档排除：%q", st.Section)
	}

	// 重复点击同一项：滚离后再点同项可再次触发回到锚点（不被 Section==id 吞掉）。
	st.SelectSection(projsettingsstate.SectionTasks)
	if st.PendingAnchor() != projsettingsstate.SectionTasks {
		t.Fatal("重复点击同项也应登记 pending 锚点请求")
	}
}

func TestSettingsAnchorManualScrollSpyAndTakeOver(t *testing.T) {
	app, pid := tallProjectFixture(t)
	tt := openProjSettings(t, app, pid, 1280, 860)
	st := app.ProjSettingsController()
	sx, sy := anchorContentScrollPoint(t, tt)

	if st.Scroll.Y != 0 || st.Section != projsettingsstate.SectionBasic {
		t.Fatalf("初始应在顶部并高亮基本信息：Y=%.2f Section=%q", st.Scroll.Y, st.Section)
	}

	// 触控板向下精确滚动：tt.Scroll 内部已 settle；不补任何手工 Frame() 就应高亮当前位置分块。
	tt.Scroll(sx, sy, 0, 600)
	if st.Scroll.Y < 500 {
		t.Fatalf("触控板 dy=600 后 Scroll.Y 应明显增大：%.2f", st.Scroll.Y)
	}
	if st.Section != projsettingsstate.SectionTasks || st.PendingAnchor() != "" {
		t.Fatalf("单次滚动 settle 后应立即高亮任务分组且不产生 pending（不靠额外 Frame）：%q", st.Section)
	}

	// 直接滚到最底部：末块顶部可能达不到锚线，底部规则必须稳定高亮「文档排除」（每步均不补 Frame）。
	for i := 0; i < 10 && st.Scroll.Y < st.Scroll.MaxY-1; i++ {
		tt.Scroll(sx, sy, 0, 2000)
	}
	if abs32(st.Scroll.Y-st.Scroll.MaxY) > 2 || st.Section != projsettingsstate.SectionDocs {
		t.Fatalf("手动滚到底应立即高亮文档排除：Y=%.2f MaxY=%.2f Section=%q",
			st.Scroll.Y, st.Scroll.MaxY, st.Section)
	}

	// 滚回顶部：高亮立即回首项基本信息。
	for i := 0; i < 10 && st.Scroll.Y > 1; i++ {
		tt.Scroll(sx, sy, 0, -2000)
	}
	if st.Scroll.Y != 0 || st.Section != projsettingsstate.SectionBasic {
		t.Fatalf("滚回顶部应立即高亮基本信息：Y=%.2f Section=%q", st.Scroll.Y, st.Section)
	}

	// 平滑滚动途中用户手动滚动接管：点击末块 -> glide 刚开始 -> 手动反向滚回顶部 -> 不再自动滑向末块。
	if err := tt.Click("设置分类：文档排除"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(60 * time.Millisecond)
	tt.Advance(40 * time.Millisecond)
	if !st.Scroll.Scrolling() {
		t.Fatalf("前置条件：glide 应仍在进行中：Y=%.2f", st.Scroll.Y)
	}
	tt.Scroll(sx, sy, 0, -3000) // 用户反向大幅触控板滚动，直接接管回顶部附近
	if st.Scroll.Scrolling() {
		t.Fatal("用户手动滚动应立即取消程序 ScrollTo 的 glide")
	}
	if st.Section != projsettingsstate.SectionBasic {
		t.Fatalf("手动打断 glide 并回顶部当次滚动结束即应高亮基本信息：%q", st.Section)
	}
	yAfterManual := st.Scroll.Y
	tt.Advance(1 * time.Second)
	if abs32(st.Scroll.Y-yAfterManual) > 1 {
		t.Fatalf("手动接管后不应被原 glide 拽回：manualY=%.2f after1sY=%.2f", yAfterManual, st.Scroll.Y)
	}
	if st.Section != projsettingsstate.SectionBasic {
		t.Fatalf("手动接管回顶部后高亮应为基本信息：%q", st.Section)
	}
}

func TestSettingsAnchorDraftsPreservedAndProjectSwitchReset(t *testing.T) {
	app, pid := tallProjectFixture(t)
	p2, err := app.store.Add(mkProject(t, "anchor-other"), "另一个项目")
	if err != nil {
		t.Fatal(err)
	}

	tt := openProjSettings(t, app, pid, 1280, 860)
	st := app.ProjSettingsController()

	jumpToSettingsSection(t, tt, st, projsettingsstate.SectionDocs, "文档排除")
	replaceInput(t, tt, "文档排除目录", "docs/草稿")

	// 点击「任务分组」跨分块跳转：草稿必须保留。
	jumpToSettingsSection(t, tt, st, projsettingsstate.SectionTasks, "任务分组")
	if st.DocRuleDraft != "docs/草稿" {
		t.Fatalf("跨分块跳转后文档排除草稿不应丢失：%q", st.DocRuleDraft)
	}
	// 基本信息草稿与新建分组草稿在点击/滚动高亮变化后同样保留。
	st.Basic.Name = "未保存项目名"
	st.NewGroupTask = "未提交分组名"
	tt.Frame()
	if err := tt.Click("设置分类：服务器分组"); err != nil {
		t.Fatal(err)
	}
	settleSettingsScroll(tt, st)
	tt.Scroll(540, 360, 0, 300)
	tt.Frame()
	if st.DocRuleDraft != "docs/草稿" || st.Basic.Name != "未保存项目名" || st.NewGroupTask != "未提交分组名" {
		t.Fatalf("导航点击或 spy 滚动不得清空任何分块草稿：%+v", st)
	}

	// 切到另一个项目：Section 回基本信息、滚动回顶部、草稿清空；切回也不串草稿。
	app.router.Push(projectRoute(p2.ID, tabNames[projectSettingsTabIndex]))
	tt.Frame()
	tt.Frame()
	if st.Section != projsettingsstate.SectionBasic || st.Scroll.Y != 0 {
		t.Fatalf("切项目后应回基本信息与顶部：Section=%q Y=%.2f", st.Section, st.Scroll.Y)
	}
	if st.DocRuleDraft != "" || st.Basic.Name != "另一个项目" || st.NewGroupTask != "" {
		t.Fatalf("切项目后草稿应按新项目重建：%+v", st)
	}
	app.router.Push(projectRoute(pid, tabNames[projectSettingsTabIndex]))
	tt.Frame()
	tt.Frame()
	if st.DocRuleDraft != "" || st.Basic.Name == "未保存项目名" {
		t.Fatalf("切回原项目也不应恢复之前未保存草稿：%+v", st)
	}
}

func TestSettingsAnchorResponsiveCompactAndWideSwitch(t *testing.T) {
	app, pid := tallProjectFixture(t)
	tt := openProjSettings(t, app, pid, 1280, 860)
	st := app.ProjSettingsController()
	assertNavSetUnique(t, tt)

	wideNav, _ := tt.Find("设置分类：基本信息")
	wideBlock, _ := tt.Find("设置分块：基本信息")
	if wideBlock.X-wideNav.X < 180 {
		t.Fatalf("宽窗应为左侧栏布局：navX=%.1f blockX=%.1f", wideNav.X, wideBlock.X)
	}

	// 缩小窗口让内容区宽度 < 760：切换为顶部横向紧凑导航。
	st.DocRuleDraft = "resize-keep"
	tt.SetSize(960, 860)
	tt.Frame()
	tt.Frame()
	assertNavSetUnique(t, tt)
	labels := settingsSectionLabels()
	firstChip, ok := tt.Find("设置分类：" + labels[0])
	if !ok {
		t.Fatal("窄布局应找到顶部导航首项")
	}
	for i := 1; i < len(labels); i++ {
		r, ok := tt.Find("设置分类：" + labels[i])
		if !ok || abs32(r.Y-firstChip.Y) > 2 || r.X <= firstChip.X {
			t.Fatalf("窄布局导航应为横向排列：%q r=%+v first=%+v", labels[i], r, firstChip)
		}
		firstChip = r
	}
	compactBlock, _ := tt.Find("设置分块：基本信息")
	nav0, _ := tt.Find("设置分类：基本信息")
	// 顶部导航在内容上方，不再像左侧栏一样让出 188 DIP 横向空间。
	if compactBlock.X-nav0.X > 60 {
		t.Fatalf("窄布局左栏应消失、内容左移：nav0=%+v block=%+v", nav0, compactBlock)
	}
	if st.DocRuleDraft != "resize-keep" {
		t.Fatal("宽窄布局切换不应清空草稿")
	}

	// 窄布局下点击导航同样平滑滚动到分块，手动滚动同样触发 spy。
	jumpToSettingsSection(t, tt, st, projsettingsstate.SectionTasks, "任务分组")
	if st.Section != projsettingsstate.SectionTasks {
		t.Fatalf("窄布局点击任务分组后应高亮并到达目标（内容足够高）：%q Y=%.2f", st.Section, st.Scroll.Y)
	}
	sx, sy := anchorContentScrollPoint(t, tt)
	tt.Scroll(sx, sy, 0, 500)
	tt.Frame()
	tt.Frame()
	if st.Section == projsettingsstate.SectionTasks && st.Scroll.Y == 0 {
		t.Fatal("窄布局手动滚动应改变 Scroll.Y 并驱动 spy")
	}
	// 窄布局下纵向滚动不触发顶部横向条干扰（内容区外框位置保持不变）。

	// 再切回宽窗：仍是 5 个唯一 Label 且恢复左侧栏，草稿不丢。
	tt.SetSize(1280, 860)
	tt.Frame()
	tt.Frame()
	assertNavSetUnique(t, tt)
	backNav, _ := tt.Find("设置分类：基本信息")
	backBlock, _ := tt.Find("设置分块：基本信息")
	if backBlock.X-backNav.X < 180 {
		t.Fatalf("切回宽窗后应恢复左侧导航布局：nav=%+v block=%+v", backNav, backBlock)
	}
	if st.DocRuleDraft != "resize-keep" {
		t.Fatal("宽窄来回切换后草稿仍应保留")
	}
}

func TestSettingsAnchorReduceMotionJumpsImmediately(t *testing.T) {
	app, pid := tallProjectFixture(t)
	app.router.Push(projectRoute(pid, tabNames[projectSettingsTabIndex]))
	tt := ui.NewTesterWith(app.View, 1280, 860, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: true},
	})
	st := app.ProjSettingsController()
	tt.Frame()
	if st.Scroll.Y != 0 {
		t.Fatalf("初始 Y 应为 0：%.2f", st.Scroll.Y)
	}
	if err := tt.Click("设置分类：任务分组"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	// ReduceMotion 下 ScrollTo 在 adopt 当帧直接落到目标，不经过多帧 spring。
	if st.Scroll.Scrolling() || st.PendingAnchor() != "" {
		t.Fatalf("ReduceMotion 下不应残留平滑滚动 glide：Scrolling=%v pending=%q",
			st.Scroll.Scrolling(), st.PendingAnchor())
	}
	if st.Scroll.Y <= 0 {
		t.Fatalf("ReduceMotion 下点击导航应立即到达目标偏移：Y=%.2f", st.Scroll.Y)
	}
	tasksBlock, _ := tt.Find("设置分块：任务分组")
	if tasksBlock.Y <= 100 || tasksBlock.Y > 220 {
		t.Fatalf("ReduceMotion 后任务分组块顶应落在视口顶部锚线附近：Y=%.2f", tasksBlock.Y)
	}
}

func TestSettingsAnchorGroupDraftsIsolatedPerKind(t *testing.T) {
	app, s := testApp(t, config{})
	p, err := s.Add(mkProject(t, "group-draft-src"), "分组草稿隔离")
	if err != nil {
		t.Fatal(err)
	}
	s.Update(p.ID, func(p *domain.Project) {
		p.TaskGroups = []string{"开发"}
	})
	tt := openProjSettings(t, app, p.ID, 1280, 920)
	st := app.ProjSettingsController()

	// 在任务分组新建框打字：只写任务组草稿，另外两组草稿保持为空。
	jumpToSettingsSection(t, tt, st, projsettingsstate.SectionTasks, "任务分组")
	replaceInput(t, tt, "新建任务分组名称", "任务草稿A")
	if st.NewGroupTask != "任务草稿A" || st.NewGroupServer != "" || st.NewGroupAccount != "" {
		t.Fatalf("任务组输入串到了其他组：task=%q server=%q account=%q",
			st.NewGroupTask, st.NewGroupServer, st.NewGroupAccount)
	}

	// 切到服务器分组输入框打字：不清空任务组草稿，也不串账号组。
	jumpToSettingsSection(t, tt, st, projsettingsstate.SectionServers, "服务器分组")
	replaceInput(t, tt, "新建服务器分组名称", "服务器草稿B")
	if st.NewGroupServer != "服务器草稿B" || st.NewGroupTask != "任务草稿A" || st.NewGroupAccount != "" {
		t.Fatalf("服务器组输入影响了他组草稿：task=%q server=%q account=%q",
			st.NewGroupTask, st.NewGroupServer, st.NewGroupAccount)
	}

	// 回到任务分组输入重名「开发」：只有任务组显示该错误，另外两组错误字段与界面提示均为空。
	jumpToSettingsSection(t, tt, st, projsettingsstate.SectionTasks, "任务分组")
	replaceInput(t, tt, "新建任务分组名称", "开发")
	if err := tt.Click("添加任务分组"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if st.GroupErrTask == "" || !strings.Contains(st.GroupErrTask, "已存在") {
		t.Fatalf("重名任务组应只在任务组报错：%q", st.GroupErrTask)
	}
	if st.GroupErrServer != "" || st.GroupErrAccount != "" || st.NewGroupTask != "开发" {
		t.Fatalf("任务组报错不应写到其他组或清空本组输入：taskErr=%q srvErr=%q accErr=%q draft=%q",
			st.GroupErrTask, st.GroupErrServer, st.GroupErrAccount, st.NewGroupTask)
	}
	// 界面上同一错误文案只出现一次（不会三块各画一遍）。
	errShown := 0
	for _, a := range tt.AccessAll() {
		if a.Name == st.GroupErrTask {
			errShown++
		}
	}
	if errShown != 1 {
		t.Fatalf("错误提示应只在出错分块渲染一次，实际渲染 %d 处", errShown)
	}

	// 修改输入清本组错误 -> 成功添加只清空任务组草稿与错误，服务器草稿原样保留。
	replaceInput(t, tt, "新建任务分组名称", "全新任务组")
	tt.Frame()
	if st.GroupErrTask != "" {
		t.Fatalf("本组输入变化只应清本组错误：%q", st.GroupErrTask)
	}
	if err := tt.Click("添加任务分组"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if st.NewGroupTask != "" || st.GroupErrTask != "" {
		t.Fatalf("任务组添加成功后本组草稿与错误应清空：draft=%q err=%q", st.NewGroupTask, st.GroupErrTask)
	}
	if st.NewGroupServer != "服务器草稿B" || st.NewGroupAccount != "" {
		t.Fatalf("任务组添加成功不得清空服务器草稿：server=%q account=%q", st.NewGroupServer, st.NewGroupAccount)
	}

	// 滚到服务器分组核对输入框实际显示值仍是「服务器草稿B」。
	jumpToSettingsSection(t, tt, st, projsettingsstate.SectionServers, "服务器分组")
	info, ok := tt.Access("新建服务器分组名称")
	if !ok || info.Value != "服务器草稿B" {
		t.Fatalf("服务器新建框显示值应保持服务器草稿B：ok=%v value=%q", ok, info.Value)
	}
}

// settingsContentTopsAtZero 在 Scroll.Y==0 时读取各分块内容空间顶坐标（相对滚动内容起点，含 AnchorInset 内边距）。
func settingsContentTopsAtZero(t *testing.T, tt *ui.Tester) []float32 {
	t.Helper()
	r0, ok := tt.Find("设置分块：基本信息")
	if !ok {
		t.Fatal("缺少基本信息分块")
	}
	cts := make([]float32, 5)
	for i, label := range settingsSectionLabels() {
		r, ok := tt.Find("设置分块：" + label)
		if !ok {
			t.Fatalf("缺少分块 %q", label)
		}
		cts[i] = projsettingsstate.AnchorInset + (r.Y - r0.Y)
	}
	return cts
}

// expectedSectionForY 独立于控制器内部状态，用内容空间顶坐标算指定滚动偏移的期望高亮 ID。
func expectedSectionForY(cts []float32, y, maxY float32) string {
	tops := make([]float32, len(cts))
	for i, ct := range cts {
		tops[i] = ct - y
	}
	idx := projsettingsstate.ComputeActiveSection(
		tops, y, maxY, projsettingsstate.SpyAnchorY, projsettingsstate.SpyEdgeEps)
	return projsettingsstate.Sections()[idx].ID
}

// assertCurrentNavState 断言 5 个导航按钮里恰有当前高亮项带 CurrentLocation，其余为 CurrentNone。
func assertCurrentNavState(t *testing.T, tt *ui.Tester, st *projsettingsstate.Controller) {
	t.Helper()
	wantLabel := ""
	for _, sec := range projsettingsstate.Sections() {
		if sec.ID == st.Section {
			wantLabel = "设置分类：" + sec.Label
		}
	}
	currentCount := 0
	for _, sec := range projsettingsstate.Sections() {
		name := "设置分类：" + sec.Label
		info, ok := tt.Access(name)
		if !ok {
			t.Fatalf("无障碍树缺少导航按钮 %q", name)
		}
		if info.Current == ui.CurrentLocation {
			currentCount++
			if name != wantLabel {
				t.Fatalf("CurrentLocation 落在非高亮项：got=%q want=%q", name, wantLabel)
			}
		} else if info.Current != ui.CurrentNone {
			t.Fatalf("非激活导航项 Current 应为 CurrentNone，实际 %v", info.Current)
		}
	}
	if currentCount != 1 || wantLabel == "" {
		t.Fatalf("当前高亮项应恰有 1 个 CurrentLocation：count=%d Section=%q", currentCount, st.Section)
	}
}

func TestSettingsAnchorClickHoldAfterMaxYClamp(t *testing.T) {
	app, s := testApp(t, config{})
	srv := s.AddServer(domain.Server{Name: "机器一", Host: "10.0.0.1"})
	acc := s.AddAccount(domain.Account{Name: "账号一"})
	p, err := s.Add(mkProject(t, "clamp-hold"), "夹紧保持")
	if err != nil {
		t.Fatal(err)
	}
	s.Update(p.ID, func(p *domain.Project) {
		p.Servers = []domain.ProjectServer{{ServerID: srv.ID}}
		p.Accounts = []domain.ProjectAccount{{AccountID: acc.ID}}
	})
	tt := openProjSettings(t, app, p.ID, 1280, 980)
	st := app.ProjSettingsController()
	cts := settingsContentTopsAtZero(t, tt)
	serversRawTarget := projsettingsstate.AnchorTargetOffset(cts[2], projsettingsstate.AnchorInset)
	if serversRawTarget <= st.Scroll.MaxY {
		t.Fatalf("前置条件需 servers 目标超过 MaxY 才能测夹紧：rawTarget=%.2f MaxY=%.2f", serversRawTarget, st.Scroll.MaxY)
	}

	if err := tt.Click("设置分类：服务器分组"); err != nil {
		t.Fatal(err)
	}
	settleSettingsScroll(tt, st)
	// OBS-3：点击非末项被 MaxY 夹紧到底后，高亮保持服务器分组而非跳成末项文档排除。
	if abs32(st.Scroll.Y-st.Scroll.MaxY) > 2 || st.Section != projsettingsstate.SectionServers {
		t.Fatalf("点击 servers 被夹紧到底后高亮应保持 servers：Y=%.2f MaxY=%.2f Section=%q",
			st.Scroll.Y, st.Scroll.MaxY, st.Section)
	}
	assertCurrentNavState(t, tt, st)

	// 手动向上滚离落点（不补 Frame）：立即释放保持并按实际位置高亮。
	sx, sy := anchorContentScrollPoint(t, tt)
	tt.Scroll(sx, sy, 0, -260)
	wantAfterUp := expectedSectionForY(cts, st.Scroll.Y, st.Scroll.MaxY)
	if st.Section != wantAfterUp || abs32(st.Scroll.Y-st.Scroll.MaxY) <= 2 {
		t.Fatalf("手动滚离落点后应立即按新位置高亮：Y=%.2f Section=%q want=%q",
			st.Scroll.Y, st.Section, wantAfterUp)
	}

	// 再手动滚回底部（无点击保持）：底部规则恢复高亮末项文档排除。
	tt.Scroll(sx, sy, 0, 2000)
	if abs32(st.Scroll.Y-st.Scroll.MaxY) > 1 || st.Section != projsettingsstate.SectionDocs {
		t.Fatalf("释放保持后手动滚到底应高亮文档排除：Y=%.2f MaxY=%.2f Section=%q",
			st.Scroll.Y, st.Scroll.MaxY, st.Section)
	}
	assertCurrentNavState(t, tt, st)
}

func TestSettingsAnchorSingleTouchpadStepsAndCurrentLocation(t *testing.T) {
	app, pid := tallProjectFixture(t)
	tt := openProjSettings(t, app, pid, 1280, 860)
	st := app.ProjSettingsController()
	cts := settingsContentTopsAtZero(t, tt)
	assertCurrentNavState(t, tt, st)

	// 不同幅度单次触控板精确滚动，每次后不做任何额外 Frame() 或 Advance() 直接断言高亮与 Current 态。
	for _, dy := range []float32{90, 260, 480, 700, -180, -900, 320} {
		beforeY := st.Scroll.Y
		sx, sy := anchorContentScrollPoint(t, tt)
		tt.Scroll(sx, sy, 0, dy)
		if st.Scroll.Y == beforeY && st.Scroll.MaxY > 1 {
			t.Fatalf("单次滚动未生效：beforeY=%.2f afterY=%.2f", beforeY, st.Scroll.Y)
		}
		want := expectedSectionForY(cts, st.Scroll.Y, st.Scroll.MaxY)
		if st.Section != want {
			t.Fatalf("单次滚动 dy=%.0f 停在 Y=%.2f 时高亮=%q，期望=%q（不允许补 Frame 才正确）",
				dy, st.Scroll.Y, st.Section, want)
		}
		assertCurrentNavState(t, tt, st)
	}

	// 窄屏横向导航同样只给当前高亮 chip 设置 CurrentLocation。
	tt.SetSize(960, 860)
	tt.Frame()
	tt.Frame()
	assertCurrentNavState(t, tt, st)
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
