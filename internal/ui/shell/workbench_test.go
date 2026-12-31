// 文件：internal/ui/shell/workbench_test.go
// 功能：个人工作台的验收测试：默认落地、捕捉、收件箱去向、今日完成闭环、
//       持久化往返、徽标与状态栏一致、命令面板捕捉、笔记自动保存、回顾小结落盘。
// 作者：Portal
// 日期：2026-12-28

package shell

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/storage"
	"cc.banmao.portal/portal/internal/ui/workstate"
)

// workbenchApp 构造一个「已完成引导」的应用：启动即落工作台今日页。
// 返回应用、存储与测试器。
func workbenchApp(t *testing.T) (*App, *storage.Store, *ui.Tester) {
	t.Helper()
	app, s := testApp(t, config{})
	s.SetOnboarded()
	// 模拟引导完成后重新启动：落今日页，并把首帧焦点交给捕捉框。
	app.router.Replace(startPath(s))
	app.workCtl.Today.CaptureFocus = true
	tt := ui.NewTester(app.View, 1100, 720)
	return app, s, tt
}

// TestWorkbenchDefaultLanding 验证已完成引导的用户启动落在今日页，
// 首帧即可看到「快速捕捉」输入框并直接打字（产品稿 §6.1 第 1 条）。
func TestWorkbenchDefaultLanding(t *testing.T) {
	app, s := testApp(t, config{})
	if got := startPath(s); got != pathWelcome {
		t.Fatalf("未引导用户的启动路径应保持欢迎页，得到 %q", got)
	}
	s.SetOnboarded()
	if got := startPath(s); got != pathToday {
		t.Fatalf("已引导用户的启动路径应为 %q，得到 %q", pathToday, got)
	}
	app.router.Replace(startPath(s))
	app.workCtl.Today.CaptureFocus = true
	tt := ui.NewTester(app.View, 1100, 720)
	if !tt.HasText("快速捕捉") {
		t.Fatalf("首帧应出现快速捕捉输入框：%q", tt.Texts())
	}
	if !tt.Focused("快速捕捉") {
		t.Errorf("首帧焦点应在捕捉框上：%q", tt.Texts())
	}
	if got := app.currentModule(); got != moduleWorkbench {
		t.Errorf("当前模块应为 %q，得到 %q", moduleWorkbench, got)
	}
}

// TestWorkbenchUnboardedKeepsOldLanding 验证未完成引导时启动路径保持改造前行为
// （有项目 → 最近项目概览；无项目 → 欢迎页）。
func TestWorkbenchUnboardedKeepsOldLanding(t *testing.T) {
	app, s := testApp(t, config{})
	app.AddProject(mkProject(t, "demo"))
	pid := s.Projects()[0].ID
	if got, want := startPath(s), projectRoute(pid, tabNames[0]); got != want {
		t.Errorf("未引导应有项目的启动路径 %q，得到 %q", want, got)
	}
}

// TestWorkbenchCaptureByShortcut 验证项目概览页按 ⌘N 跳到今日页并把焦点交给捕捉框，
// 回车后建一条待整理条目、清空输入并提示（产品稿 §6.1 第 3 条）。
func TestWorkbenchCaptureByShortcut(t *testing.T) {
	app, s := testApp(t, config{})
	app.AddProject(mkProject(t, "demo"))
	pid := s.Projects()[0].ID
	app.router.Replace(projectRoute(pid, tabNames[0]))
	tt := ui.NewTester(app.View, 1100, 720)

	tt.Key(ui.Cmd, ui.KeyN)
	tt.Frame()
	if got := app.router.Path(); got != pathToday {
		t.Fatalf("⌘N 应跳到今日页 %q，得到 %q", pathToday, got)
	}
	if !tt.Focused("快速捕捉") {
		t.Fatalf("⌘N 之后焦点应在捕捉框：%q", tt.Texts())
	}
	tt.Type("给张三回电话")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	items := s.Items()
	if len(items) != 1 {
		t.Fatalf("应存入一条待整理，得到 %d 条", len(items))
	}
	if items[0].Status != domain.ItemInbox || items[0].Title != "给张三回电话" {
		t.Errorf("条目内容不对：%+v", items[0])
	}
	if !tt.HasText("已存入收件箱") {
		t.Errorf("提交后应提示已存入收件箱：%q", tt.Texts())
	}
	if app.workCtl.Today.Capture != "" {
		t.Errorf("提交后捕捉框应清空：%q", app.workCtl.Today.Capture)
	}
	if !tt.Focused("快速捕捉") {
		t.Error("提交后焦点应留在捕捉框，支持连续捕捉")
	}
}

