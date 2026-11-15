package shell

import (
	"slices"
	"testing"
	"time"

	"cc.banmao.portal/portal/internal/domain"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/platform/dock"
	"cc.banmao.portal/portal/internal/storage"
)

func TestProjectMenu(t *testing.T) {
	opener := &fakeOpener{}
	app, s := testApp(t, config{opener: opener, confirm: func(string, string) bool { return true }})
	app.AddProject(mkProject(t, "demo"))
	soloDir := mkProject(t, "solo")
	app.AddProject(soloDir)
	first, second := s.Projects()[0], s.Projects()[1]
	tt := ui.NewTester(app.View, 1100, 720)

	// 右键「solo」：菜单条目固定（分隔线为 "-"）
	if err := tt.RightClick("solo"); err != nil {
		t.Fatalf("右键项目项：%v", err)
	}
	want := []string{dock.RevealInFileManagerLabel(), "在终端中打开", "用编辑器打开", "复制路径", "-", "置顶", "-", "从清单中移除"}
	if got := tt.Menu(); !slices.Equal(got, want) {
		t.Fatalf("菜单条目为 %q，期望 %q", got, want)
	}

	// 打开三件套：分别调 opener
	for _, step := range []struct{ item, want string }{
		{dock.RevealInFileManagerLabel(), "finder:" + soloDir},
		{"在终端中打开", "terminal:" + soloDir},
		{"用编辑器打开", "editor:" + soloDir},
	} {
		if err := tt.RightClick("solo"); err != nil {
			t.Fatalf("右键项目项：%v", err)
		}
		if err := tt.ChooseMenuItem(step.item); err != nil {
			t.Fatalf("选择 %s：%v", step.item, err)
		}
		if !slices.Contains(opener.calls, step.want) {
			t.Errorf("%s 调用为 %q，期望含 %q", step.item, opener.calls, step.want)
		}
	}

	// 复制路径：写入剪贴板
	if err := tt.RightClick("solo"); err != nil {
		t.Fatalf("右键项目项：%v", err)
	}
	if err := tt.ChooseMenuItem("复制路径"); err != nil {
		t.Fatalf("选择复制路径：%v", err)
	}
	if got := tt.Clipboard(); got != soloDir {
		t.Errorf("剪贴板应为项目路径，得到 %q", got)
	}

	// 置顶：落盘、移到库首并提示；菜单变「取消置顶」，再选取消
	if err := tt.RightClick("solo"); err != nil {
		t.Fatalf("右键项目项：%v", err)
	}
	if err := tt.ChooseMenuItem("置顶"); err != nil {
		t.Fatalf("选择置顶：%v", err)
	}
	if got, _ := s.ByID(second.ID); got.PinnedAt.IsZero() {
		t.Error("置顶应落盘")
	}
	if got := projectIDs(s.Projects()); got[0] != second.ID {
		t.Errorf("置顶的项目应排到库首：%v", got)
	}
	if !tt.HasText("已置顶：solo") {
		t.Errorf("应提示已置顶：%q", tt.Texts())
	}
	if err := tt.RightClick("solo"); err != nil {
		t.Fatalf("右键项目项：%v", err)
	}
	if got := tt.Menu(); !slices.Contains(got, "取消置顶") {
		t.Fatalf("已置顶的项目应显示取消置顶：%q", got)
	}
	if err := tt.ChooseMenuItem("取消置顶"); err != nil {
		t.Fatalf("选择取消置顶：%v", err)
	}
	if got, _ := s.ByID(second.ID); !got.PinnedAt.IsZero() {
		t.Error("取消置顶应清掉置顶时间")
	}

	// 从清单中移除：确认后删除（确认已注入为同意）
	if err := tt.RightClick("solo"); err != nil {
		t.Fatalf("右键项目项：%v", err)
	}
	if err := tt.ChooseMenuItem("从清单中移除"); err != nil {
		t.Fatalf("选择从清单中移除：%v", err)
	}
	if len(s.Projects()) != 1 || s.Projects()[0].ID != first.ID {
		t.Errorf("项目应被移除：%+v", s.Projects())
	}
}