// TestWorkbenchInboxScheduleAndNote 验证收件箱的四个去向：
// 「安排」把条目变成今日待办（落在今日页的今日段），「转为笔记」建笔记并归档原条目
// （产品稿 §6.1 第 5 条）。
func TestWorkbenchInboxScheduleAndNote(t *testing.T) {
	app, s, _ := workbenchApp(t)
	today := workstate.TodayStr()
	s.AddItem(domain.WorkItem{Title: "续费域名", Status: domain.ItemInbox})
	s.AddItem(domain.WorkItem{Title: "读一篇排版的文章", Status: domain.ItemInbox})
	app.openWorkbench(pathInbox)
	tt := ui.NewTester(app.View, 1100, 720)

	if !tt.HasText("待整理 2") {
		t.Fatalf("页头应显示待整理 2：%q", tt.Texts())
	}
	// 默认选中第一条（最老的）：点「安排」按默认分段「今天」落盘。
	if err := tt.Click("安排"); err != nil {
		t.Fatalf("点安排：%v", err)
	}
	tt.Frame()
	first, ok := s.ItemByID(inboxIDByTitle(t, s, "续费域名"))
	if !ok || first.Status != domain.ItemOpen || first.DueOn != today {
		t.Fatalf("安排后应为 open 且到期今天：%+v", first)
	}
	if !strings.HasPrefix(app.router.Path(), pathInbox) {
		t.Errorf("安排后仍应停在收件箱：%q", app.router.Path())
	}
	// 下一条自动被选中：点「转为笔记」。
	if got := app.workCtl.Inbox.Selected; got != inboxIDByTitle(t, s, "读一篇排版的文章") {
		t.Fatalf("应自动选中下一条：%q", got)
	}
	if err := tt.Click("转为笔记"); err != nil {
		t.Fatalf("点转为笔记：%v", err)
	}
	tt.Frame()
	if notes := s.Notes(); len(notes) != 1 {
		t.Fatalf("应新建一条笔记，得到 %d", len(notes))
	}
	converted, _ := s.ItemByID(inboxIDByTitle(t, s, "读一篇排版的文章"))
	if converted.Status != domain.ItemArchived || converted.NoteID == "" {
		t.Errorf("转为笔记后原条目应归档并记下来源：%+v", converted)
	}
	// 今日页的今日段应包含已安排的那条。
	app.openWorkbench(pathToday)
	tt2 := ui.NewTester(app.View, 1100, 720)
	if !tt2.HasText("今日 0 / 1 完成") {
		t.Errorf("今日侧栏进度应计入已安排的条目：%q", tt2.Texts())
	}
	if !tt2.HasText("续费域名") {
		t.Errorf("今日段应包含已安排的条目：%q", tt2.Texts())
	}
}

// inboxIDByTitle 返回收件箱里指定标题的条目 ID（测试辅助）。
func inboxIDByTitle(t *testing.T, s *storage.Store, title string) string {
	t.Helper()
	for _, it := range s.Items() {
		if it.Title == title {
			return it.ID
		}
	}
	t.Fatalf("找不到标题为 %q 的条目", title)
	return ""
}

// TestWorkbenchTodayDoneCycle 验证今日页的完成闭环：点行即完成（置灰 + 删除线），
// 侧栏显示「今日 1 / 1 完成」；再点一次回到未完成（产品稿 §6.1 第 6 条）。
func TestWorkbenchTodayDoneCycle(t *testing.T) {
	app, s, _ := workbenchApp(t)
	today := workstate.TodayStr()
	s.AddItem(domain.WorkItem{Title: "交电费", Status: domain.ItemOpen, DueOn: today})
	app.workCtl.Today.Date = today
	tt := ui.NewTester(app.View, 1100, 720)

	if !tt.HasText("交电费") || !tt.HasText("今日 0 / 1 完成") {
		t.Fatalf("今日段应列出待办并显示进度：%q", tt.Texts())
	}
	if err := tt.Click("交电费"); err != nil {
		t.Fatalf("点条目：%v", err)
	}
	tt.Frame()
	it := s.Items()[0]
	if it.Status != domain.ItemDone || it.CompletedAt.IsZero() {
		t.Fatalf("点击后应完成并记录完成时间：%+v", it)
	}
	if !tt.HasText("今日 1 / 1 完成") {
		t.Errorf("完成后进度应为 1 / 1：%q", tt.Texts())
	}
	if err := tt.Click("交电费"); err != nil {
		t.Fatalf("再点条目：%v", err)
	}
	tt.Frame()
	it = s.Items()[0]
	if it.Status != domain.ItemOpen || !it.CompletedAt.IsZero() {
		t.Fatalf("再点一次应回到未完成：%+v", it)
	}
}

// TestWorkbenchPersistRoundTrip 验证捕捉、笔记、回顾三类实体都会落盘，
// 重新 Load 后数量与标题一致，且 JSON 里不出现 "items": null（产品稿 §6.1 第 7 条）。
func TestWorkbenchPersistRoundTrip(t *testing.T) {
	dir := t.TempDir()
	_, s := testAppDir(t, dir, config{})
	s.SetOnboarded()
	s.AddItem(domain.CaptureWorkItem("写周报", time.Now()))
	s.AddNote(domain.Note{Title: "排版的三个决定", Body: "正文"})
	s.SaveReview(domain.Review{Date: workstate.TodayStr(), DoneCount: 1, Captured: 1, NoteCount: 1, Note: "还行"})
	if err := s.Save(); err != nil {
		t.Fatalf("Save：%v", err)
	}
	reloaded, err := storage.Load(dir)
	if err != nil {
		t.Fatalf("Load：%v", err)
	}
	if len(reloaded.Items()) != 1 || reloaded.Items()[0].Title != "写周报" {
		t.Errorf("工作项往返不一致：%+v", reloaded.Items())
	}
	if len(reloaded.Notes()) != 1 || reloaded.Notes()[0].Title != "排版的三个决定" {
		t.Errorf("笔记往返不一致：%+v", reloaded.Notes())
	}
	if len(reloaded.Reviews()) != 1 || reloaded.Reviews()[0].Note != "还行" {
		t.Errorf("回顾往返不一致：%+v", reloaded.Reviews())
	}
	rawBytes, err := os.ReadFile(filepath.Join(dir, "portal.json"))
	if err != nil {
		t.Fatalf("读 portal.json：%v", err)
	}
	raw := string(rawBytes)
	if strings.Contains(raw, `"items":null`) || strings.Contains(raw, `"notes":null`) ||
		strings.Contains(raw, `"reviews":null`) {
		t.Errorf("空切片不应写成 null：%s", raw)
	}
}

// TestWorkbenchBadgeAndStatusBar 验证收件箱徽标与状态栏计数一致：
// 有待整理时两处都出现计数文本，清零后两处都不再渲染（产品稿 §6.1 第 11 条）。
func TestWorkbenchBadgeAndStatusBar(t *testing.T) {
	app, s, _ := workbenchApp(t)
	s.AddItem(domain.WorkItem{Title: "一", Status: domain.ItemInbox})
	s.AddItem(domain.WorkItem{Title: "二", Status: domain.ItemInbox})
	tt := ui.NewTester(app.View, 1100, 720)

	if !tt.HasText("收件箱 2") {
		t.Fatalf("状态栏应显示「收件箱 2」：%q", tt.Texts())
	}
	if !tt.HasText("2") {
		t.Errorf("图标栏徽标应显示数字 2：%q", tt.Texts())
	}
	for _, it := range s.Items() {
		app.archiveItem(it.ID)
	}
	tt.Frame()
	texts := strings.Join(tt.Texts(), "|")
	if strings.Contains(texts, "收件箱 2") {
		t.Errorf("清零后不应再显示收件箱计数：%s", texts)
	}
}

// TestWorkbenchPaletteCapture 验证命令面板无命中时首条是「捕捉到收件箱」，
// 回车直接建条且不跳页（产品稿 §6.1 第 12 条）。
func TestWorkbenchPaletteCapture(t *testing.T) {
	app, s, _ := workbenchApp(t)
	before := app.router.Path()
	tt := ui.NewTester(app.View, 1100, 720)

	tt.Key(ui.Cmd, ui.KeyK)
	tt.Type("回电话")
	if !tt.HasText("捕捉到收件箱：「回电话」") {
		t.Fatalf("无命中时首条应为捕捉到收件箱：%q", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if app.paletteCtl.State().Open {
		t.Error("回车后命令面板应关闭")
	}
	items := s.Items()
	if len(items) != 1 || items[0].Title != "回电话" || items[0].Status != domain.ItemInbox {
		t.Fatalf("应直接建一条待整理条目：%+v", items)
	}
	if got := app.router.Path(); got != before {
		t.Errorf("捕捉不应跳页：%q → %q", before, got)
	}
}

// TestWorkbenchNotesAutosave 验证笔记编辑器的自动保存：输入后置脏并显示「未保存…」，
// 静置 500ms 后落盘成一条新笔记（产品稿 §6.1 第 10 条与 §7.2 第 10 步）。
func TestWorkbenchNotesAutosave(t *testing.T) {
	app, s, _ := workbenchApp(t)
	app.openWorkbench(pathNotes)
	tt := ui.NewTester(app.View, 1100, 720)
	if !tt.HasText("还没有笔记") {
		t.Fatalf("没有笔记时应显示空态：%q", tt.Texts())
	}
	if err := tt.Click("新建笔记"); err != nil {
		t.Fatalf("点新建笔记：%v", err)
	}
	tt.Frame()
	if err := tt.Click("笔记标题"); err != nil {
		t.Fatalf("点标题输入框：%v", err)
	}
	tt.Type("部署列表的想法")
	tt.Frame()
	if !app.workCtl.Notes.Dirty {
		t.Fatal("输入后草稿应置脏")
	}
	if !tt.HasText("未保存…") {
		t.Errorf("脏草稿时页头应显示未保存：%q", tt.Texts())
	}
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	if len(s.Notes()) != 1 || s.Notes()[0].Title != "部署列表的想法" {
		t.Fatalf("静置 500ms 后应保存成一条新笔记：%+v", s.Notes())
	}
	if app.workCtl.Notes.Dirty {
		t.Error("保存后不应再是脏草稿")
	}
	if !tt.HasText("部署列表的想法") {
		t.Errorf("笔记列表应出现新笔记：%q", tt.Texts())
	}
}

// TestWorkbenchReviewSaveAndStats 验证回顾页的统计与「完成本次回顾」落盘：
// 完成过的条目计入完成数，小结与数字一起保存，同一天再点一次覆盖（不新增）。
func TestWorkbenchReviewSaveAndStats(t *testing.T) {
	app, s, _ := workbenchApp(t)
	today := workstate.TodayStr()
	now := time.Now()
	s.AddItem(domain.WorkItem{Title: "交电费", Status: domain.ItemDone, DueOn: today,
		CreatedAt: now, CompletedAt: now})
	app.openWorkbench(pathReview)
	tt := ui.NewTester(app.View, 1100, 720)

	if !tt.HasText("每日完成") {
		t.Fatalf("有完成的条目时应画柱形图：%q", tt.Texts())
	}
	if !tt.HasText("完成") || !tt.HasText("收件箱剩余") {
		t.Errorf("侧栏应有四项读数：%q", tt.Texts())
	}
	if err := tt.Click("完成本次回顾"); err != nil {
		t.Fatalf("点完成本次回顾：%v", err)
	}
	tt.Frame()
	if reviews := s.Reviews(); len(reviews) != 1 || reviews[0].DoneCount != 1 {
		t.Fatalf("应保存一条回顾记录：%+v", reviews)
	}
	if !tt.HasText("已回顾 · 今天") {
		t.Errorf("回顾完成后页头按钮应变为已回顾：%q", tt.Texts())
	}
	// 同日再点一次：覆盖而不是新增。
	app.saveReview(workstate.Stats(s.Items(), s.Notes(), today, today, today, false), today)
	if reviews := s.Reviews(); len(reviews) != 1 {
		t.Errorf("同一天应覆盖而不是新增：%d 条", len(reviews))
	}
}

// TestWorkbenchShortcutDoesNotStealProjectTabs 验证 ⌘1 在工作台是「今日」、
// 在项目页仍是「概览」页签（同键不串）。
func TestWorkbenchShortcutDoesNotStealProjectTabs(t *testing.T) {
	app, s, _ := workbenchApp(t)
	app.workCtl.Today.Date = workstate.TodayStr()
	tt := ui.NewTester(app.View, 1100, 720)

	app.openWorkbench(pathInbox)
	tt.Frame()
	tt.Key(ui.Cmd, ui.Key1)
	tt.Frame()
	if got := app.router.Path(); got != pathToday {
		t.Fatalf("工作台里 ⌘1 应回到今日页，得到 %q", got)
	}
	app.AddProject(mkProject(t, "demo"))
	pid := s.Projects()[0].ID
	app.router.Replace(projectRoute(pid, tabNames[1]))
	tt.Frame()
	tt.Key(ui.Cmd, ui.Key1)
	tt.Frame()
	if got, want := app.router.Path(), projectRoute(pid, tabNames[0]); got != want {
		t.Errorf("项目页里 ⌘1 仍应切到概览 %q，得到 %q", want, got)
	}
}

// TestWorkbenchRailOrderAndOldLabels 验证图标栏顺序：工作台四项在前，工具箱三项在后，
// 三项旧 label 逐字不变（产品稿 §6.1 第 4 条与 §7.2 回归防线）。
func TestWorkbenchRailOrderAndOldLabels(t *testing.T) {
	_, _, tt := workbenchApp(t)
	y := func(label string) float32 {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("图标栏应出现 %q：%q", label, tt.Texts())
		}
		return r.Y
	}
	prev := y("切换到今日")
	for _, label := range []string{"切换到收件箱", "切换到笔记", "切换到回顾",
		"切换到项目", "切换到服务器", "切换到账号", "打开命令面板"} {
		cur := y(label)
		if cur <= prev {
			t.Errorf("图标栏顺序应为 今日 → 收件箱 → 笔记 → 回顾 → 项目 → 服务器 → 账号 → 搜索：%q 的 Y=%v 未大于上一项 %v",
				label, cur, prev)
		}
		prev = cur
	}
}

// TestWorkbenchSidebarDispatch 验证模块侧栏按路径分派到四页各自的侧栏：
// 四页分别出现专属文案（日期导航 / 搜索收件箱 / 搜索笔记 / 回顾分段）。
func TestWorkbenchSidebarDispatch(t *testing.T) {
	app, _, tt := workbenchApp(t)
	cases := []struct {
		path string
		want string
	}{
		{pathToday, "前一天"},
		{pathInbox, "待整理"},
		{pathNotes, "搜索笔记"},
		{pathReview, "收件箱剩余"},
	}
	for _, tc := range cases {
		app.openWorkbench(tc.path)
		tt.Frame()
		if !tt.HasText(tc.want) {
			t.Errorf("%s 的侧栏应出现 %q：%q", tc.path, tc.want, tt.Texts())
		}
		if got := app.currentModule(); got != moduleWorkbench {
			t.Errorf("%s 应属于工作台模块，得到 %q", tc.path, got)
		}
	}
}

// TestWorkbenchOldModulesStillReachable 验证工作台引入后旧模块入口仍可用：
// 点「切换到项目」侧栏回到项目列表，点「切换到账号」回到账号模块（产品稿 §6.1 第 4 条）。
func TestWorkbenchOldModulesStillReachable(t *testing.T) {
	app, _, tt := workbenchApp(t)
	if err := tt.Click("切换到项目"); err != nil {
		t.Fatalf("点切换到项目：%v", err)
	}
	tt.Frame()
	if !tt.HasText("搜索项目") {
		t.Errorf("应回到项目侧栏：%q", tt.Texts())
	}
	if err := tt.Click("切换到账号"); err != nil {
		t.Fatalf("点切换到账号：%v", err)
	}
	tt.Frame()
	if got := moduleOf(app.router.Path()); got != moduleAccounts {
		t.Errorf("应切到账号模块，得到 %q（%s）", got, app.router.Path())
	}
}

// TestWorkbenchWelcomeOffersWorkbench 验证欢迎页新增「进入工作台」主 CTA，
// 同时保留「添加项目」与全部旧文案。
func TestWorkbenchWelcomeOffersWorkbench(t *testing.T) {
	app, _ := testApp(t, config{})
	tt := ui.NewTester(app.View, 900, 640)
	for _, want := range []string{"进入工作台", "添加项目", "本地项目", "远端服务器", "账号凭据", "云端备份"} {
		if !tt.HasText(want) {
			t.Errorf("欢迎页应保留 %q：%q", want, tt.Texts())
		}
	}
	if err := tt.Click("进入工作台"); err != nil {
		t.Fatalf("点进入工作台：%v", err)
	}
	tt.Frame()
	if got := app.router.Path(); got != pathToday {
		t.Errorf("应进入今日页 %q，得到 %q", pathToday, got)
	}
}

// TestWorkbenchArchivedSegmentRestore 验证收件箱「已归档」分段：归档一条后点侧栏
// 「已归档」分段，只见归档条目；详情提供「放回收件箱」，点击后条目回到待整理分段并提示。
func TestWorkbenchArchivedSegmentRestore(t *testing.T) {
	app, s, _ := workbenchApp(t)
	archivedID := s.AddItem(domain.WorkItem{Title: "读一篇排版的文章", Status: domain.ItemInbox}).ID
	s.AddItem(domain.WorkItem{Title: "续费域名", Status: domain.ItemInbox})
	app.archiveItem(archivedID)
	app.openWorkbench(pathInbox)
	app.workCtl.Inbox.Selected = ""
	tt := ui.NewTester(app.View, 1100, 720)

	// 用户路径：点侧栏分段切到「已归档」，而不是直接改状态字段。
	if err := tt.Click("已归档"); err != nil {
		t.Fatalf("点已归档分段：%v", err)
	}
	tt.Frame()
	if app.workCtl.Inbox.Filter != workstate.InboxFilterArchived {
		t.Fatalf("点已归档分段后应切到已归档，得到 %d", app.workCtl.Inbox.Filter)
	}
	if !tt.HasText("已归档 1") {
		t.Fatalf("已归档分段页头应显示计数：%q", tt.Texts())
	}
	if !tt.HasText("读一篇排版的文章") || !tt.HasText("放回收件箱") {
		t.Fatalf("已归档分段应列出条目并提供放回按钮：%q", tt.Texts())
	}
	if err := tt.Click("放回收件箱"); err != nil {
		t.Fatalf("点放回收件箱：%v", err)
	}
	tt.Frame()
	it, ok := s.ItemByID(archivedID)
	if !ok || it.Status != domain.ItemInbox || !it.ArchivedAt.IsZero() {
		t.Fatalf("放回后应回到待整理并清掉归档时间：%+v", it)
	}
	if !tt.HasText("已放回收件箱") {
		t.Errorf("应提示已放回收件箱：%q", tt.Texts())
	}
	// 点回「待整理」分段：应能看到放回的那条。
	if err := tt.Click("待整理"); err != nil {
		t.Fatalf("点待整理分段：%v", err)
	}
	tt.Frame()
	if app.workCtl.Inbox.Filter != workstate.InboxFilterOpen {
		t.Fatalf("点待整理分段后应切回待整理，得到 %d", app.workCtl.Inbox.Filter)
	}
	if !tt.HasText("待整理 2") || !tt.HasText("读一篇排版的文章") {
		t.Errorf("放回后待整理应为 2 条且列出放回的条目：%q", tt.Texts())
	}
}

// TestWorkbenchBulkArchiveChecked 验证收件箱批量归档：勾选两条后页头出现「归档所选（2）」，
// 点击把这两条一起归档、清空勾选，未勾选的一条留在待整理。
func TestWorkbenchBulkArchiveChecked(t *testing.T) {
	app, s, _ := workbenchApp(t)
	a := s.AddItem(domain.WorkItem{Title: "甲", Status: domain.ItemInbox}).ID
	b := s.AddItem(domain.WorkItem{Title: "乙", Status: domain.ItemInbox}).ID
	c := s.AddItem(domain.WorkItem{Title: "丙", Status: domain.ItemInbox}).ID
	app.openWorkbench(pathInbox)
	app.workCtl.Inbox.Selected = ""
	tt := ui.NewTester(app.View, 1100, 720)

	if err := tt.Click("勾选：甲"); err != nil {
		t.Fatalf("勾选甲：%v", err)
	}
	tt.Frame()
	if err := tt.Click("勾选：乙"); err != nil {
		t.Fatalf("勾选乙：%v", err)
	}
	tt.Frame()
	if !tt.HasText("归档所选（2）") {
		t.Fatalf("勾选两条后页头应出现批量的归档按钮：%q", tt.Texts())
	}
	if err := tt.Click("归档所选（2）"); err != nil {
		t.Fatalf("点归档所选：%v", err)
	}
	tt.Frame()
	if it, _ := s.ItemByID(a); it.Status != domain.ItemArchived {
		t.Errorf("甲应已归档：%+v", it)
	}
	if it, _ := s.ItemByID(b); it.Status != domain.ItemArchived {
		t.Errorf("乙应已归档：%+v", it)
	}
	if it, _ := s.ItemByID(c); it.Status != domain.ItemInbox {
		t.Errorf("未勾选的丙应留在待整理：%+v", it)
	}
	if len(app.workCtl.CheckedIDs(workstate.InboxItems(s.Items(), false))) != 0 {
		t.Error("批量归档后勾选应清空")
	}
	if !tt.HasText("已归档 2 条") {
		t.Errorf("应提示已归档 2 条：%q", tt.Texts())
	}
	// 空列表调用是安全的空操作。
	app.archiveChecked(nil)
	if got := len(workstate.InboxItems(s.Items(), true)); got != 2 {
		t.Errorf("空列表归档不应改动数据，已归档 %d 条", got)
	}
}

// TestWorkbenchKeyboardArchiveAndShortcuts 验证工作台键盘路径：⌘1–⌘4 切换四页，
// 收件箱里 ⌘↩ 安排、⌘⌫ 归档、⌘⇧M 转为笔记，今日页 ⌘↩ 完成选中项。
func TestWorkbenchKeyboardArchiveAndShortcuts(t *testing.T) {
	app, s, _ := workbenchApp(t)
	today := workstate.TodayStr()
	app.workCtl.Today.Date = today
	tt := ui.NewTester(app.View, 1100, 720)

	for _, tc := range []struct {
		key  ui.Key
		want string
	}{
		{ui.Key2, pathInbox},
		{ui.Key3, pathNotes},
		{ui.Key4, pathReview},
		{ui.Key1, pathToday},
	} {
		tt.Key(ui.Cmd, tc.key)
		tt.Frame()
		if got := app.router.Path(); got != tc.want {
			t.Fatalf("⌘ 切换应到 %q，得到 %q", tc.want, got)
		}
	}

	// 收件箱键盘三连：安排（⌘↩）→ 归档（⌘⌫）→ 转为笔记（⌘⇧M）。
	s.AddItem(domain.WorkItem{Title: "安排这条", Status: domain.ItemInbox})
	s.AddItem(domain.WorkItem{Title: "归档这条", Status: domain.ItemInbox})
	s.AddItem(domain.WorkItem{Title: "转笔记这条", Status: domain.ItemInbox})
	app.openWorkbench(pathInbox)
	app.workCtl.Inbox.Selected = ""
	tt.Frame()

	tt.Key(ui.Cmd, ui.KeyEnter)
	tt.Frame()
	if items := workstate.InboxItems(s.Items(), false); len(items) != 2 {
		t.Fatalf("⌘↩ 应把选中的第一条安排出去，剩 %d 条待整理", len(items))
	} else if items[0].Title != "归档这条" {
		t.Errorf("⌘↩ 应作用于选中的第一条，当前选中为 %q", items[0].Title)
	}
	tt.Key(ui.Cmd, ui.KeyBackspace)
	tt.Frame()
	if items := workstate.InboxItems(s.Items(), false); len(items) != 1 || items[0].Title != "转笔记这条" {
		t.Fatalf("⌘⌫ 应归档选中的一条：%+v", items)
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyM)
	tt.Frame()
	if items := workstate.InboxItems(s.Items(), false); len(items) != 0 {
		t.Errorf("⌘⇧M 应把最后一条转为笔记并移出收件箱：%+v", items)
	}
	if notes := s.Notes(); len(notes) != 1 || notes[0].Title != "转笔记这条" {
		t.Errorf("⌘⇧M 应新建一条同名笔记：%+v", notes)
	}

	// 今日页：⌘↩ 完成今日段里第一条未完成项（未选中时退回第一条）。
	app.openWorkbench(pathToday)
	app.workCtl.Today.Selected = ""
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyEnter)
	tt.Frame()
	done := 0
	for _, it := range s.Items() {
		if it.DueOn == today && it.Status == domain.ItemDone {
			done++
		}
	}
	if done != 1 {
		t.Errorf("今日页 ⌘↩ 应完成一条今日待办，实际完成 %d 条", done)
	}
	if !tt.HasText("今日 1 / 1 完成") {
		t.Errorf("完成后今日进度应为 1 / 1：%q", tt.Texts())
	}

	// 今日页：⌘⌫ 归档选中的条目（优先 Today.Selected，没有选中时退回今日段第一条）。
	archived := s.AddItem(domain.WorkItem{Title: "归档这条今日待办", Status: domain.ItemOpen, DueOn: today}).ID
	app.workCtl.Today.Selected = archived
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyBackspace)
	tt.Frame()
	it, ok := s.ItemByID(archived)
	if !ok || it.Status != domain.ItemArchived || it.ArchivedAt.IsZero() {
		t.Fatalf("今日页 ⌘⌫ 应归档选中项：%+v", it)
	}
	if !tt.HasText("已归档") {
		t.Errorf("归档后应提示已归档：%q", tt.Texts())
	}
	// 已归档的条目不再出现在今日段，今日进度回到 1 / 1。
	if !tt.HasText("今日 1 / 1 完成") {
		t.Errorf("归档后今日进度应仍为 1 / 1：%q", tt.Texts())
	}
}