// TestProjectListShortcuts 验证项目模块的列表快捷键：
// ⌘P 置顶 / 取消置顶、⌘⇧C 复制路径、⌘⇧F / ⌘⇧T / ⌘⇧E 打开、⌘⌫ 移除。
func TestProjectListShortcuts(t *testing.T) {
	opener := &fakeOpener{}
	app, s := testApp(t, config{opener: opener, confirm: func(string, string) bool { return true }})
	dir := mkProject(t, "demo")
	app.AddProject(dir)
	pid := s.Projects()[0].ID
	tt := ui.NewTester(app.View, 1100, 720)

	tt.Key(ui.Cmd, ui.KeyP)
	if got, _ := s.ByID(pid); got.PinnedAt.IsZero() {
		t.Error("⌘P 应置顶当前项目")
	}
	if !tt.HasText("已置顶：demo") {
		t.Errorf("应有置顶提示：%q", tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyP)
	if got, _ := s.ByID(pid); !got.PinnedAt.IsZero() {
		t.Error("再按 ⌘P 应取消置顶")
	}

	tt.Key(ui.Cmd|ui.Shift, ui.KeyC)
	if got := tt.Clipboard(); got != dir {
		t.Errorf("⌘⇧C 应复制路径，剪贴板为 %q", got)
	}
	for _, step := range []struct {
		key  ui.Key
		want string
	}{
		{ui.KeyF, "finder:" + dir},
		{ui.KeyT, "terminal:" + dir},
		{ui.KeyE, "editor:" + dir},
	} {
		tt.Key(ui.Cmd|ui.Shift, step.key)
		if !slices.Contains(opener.calls, step.want) {
			t.Errorf("调用为 %q，期望含 %q", opener.calls, step.want)
		}
	}

	// ⌘⌫ 只在概览页签移除项目：其它页签的焦点在页内列表，容易误删项目。
	if err := tt.Click("任务"); err != nil {
		t.Fatalf("切到任务页签：%v", err)
	}
	tt.Key(ui.Cmd, ui.KeyBackspace)
	if len(s.Projects()) != 1 {
		t.Fatalf("任务页签下 ⌘⌫ 不应移除项目：%+v", s.Projects())
	}
	if !tt.HasText("在「概览」页签可按 " + bindingLabel(ui.Cmd, ui.KeyBackspace) + " 移除项目") {
		t.Errorf("应提示快捷键的生效页签：%q", tt.Texts())
	}
	if err := tt.Click("概览"); err != nil {
		t.Fatalf("切回概览页签：%v", err)
	}
	tt.Key(ui.Cmd, ui.KeyBackspace)
	if len(s.Projects()) != 0 {
		t.Errorf("⌘⌫ 应移除当前项目：%+v", s.Projects())
	}
}

// TestProjectDragReorder 验证项目拖拽排序：组内换位并落盘；
// 跨组与跨置顶段无效；搜索过滤时禁用。
func TestProjectDragReorder(t *testing.T) {
	dir := t.TempDir()
	app, s := testAppDir(t, dir, config{})
	for _, name := range []string{"alpha", "beta", "gamma", "solo"} {
		app.AddProject(mkProject(t, name))
	}
	ps := s.Projects()
	work := []string{ps[0].ID, ps[1].ID, ps[2].ID}
	for _, id := range work {
		s.Update(id, func(p *domain.Project) { p.Owner = "工作" })
	}
	s.Update(ps[3].ID, func(p *domain.Project) { p.Owner = "个人" })
	app.openProject(work[0])
	tt := ui.NewTester(app.View, 1100, 720)

	// 组内换位：alpha 拖到 gamma → 工作组内变 beta, gamma, alpha
	// 显示与库内顺序：个人组 solo（标签字母序在前、单项目仍成组）→ 工作组
	x, y := centerOf(t, tt, "gamma")
	dragCard(t, tt, "alpha", x, y)
	want := []string{ps[3].ID, work[1], work[2], work[0]}
	if got := projectIDs(s.Projects()); !slices.Equal(got, want) {
		t.Errorf("组内换位后顺序应为 %v，得到 %v", want, got)
	}
	again, err := storage.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := projectIDs(again.Projects()); !slices.Equal(got, want) {
		t.Errorf("顺序应已落盘：%v", got)
	}

	// 跨组无效：beta 拖到 solo（不同标签组）
	x, y = centerOf(t, tt, "solo")
	dragCard(t, tt, "beta", x, y)
	if got := projectIDs(s.Projects()); !slices.Equal(got, want) {
		t.Errorf("跨组拖拽不应改变顺序：%v", got)
	}

	// 跨段无效：alpha 置顶后（移到库首）拖到 gamma（置顶区 ↔ 普通组）
	if !s.PinProject(work[0]) {
		t.Fatal("置顶失败")
	}
	tt.Frame()
	x, y = centerOf(t, tt, "gamma")
	dragCard(t, tt, "alpha", x, y)
	pinnedOrder := []string{work[0], ps[3].ID, work[1], work[2]}
	if got := projectIDs(s.Projects()); !slices.Equal(got, pinnedOrder) {
		t.Errorf("置顶项不应被拖进普通组：%v", got)
	}

	// 搜索过滤时禁用拖拽
	if err := tt.Click("搜索项目"); err != nil {
		t.Fatalf("聚焦搜索框：%v", err)
	}
	tt.Type("a") // 命中 alpha / beta / gamma
	x, y = centerOf(t, tt, "gamma")
	dragCard(t, tt, "beta", x, y)
	if got := projectIDs(s.Projects()); !slices.Equal(got, pinnedOrder) {
		t.Errorf("搜索态拖拽应被禁用：%v", got)
	}
}

// TestProjectPinnedZoneFirst 验证置顶项目排在整个列表最前（先于标签组的项目项）。
func TestProjectPinnedZoneFirst(t *testing.T) {
	app, s := testApp(t, config{})
	for _, name := range []string{"alpha", "beta", "solo"} {
		app.AddProject(mkProject(t, name))
	}
	ps := s.Projects()
	s.Update(ps[0].ID, func(p *domain.Project) { p.Owner = "工作" })
	s.Update(ps[1].ID, func(p *domain.Project) { p.Owner = "工作" })
	if !s.PinProject(ps[2].ID) {
		t.Fatal("置顶失败")
	}
	app.openProject(ps[0].ID)
	tt := ui.NewTester(app.View, 1100, 720)

	soloRect, ok := tt.Find("solo")
	if !ok {
		t.Fatalf("置顶项目应显示：%q", tt.Texts())
	}
	betaRect, ok := tt.Find("beta")
	if !ok {
		t.Fatalf("分组内项目应显示：%q", tt.Texts())
	}
	if soloRect.Y > betaRect.Y {
		t.Errorf("置顶项目应排在标签组项目之上：solo=%v beta=%v", soloRect.Y, betaRect.Y)
	}
}

// TestProjectMoveOrder 验证项目拖拽落点的顺序计算：同段换位、跨组 / 跨段无效。
func TestProjectMoveOrder(t *testing.T) {
	now := time.Now()
	projects := []domain.Project{
		{ID: "p1", Name: "P1", PinnedAt: now},
		{ID: "w1", Name: "W1", Owner: "工作"},
		{ID: "w2", Name: "W2", Owner: "工作"},
		{ID: "x1", Name: "X1", Owner: "个人"},
		{ID: "n1", Name: "N1"},
	}
	// 显示顺序：置顶 p1 → 各组按标签字母序（个人 x1 虽是单项目仍成组、工作 w1,w2）
	// → 「未分组」的孤项 n1 平铺在最后
	if got := projectIDs(projectDisplayOrder(projects)); !slices.Equal(got, []string{"p1", "x1", "w1", "w2", "n1"}) {
		t.Fatalf("显示顺序不符：%v", got)
	}
	if got := projectMoveOrder(projects, "w1", "w2"); !slices.Equal(got, []string{"p1", "x1", "w2", "w1", "n1"}) {
		t.Errorf("组内换位：%v", got)
	}
	if got := projectMoveOrder(projects, "p1", "w1"); got != nil {
		t.Errorf("置顶项与普通项互拖应无效：%v", got)
	}
	if got := projectMoveOrder(projects, "w1", "x1"); got != nil {
		t.Errorf("跨组拖拽应无效：%v", got)
	}
	if got := projectMoveOrder(projects, "x1", "n1"); got != nil {
		t.Errorf("不同单项目分组之间应无效：%v", got)
	}
	if got := projectMoveOrder(projects, "w1", "w1"); got != nil {
		t.Errorf("落到自己身上应无效：%v", got)
	}
	twoPinned := []domain.Project{{ID: "p1", PinnedAt: now}, {ID: "p2", PinnedAt: now}}
	if got := projectMoveOrder(twoPinned, "p1", "p2"); !slices.Equal(got, []string{"p2", "p1"}) {
		t.Errorf("置顶段内换位：%v", got)
	}
}

// TestHiddenTitleBarStrip 验证隐藏标题栏后的顶部窗口条：
// 系统上报标题栏高度时内容整体下移、让出窗口条，红绿灯落在窗口条里而不是图标栏里，
// 所以图标栏保持紧凑的基准宽度；只有窗口条不占位（全屏上报为零）而控件又超出基准宽度时，
// 图标栏才加宽把红绿灯包在栏内。
func TestHiddenTitleBarStrip(t *testing.T) {
	app, _ := testApp(t, config{})
	tt := ui.NewTester(app.View, 1100, 720)

	before, ok := tt.Find("搜索项目")
	if !ok {
		t.Fatalf("找不到搜索框：%q", tt.Texts())
	}
	railBefore, ok := tt.Find("切换到项目")
	if !ok {
		t.Fatalf("找不到图标栏入口：%q", tt.Texts())
	}
	tt.SetTitleBar(ui.TitleBar{Height: 28, Left: 72})
	tt.Frame()
	after, ok := tt.Find("搜索项目")
	if !ok {
		t.Fatalf("找不到搜索框：%q", tt.Texts())
	}
	if got := after.Y - before.Y; got < 27.5 || got > 28.5 {
		t.Errorf("内容应整体下移 28（让出窗口条），实际 %v", got)
	}
	railAfter, ok := tt.Find("切换到项目")
	if !ok {
		t.Fatalf("找不到图标栏入口：%q", tt.Texts())
	}
	if railAfter.X != railBefore.X {
		t.Errorf("窗口条已让出红绿灯时，图标栏不应为它加宽：%v vs %v", railAfter.X, railBefore.X)
	}

	tt.SetTitleBar(ui.TitleBar{}) // 全屏：上报为零
	tt.Frame()
	flat, _ := tt.Find("搜索项目")
	if flat.Y != before.Y {
		t.Errorf("全屏时窗口条不应占位：%v vs %v", flat.Y, before.Y)
	}
	railFlat, _ := tt.Find("切换到项目")
	if railFlat.X != railBefore.X {
		t.Errorf("全屏时图标栏应回到基准宽度：%v vs %v", railFlat.X, railBefore.X)
	}

	// 窗口条不占位、但控件超出基准宽度：图标栏加宽到 Left+12，条目右移加宽量的一半。
	tt.SetTitleBar(ui.TitleBar{Left: 72})
	tt.Frame()
	wide, _ := tt.Find("切换到项目")
	if want := float32(72+12-railWidth) / 2; wide.X-railFlat.X != want {
		t.Errorf("窗口条不占位时图标栏应加宽包住红绿灯（条目右移 %v），实际 %v", want, wide.X-railFlat.X)
	}
}

// TestWindowTitleFollowsPage 验证窗口标题缓存跟随当前页面（测试无窗口时只更新缓存）。
func TestWindowTitleFollowsPage(t *testing.T) {
	app, s := testApp(t, config{})
	app.AddProject(mkProject(t, "title-proj"))
	pid := s.Projects()[0].ID
	tt := ui.NewTester(app.View, 1100, 720)

	if app.windowTitle != "title-proj · 概览" {
		t.Fatalf("窗口标题应为「项目 · 页签」，得到 %q", app.windowTitle)
	}
	if err := tt.Click("任务"); err != nil {
		t.Fatalf("点击任务页签：%v", err)
	}
	if app.windowTitle != "title-proj · 任务" {
		t.Errorf("切换页签后标题应跟随，得到 %q", app.windowTitle)
	}
	app.RemoveProject(pid)
	tt.Frame()
	if app.windowTitle != "Portal" {
		t.Errorf("欢迎页标题应为 Portal，得到 %q", app.windowTitle)
	}
}

// TestAskRemoveRespectsConfirmation 验证移除项目前遵循二次确认的结果。
func TestAskRemoveRespectsConfirmation(t *testing.T) {
	app, s := testApp(t, config{confirm: func(string, string) bool { return false }})
	app.AddProject(mkProject(t, "keep"))
	p, _ := s.ByID(s.Projects()[0].ID)
	app.askRemove(p)
	if len(s.Projects()) != 1 {
		t.Error("取消确认后不应移除项目")
	}

	app2, s2 := testApp(t, config{confirm: func(string, string) bool { return true }})
	app2.AddProject(mkProject(t, "remove"))
	p2, _ := s2.ByID(s2.Projects()[0].ID)
	app2.askRemove(p2)
	if len(s2.Projects()) != 0 {
		t.Error("确认后应移除项目")
	}
}