// notesMDApp 构造只打开笔记页的应用，并预置一条带 Markdown 结构的笔记。
func notesMDApp(t *testing.T) (*App, *storage.Store, *ui.Tester) {
	t.Helper()
	app, s, _ := workbenchApp(t)
	app.store.AddNote(domain.Note{
		ID:        "n-md",
		Title:     "部署清单",
		Body:      "# 标题\n\n- 先备份\n- 再部署\n\n| 列一 | 列二 |\n|---|---|\n| 值一 | 值二 |\n\n```go\nfunc main() {}\n```\n\n参考 [Go 官网](https://go.dev) 的文档",
		UpdatedAt: time.Now(),
	})
	app.openWorkbench(pathNotes)
	tt := ui.NewTester(app.View, 1100, 720)
	return app, s, tt
}

// TestWorkbenchNoteMarkdownPreview 验证笔记的 Markdown 预览：默认编辑态可输入，
// 切换后渲染出标题 / 列表 / 表格 / 代码块且不出现 Markdown 原文记号，
// 预览态没有正文 TextArea（点不到「笔记正文」），⌘E 与按钮都能来回切换且原文不变。
func TestWorkbenchNoteMarkdownPreview(t *testing.T) {
	app, s, tt := notesMDApp(t)
	st := &app.workCtl.Notes
	if st.Mode != workstate.NoteModeEdit {
		t.Fatalf("默认应为编辑态，得到 %d", st.Mode)
	}
	if !tt.HasText("预览") {
		t.Fatalf("编辑态应有「预览」切换按钮：%q", tt.Texts())
	}
	// 编辑态可输入。
	if err := tt.Click("笔记正文"); err != nil {
		t.Fatalf("编辑态应能聚焦正文：%v", err)
	}
	tt.Type("\n\n补充一行")
	tt.Frame()
	if !st.Dirty {
		t.Fatal("编辑正文后草稿应置脏")
	}
	// 切到预览：先把草稿落盘，再渲染正文（含刚输入的内容）。
	if err := tt.Click("预览"); err != nil {
		t.Fatalf("点预览：%v", err)
	}
	tt.Frame()
	if st.Mode != workstate.NoteModePreview {
		t.Fatalf("点预览后应进入预览态，得到 %d", st.Mode)
	}
	if st.Dirty {
		t.Error("切进预览前应先保存草稿")
	}
	if !tt.HasText("已保存") {
		t.Errorf("切进预览后页头应显示已保存：%q", tt.Texts())
	}
	// 渲染出块，原文记号不出现。
	if !tt.HasText("部署清单") || !tt.HasText("先备份") || !tt.HasText("再部署") ||
		!tt.HasText("值一") || !tt.HasText("func main() {}") || !tt.HasText("补充一行") {
		t.Errorf("预览应渲染出正文内容：%q", tt.Texts())
	}
	for _, raw := range []string{"## ", "```", "| ---", "- 先备份"} {
		if tt.HasText(raw) {
			t.Errorf("预览不应出现 Markdown 原文记号 %q：%q", raw, tt.Texts())
		}
	}
	// 预览态没有正文输入框。
	if err := tt.Click("笔记正文"); err == nil {
		t.Error("预览态不应有「笔记正文」输入框")
	}
	if !tt.HasText("编辑") {
		t.Errorf("预览态切换按钮应显示「编辑」：%q", tt.Texts())
	}
	// ⌘E 切回编辑：原文不变、不重复落盘、不产生新笔记。
	saved := s.Notes()[0].Body
	saveAt := st.SaveAt
	tt.Key(ui.Cmd, ui.KeyE)
	tt.Frame()
	if st.Mode != workstate.NoteModeEdit {
		t.Fatalf("⌘E 应切回编辑态，得到 %d", st.Mode)
	}
	if st.Body != saved {
		t.Errorf("切换模式不应改动正文：%q", st.Body)
	}
	if !st.SaveAt.Equal(saveAt) {
		t.Error("没有改动时来回切换不应重新保存")
	}
	if len(s.Notes()) != 1 {
		t.Errorf("来回切换不应产生新笔记：%d 条", len(s.Notes()))
	}
	// 焦点交接：回到编辑态焦点落在正文框。
	if !tt.Focused("笔记正文") {
		t.Errorf("从预览切回编辑后焦点应在正文框：%q", tt.Texts())
	}
}

// TestWorkbenchNotePreviewEmptyBody 验证空正文笔记的预览：显示一行灰色提示，
// 不产生脏数据、不新建笔记。
func TestWorkbenchNotePreviewEmptyBody(t *testing.T) {
	app, s, _ := workbenchApp(t)
	app.openWorkbench(pathNotes)
	tt := ui.NewTester(app.View, 1100, 720)
	if err := tt.Click("新建笔记"); err != nil {
		t.Fatalf("点新建笔记：%v", err)
	}
	tt.Frame()
	if err := tt.Click("预览"); err != nil {
		t.Fatalf("点预览：%v", err)
	}
	tt.Frame()
	if !tt.HasText("这条笔记还没有正文，切回编辑写点什么") {
		t.Errorf("空正文预览应显示提示：%q", tt.Texts())
	}
	if len(s.Notes()) != 0 {
		t.Errorf("空新笔记预览不应产生笔记：%d 条", len(s.Notes()))
	}
	if app.workCtl.Notes.Dirty {
		t.Error("空新笔记预览不应产生脏数据")
	}
	// 新建笔记回到编辑态：切到预览后再点「新建笔记」应离开预览态。
	if err := tt.Click("编辑"); err != nil {
		t.Fatalf("点编辑：%v", err)
	}
	tt.Frame()
	if app.workCtl.Notes.Mode != workstate.NoteModeEdit {
		t.Fatalf("点编辑后应回到编辑态：%d", app.workCtl.Notes.Mode)
	}
	// 已有笔记时页头出现「新建笔记」：在预览态点它应回到编辑态。
	s.AddNote(domain.Note{Title: "已有笔记", Body: "# 标题", UpdatedAt: time.Now()})
	tt.Frame()
	app.workCtl.Notes.Mode = workstate.NoteModePreview
	tt.Frame()
	if err := tt.Click("新建笔记"); err != nil {
		t.Fatalf("点新建笔记：%v", err)
	}
	tt.Frame()
	if app.workCtl.Notes.Mode != workstate.NoteModeEdit {
		t.Errorf("新建笔记应回到编辑态：%d", app.workCtl.Notes.Mode)
	}
}

// TestWorkbenchNotePreviewAcrossNotes 验证预览模式跨笔记沿用、删除后回到编辑态，
// 且预览态下切笔记不崩溃。
func TestWorkbenchNotePreviewAcrossNotes(t *testing.T) {
	app, s, _ := notesMDApp(t)
	st := &app.workCtl.Notes
	tt := ui.NewTester(app.View, 1100, 720)
	// 切到预览态。
	tt.Key(ui.Cmd, ui.KeyE)
	tt.Frame()
	if st.Mode != workstate.NoteModePreview {
		t.Fatalf("⌘E 应进入预览态：%d", st.Mode)
	}
	// 再建一条笔记，点列表里的另一条：模式沿用预览。
	second := s.AddNote(domain.Note{Title: "第二条", Body: "- 条目", UpdatedAt: time.Now()})
	tt.Frame()
	if err := tt.Click("第二条"); err != nil {
		t.Fatalf("点列表里的第二条：%v", err)
	}
	tt.Frame()
	if st.DraftFor != second.ID {
		t.Fatalf("应切到第二条笔记：%q", st.DraftFor)
	}
	if st.Mode != workstate.NoteModePreview {
		t.Errorf("切换笔记应沿用预览模式：%d", st.Mode)
	}
	if !tt.HasText("条目") {
		t.Errorf("预览应渲染第二条笔记的正文：%q", tt.Texts())
	}
	// 删除当前笔记：回到编辑态，不崩溃。
	app.deleteNote(second.ID)
	tt.Frame()
	if st.Mode != workstate.NoteModeEdit {
		t.Errorf("删除当前笔记后应回到编辑态：%d", st.Mode)
	}
	if len(s.Notes()) != 1 {
		t.Errorf("应剩一条笔记：%d", len(s.Notes()))
	}
}

// TestWorkbenchNotePreviewLinks 验证预览里的链接：http/https 走 App 的打开通道，
// javascript: 等不安全协议被忽略。
func TestWorkbenchNotePreviewLinks(t *testing.T) {
	app, _, _ := notesMDApp(t)
	opener := app.opener.(*fakeOpener)
	tt := ui.NewTester(app.View, 1100, 720)
	tt.Key(ui.Cmd, ui.KeyE)
	tt.Frame()
	if err := tt.Click("Go 官网"); err != nil {
		t.Fatalf("点预览里的链接：%v", err)
	}
	if len(opener.calls) != 1 || opener.calls[0] != "url:https://go.dev" {
		t.Fatalf("http 链接应走系统浏览器打开：%v", opener.calls)
	}
	// 不安全协议：不打开、不报错。
	// 备注：编辑器草稿优先于存储，直接改草稿正文后重新渲染即可。
	app.workCtl.Notes.Body = "[坏链接](javascript:alert(1)) [本地的](file:///etc/passwd)"
	tt.Frame()
	for _, name := range []string{"坏链接", "本地的"} {
		if err := tt.Click(name); err != nil {
			t.Fatalf("点链接 %q：%v", name, err)
		}
	}
	if len(opener.calls) != 1 {
		t.Errorf("不安全协议不应被打开：%v", opener.calls)
	}
}

// TestWorkbenchNoteTitleStripsMarkdown 验证笔记列表标题为空时回落正文首行会剥掉
// Markdown 结构记号，并跳过围栏与表格分隔行。
func TestWorkbenchNoteTitleStripsMarkdown(t *testing.T) {
	app, s, _ := workbenchApp(t)
	s.AddNote(domain.Note{Title: "", Body: "# 部署清单\n\n- 先备份", UpdatedAt: time.Now()})
	s.AddNote(domain.Note{Title: "", Body: "```go\nfunc main() {}\n```\n\n## 真标题", UpdatedAt: time.Now().Add(time.Second)})
	app.openWorkbench(pathNotes)
	tt := ui.NewTester(app.View, 1100, 720)
	_ = tt
	if !tt.HasText("部署清单") {
		t.Errorf("标题应剥离 # 记号：%q", tt.Texts())
	}
	if !tt.HasText("真标题") {
		t.Errorf("标题应跳过代码围栏取后续标题：%q", tt.Texts())
	}
	if tt.HasText("# 部署清单") || tt.HasText("## 真标题") {
		t.Errorf("列表标题不应带 Markdown 记号：%q", tt.Texts())
	}
}

// TestWorkbenchNoteOverflowToggle 验证溢出菜单里也有「预览 Markdown / 返回编辑」，
// 选中后与按钮、⌘E 等价；菜单保留「删除当前笔记」。
func TestWorkbenchNoteOverflowToggle(t *testing.T) {
	app, s, _ := notesMDApp(t)
	st := &app.workCtl.Notes
	tt := ui.NewTester(app.View, 1100, 720)
	if err := tt.Click("更多笔记操作"); err != nil {
		t.Fatalf("打开更多笔记操作：%v", err)
	}
	if err := tt.ChooseMenuItem("预览 Markdown"); err != nil {
		t.Fatalf("点预览 Markdown：%v", err)
	}
	tt.Frame()
	if st.Mode != workstate.NoteModePreview {
		t.Fatalf("菜单里的「预览 Markdown」应进入预览态：%d", st.Mode)
	}
	if !tt.HasText("先备份") {
		t.Errorf("预览应渲染正文：%q", tt.Texts())
	}
	if err := tt.Click("更多笔记操作"); err != nil {
		t.Fatalf("再次打开更多笔记操作：%v", err)
	}
	if err := tt.ChooseMenuItem("返回编辑"); err != nil {
		t.Fatalf("点返回编辑：%v", err)
	}
	tt.Frame()
	if st.Mode != workstate.NoteModeEdit {
		t.Errorf("菜单里的「返回编辑」应回到编辑态：%d", st.Mode)
	}
	if len(s.Notes()) != 1 {
		t.Errorf("来回切换不应增删笔记：%d", len(s.Notes()))
	}
}

// TestWorkbenchNotePreviewDoesNotTouchStore 验证预览是只读动作：来回切换不发写盘、
// 不改存储字段、不新增存储键。
func TestWorkbenchNotePreviewDoesNotTouchStore(t *testing.T) {
	app, s, _ := notesMDApp(t)
	tt := ui.NewTester(app.View, 1100, 720)
	before := s.Notes()[0]
	for i := 0; i < 4; i++ {
		tt.Key(ui.Cmd, ui.KeyE)
		tt.Frame()
	}
	after := s.Notes()[0]
	if before.Title != after.Title || before.Body != after.Body || before.ProjectID != after.ProjectID ||
		!before.UpdatedAt.Equal(after.UpdatedAt) {
		t.Errorf("预览切换不应改动存储里的笔记：前 %+v 后 %+v", before, after)
	}
	if app.workCtl.Notes.Dirty {
		t.Error("预览切换后不应有脏草稿")
	}
}
