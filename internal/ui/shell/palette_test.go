// 文件：palette_test.go
// 功能：命令面板的单元测试：纯排序逻辑（匹配档位、同档时间排序、空查询、分组与截断），
//       以及面板本身的交互（⌘K 打开、回车执行、↑↓ 移动、esc 关闭、无结果创建入口、⌘F 聚焦）。
// 作者：Portal
// 日期：2026-11-06

package shell

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	palettepage "cc.banmao.portal/portal/internal/ui/pages/palette"
	palettestate "cc.banmao.portal/portal/internal/ui/palettestate"
)

// paletteCandidateAt 构造一条带最近使用时间的候选，便于写同档排序用例。
//
// 参数：
//   - id：候选标识；
//   - category：分组标题；
//   - title：主文本；
//   - minutes：距基准时间的分钟数，越大越新。
//
// 返回：候选。
func paletteCandidateAt(id, category, title string, minutes int) palettestate.Candidate {
	base := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	return palettestate.Candidate{
		ID:       id,
		Category: category,
		Title:    title,
		UsedAt:   base.Add(time.Duration(minutes) * time.Minute),
	}
}

// TestPaletteMatchScore 覆盖匹配档位：完全、前缀、包含、仅说明命中、仅正文命中与未命中。
func TestPaletteMatchScore(t *testing.T) {
	cases := []struct {
		name   string
		query  string
		title  string
		detail string
		body   string
		want   int
		wantOK bool
	}{
		{name: "完全匹配", query: "部署", title: "部署", want: 0, wantOK: true},
		{name: "前缀匹配", query: "部署", title: "部署到生产", want: 1, wantOK: true},
		{name: "包含匹配", query: "生产", title: "部署到生产", want: 2, wantOK: true},
		{name: "说明命中", query: "10.0.0.1", title: "生产 web", detail: "root@10.0.0.1", want: 3, wantOK: true},
		{name: "正文命中", query: "只读", title: "宝塔", body: "仅后台使用\n只读", want: 4, wantOK: true},
		{name: "说明优先于正文", query: "git", title: "项目", detail: "git@host", body: "git 备注", want: 3, wantOK: true},
		{name: "大小写不敏感", query: "GIT", title: "git 提交", want: 1, wantOK: true},
		{name: "查询与标题都去空白", query: "  git  ", title: " git 提交", want: 1, wantOK: true},
		{name: "未命中", query: "不存在", title: "生产 web", detail: "root@10.0.0.1", body: "只读", wantOK: false},
		{name: "空查询不过滤", query: "", title: "任意", want: 0, wantOK: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			score, ok := palettestate.MatchScore(palettestate.NormalizeText(tc.query), tc.title, tc.detail, tc.body)
			if ok != tc.wantOK {
				t.Fatalf("命中 = %v，期望 %v", ok, tc.wantOK)
			}
			if ok && score != tc.want {
				t.Fatalf("档位 = %d，期望 %d", score, tc.want)
			}
		})
	}
}

// TestRankPaletteOrdersByScore 验证完全匹配 > 前缀匹配 > 包含匹配；动作组排在实体组之前。
func TestRankPaletteOrdersByScore(t *testing.T) {
	candidates := []palettestate.Candidate{
		paletteCandidateAt("project:1", palettestate.GroupProject, "部署记录", 30),
		paletteCandidateAt("project:2", palettestate.GroupProject, "部署", 10),
		paletteCandidateAt("project:3", palettestate.GroupProject, "一键部署", 20),
		paletteCandidateAt("action:deploy", palettestate.GroupAction, "部署到生产", 0),
	}

	groups := palettestate.Rank("部署", candidates, palettestate.Limit)
	if len(groups) != 2 {
		t.Fatalf("应有 2 组，得到 %d", len(groups))
	}
	if groups[0].Title != palettestate.GroupAction || groups[1].Title != palettestate.GroupProject {
		t.Fatalf("分组顺序异常：%v / %v", groups[0].Title, groups[1].Title)
	}
	// 动作组先出（组内也是前缀匹配）；项目组内：完全匹配的「部署」、
	// 前缀匹配的「部署记录」、包含匹配的「一键部署」。
	want := []string{"部署到生产", "部署", "部署记录", "一键部署"}
	var got []string
	for _, hit := range palettestate.Flatten(groups) {
		got = append(got, hit.Candidate.Title)
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("排序 = %v，期望 %v", got, want)
	}
}

// TestRankPaletteTieBreaksByUsedAt 验证同档同分时按最近使用时间倒序。
func TestRankPaletteTieBreaksByUsedAt(t *testing.T) {
	candidates := []palettestate.Candidate{
		paletteCandidateAt("project:old", palettestate.GroupProject, "alpha 项目", 1),
		paletteCandidateAt("project:new", palettestate.GroupProject, "alpha 工具", 99),
		paletteCandidateAt("project:mid", palettestate.GroupProject, "alpha 服务", 50),
	}
	groups := palettestate.Rank("alpha", candidates, palettestate.Limit)
	var got []string
	for _, hit := range groups[0].Hits {
		got = append(got, hit.Candidate.ID)
	}
	want := []string{"project:new", "project:mid", "project:old"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("同档排序 = %v，期望 %v", got, want)
	}
}

// TestRankPaletteEmptyQueryReturnsRecent 验证空查询返回全部候选、按最近使用时间倒序。
func TestRankPaletteEmptyQueryReturnsRecent(t *testing.T) {
	candidates := []palettestate.Candidate{
		paletteCandidateAt("project:1", palettestate.GroupProject, "旧项目", 1),
		paletteCandidateAt("server:1", palettestate.GroupServer, "生产 web", 20),
		paletteCandidateAt("account:1", palettestate.GroupAccount, "宝塔", 10),
	}
	groups := palettestate.Rank("   ", candidates, palettestate.Limit)
	if len(groups) != 3 {
		t.Fatalf("应有 3 组，得到 %d", len(groups))
	}
	// 分组本身按固定顺序展示，组内按时间倒序，空查询下每组只有一条。
	if groups[0].Title != palettestate.GroupProject {
		t.Fatalf("首个分组 = %q，期望 %q", groups[0].Title, palettestate.GroupProject)
	}
	if groups[2].Hits[0].Candidate.Title != "宝塔" {
		t.Fatalf("账号组内容异常：%+v", groups[2].Hits)
	}
}

// TestRankPaletteLimitAndTotal 验证每组最多 limit 条，Total 保留截断前数量。
func TestRankPaletteLimitAndTotal(t *testing.T) {
	var candidates []palettestate.Candidate
	for i := 0; i < 8; i++ {
		candidates = append(candidates, paletteCandidateAt(
			"project:"+string(rune('a'+i)), palettestate.GroupProject, "项目 "+string(rune('a'+i)), i))
	}
	groups := palettestate.Rank("项目", candidates, palettestate.Limit)
	if len(groups) != 1 {
		t.Fatalf("应有 1 组，得到 %d", len(groups))
	}
	if len(groups[0].Hits) != palettestate.Limit {
		t.Fatalf("截断后条数 = %d，期望 %d", len(groups[0].Hits), palettestate.Limit)
	}
	if groups[0].Total != 8 {
		t.Fatalf("Total = %d，期望 8", groups[0].Total)
	}
	// 不传 limit 时不截断。
	if all := palettestate.Rank("项目", candidates, 0); len(all[0].Hits) != 8 {
		t.Fatalf("limit=0 时应返回全部 8 条，得到 %d", len(all[0].Hits))
	}
}

// TestRankPaletteUnknownCategory 验证未列入固定顺序的分组排在最后。
func TestRankPaletteUnknownCategory(t *testing.T) {
	candidates := []palettestate.Candidate{
		{ID: "doc:1", Category: "文档", Title: "部署说明"},
		paletteCandidateAt("project:1", palettestate.GroupProject, "部署脚本", 0),
	}
	groups := palettestate.Rank("部署", candidates, palettestate.Limit)
	if len(groups) != 2 || groups[1].Title != "文档" {
		t.Fatalf("未知分组应排在最后：%+v", groups)
	}
}

// TestRankPaletteLongQueryNoMatch 验证超长查询不命中时返回空结果（由界面给创建入口）。
func TestRankPaletteLongQueryNoMatch(t *testing.T) {
	candidates := []palettestate.Candidate{
		paletteCandidateAt("project:1", palettestate.GroupProject, "demo-app", 1),
		paletteCandidateAt("action:new", palettestate.GroupAction, "新建项目", 0),
	}
	long := strings.Repeat("很长的查询词", 32)
	if groups := palettestate.Rank(long, candidates, palettestate.Limit); len(groups) != 0 {
		t.Fatalf("超长查询不应命中：%+v", groups)
	}
}

// TestPaletteFlatten 验证摊平后的顺序与分组展示顺序一致。
func TestPaletteFlatten(t *testing.T) {
	candidates := []palettestate.Candidate{
		paletteCandidateAt("project:1", palettestate.GroupProject, "部署一", 2),
		paletteCandidateAt("project:2", palettestate.GroupProject, "部署二", 1),
		paletteCandidateAt("action:1", palettestate.GroupAction, "部署三", 0),
	}
	flat := palettestate.Flatten(palettestate.Rank("部署", candidates, palettestate.Limit))
	var got []string
	for _, hit := range flat {
		got = append(got, hit.Candidate.ID)
	}
	if strings.Join(got, ",") != "action:1,project:1,project:2" {
		t.Fatalf("摊平顺序 = %v", got)
	}
}

// TestRankPaletteStableTieBreak 验证同档同时间时按标题、再按标识排序，结果不会逐帧抖动。
func TestRankPaletteStableTieBreak(t *testing.T) {
	candidates := []palettestate.Candidate{
		{ID: "project:c", Category: palettestate.GroupProject, Title: "beta"},
		{ID: "project:b", Category: palettestate.GroupProject, Title: "alpha"},
		{ID: "project:a", Category: palettestate.GroupProject, Title: "alpha"},
	}
	groups := palettestate.Rank("", candidates, 0)
	var got []string
	for _, hit := range groups[0].Hits {
		got = append(got, hit.Candidate.ID)
	}
	if want := "project:a,project:b,project:c"; strings.Join(got, ",") != want {
		t.Fatalf("稳定排序 = %v，期望 %s", got, want)
	}
}

// TestCommandPaletteOpensAndNavigates 验证 ⌘K 打开面板、输入过滤、回车跳到命中的项目。
func TestCommandPaletteOpensAndNavigates(t *testing.T) {
	app, s := testApp(t, config{})
	app.AddProject(mkProject(t, "alpha-app"))
	alpha := s.Projects()[0].ID
	app.AddProject(mkProject(t, "beta-app"))
	tt := ui.NewTester(app.View, 900, 640)

	tt.Key(ui.Cmd, ui.KeyK)
	if !app.paletteCtl.State().Open {
		t.Fatal("⌘K 应打开命令面板")
	}
	tt.Type("alpha")
	if !tt.HasText("alpha-app") {
		t.Fatalf("结果里应有 alpha-app：%q", tt.Texts())
	}
	// 侧栏里也有项目名，命中范围只看面板自己的结果序列。
	flat := app.paletteCtl.FlatHits()
	if len(flat) != 1 || flat[0].Candidate.Title != "alpha-app" {
		t.Fatalf("面板结果应只剩 alpha-app：%+v", flat)
	}

	tt.Key(0, ui.KeyEnter)
	if app.paletteCtl.State().Open {
		t.Error("回车执行后应关闭面板")
	}
	if got, want := app.router.Path(), projectRoute(alpha, "overview"); got != want {
		t.Errorf("路由 = %q，期望 %q", got, want)
	}
}

// TestCommandPaletteEscCloses 验证 esc 关闭面板。
func TestCommandPaletteEscCloses(t *testing.T) {
	app, _ := testApp(t, config{})
	tt := ui.NewTester(app.View, 900, 640)
	tt.Key(ui.Cmd, ui.KeyK)
	if !app.paletteCtl.State().Open {
		t.Fatal("⌘K 应打开命令面板")
	}
	tt.Key(0, ui.KeyEscape)
	if app.paletteCtl.State().Open {
		t.Error("esc 应关闭命令面板")
	}
}

// TestCommandPaletteArrowMovesCursor 验证 ↑↓ 在结果间移动选中项。
func TestCommandPaletteArrowMovesCursor(t *testing.T) {
	app, _ := testApp(t, config{})
	app.AddProject(mkProject(t, "alpha-app"))
	tt := ui.NewTester(app.View, 900, 640)
	tt.Key(ui.Cmd, ui.KeyK)

	if app.paletteCtl.State().Cursor != 0 {
		t.Fatalf("打开时应选中第一条，得到 %d", app.paletteCtl.State().Cursor)
	}
	tt.Key(0, ui.KeyDown)
	if app.paletteCtl.State().Cursor != 1 {
		t.Errorf("↓ 后光标应到 1，得到 %d", app.paletteCtl.State().Cursor)
	}
	tt.Key(0, ui.KeyUp)
	if app.paletteCtl.State().Cursor != 0 {
		t.Errorf("↑ 后光标应回到 0，得到 %d", app.paletteCtl.State().Cursor)
	}
}

// TestCommandPaletteEmptyOffersCreate 验证无结果时给出创建入口，回车直接建任务。
func TestCommandPaletteEmptyOffersCreate(t *testing.T) {
	app, _ := testApp(t, config{})
	pid := func() string {
		app.AddProject(mkProject(t, "alpha-app"))
		return app.currentProjectID()
	}()
	tt := ui.NewTester(app.View, 900, 640)
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Type("没有这个项目")

	if !tt.HasText("没有匹配的结果") || !tt.HasText("新建项目…") {
		t.Fatalf("空结果应给创建入口：%q", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	edit := app.taskCtl.StateOf(pid).Edit
	if edit == nil || edit.Name != "没有这个项目" {
		t.Fatalf("回车应把输入内容做成新任务：%+v", edit)
	}
}

// TestCommandPaletteRunsAction 验证动作类结果回车后执行（这里打开设置窗口）。
func TestCommandPaletteRunsAction(t *testing.T) {
	app, _ := testApp(t, config{})
	opened := 0
	app.openSettings = func() {
		opened++
		app.settingsOpen = true
	}
	tt := ui.NewTester(app.View, 900, 640)
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Type("设置")
	if !tt.HasText("打开设置…") {
		t.Fatalf("结果里应有「打开设置…」：%q", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	if opened != 1 || !app.settingsOpen {
		t.Errorf("回车应打开设置窗口：opened=%d settingsOpen=%v", opened, app.settingsOpen)
	}
}

// TestCommandPaletteShowsViewAll 验证某组超过上限时显示「查看全部（N）」，结果只渲染 5 条。
func TestCommandPaletteShowsViewAll(t *testing.T) {
	app, _ := testApp(t, config{})
	for i := 0; i < 7; i++ {
		app.AddProject(mkProject(t, fmt.Sprintf("project-%d", i)))
	}
	tt := ui.NewTester(app.View, 900, 640)
	tt.Key(ui.Cmd, ui.KeyK)

	if !tt.HasText("查看全部（7）") {
		t.Fatalf("项目组应提示「查看全部（7）」：%q", tt.Texts())
	}
	var projects int
	for _, hit := range app.paletteCtl.FlatHits() {
		if hit.Candidate.Category == palettestate.GroupProject {
			projects++
		}
	}
	if projects != palettestate.Limit {
		t.Errorf("项目组应截断到 %d 条，得到 %d", palettestate.Limit, projects)
	}
}

// TestCommandPaletteCmdEnterKeepsOpen 验证 ⌘↵ 执行后保留面板并清空查询（连续操作）。
func TestCommandPaletteCmdEnterKeepsOpen(t *testing.T) {
	app, s := testApp(t, config{})
	app.AddProject(mkProject(t, "alpha-app"))
	alpha := s.Projects()[0].ID
	app.AddProject(mkProject(t, "beta-app"))
	tt := ui.NewTester(app.View, 900, 640)

	tt.Key(ui.Cmd, ui.KeyK)
	tt.Type("alpha")
	tt.Key(ui.Cmd, ui.KeyEnter)
	if !app.paletteCtl.State().Open {
		t.Error("⌘↵ 执行后应保留面板")
	}
	if app.paletteCtl.State().Query != "" {
		t.Errorf("⌘↵ 执行后应清空查询，得到 %q", app.paletteCtl.State().Query)
	}
	if got, want := app.router.Path(), projectRoute(alpha, "overview"); got != want {
		t.Errorf("路由 = %q，期望 %q", got, want)
	}
}

// TestCommandPaletteGeometry 验证面板宽 560、顶边在窗口高度 18% 处（规格沿用设计方案）。
func TestCommandPaletteGeometry(t *testing.T) {
	app, _ := testApp(t, config{})
	tt := ui.NewTester(app.View, 900, 640)
	tt.Key(ui.Cmd, ui.KeyK)

	r, ok := tt.Find("命令面板")
	if !ok {
		t.Fatal("面板里应能找到带「命令面板」可访问名的输入框")
	}
	// 面板有 1px 描边，内容区比外框窄 2px。
	if r.W < palettepage.Width-2 || r.W > palettepage.Width {
		t.Errorf("面板宽度 = %.0f，期望约 %.0f", r.W, palettepage.Width)
	}
	wantTop := 640 * palettepage.TopRatio
	if r.Y < wantTop-2 || r.Y > wantTop+2 {
		t.Errorf("面板顶边 = %.0f，期望约 %.0f", r.Y, wantTop)
	}
}

// TestRankPaletteBodyHitSnippet 验证正文命中的档位与片段：标题与说明都没命中时，
// 按正文匹配并截出命中词附近的片段。
func TestRankPaletteBodyHitSnippet(t *testing.T) {
	candidates := []palettestate.Candidate{{
		ID:       "project:1",
		Category: palettestate.GroupProject,
		Title:    "门户",
		Body:     "部署说明\n只读账号用于监控，不要用于发布",
	}}
	groups := palettestate.Rank("只读", candidates, palettestate.Limit)
	if len(groups) != 1 || len(groups[0].Hits) != 1 {
		t.Fatalf("应按正文命中 1 条：%+v", groups)
	}
	hit := groups[0].Hits[0]
	if hit.Score != palettestate.ScoreBody {
		t.Errorf("档位 = %d，期望正文档 %d", hit.Score, palettestate.ScoreBody)
	}
	if !strings.Contains(hit.Snippet, "只读") {
		t.Errorf("片段应包含命中词：%q", hit.Snippet)
	}
	if strings.Contains(hit.Snippet, "\n") {
		t.Errorf("片段里的换行应被压平：%q", hit.Snippet)
	}
}

// TestCommandPaletteSearchesTaskBody 验证按任务的环境变量等正文内容搜索：
// 命中后回车跳转到该项目的任务页。
func TestCommandPaletteSearchesTaskBody(t *testing.T) {
	app, pid := tasksTestApp(t, &fakeRunner{})
	tt := taskView(t, app, pid)
	if err := tt.Click("新建任务"); err != nil {
		t.Fatalf("点击新建任务：%v", err)
	}
	if err := tt.Click("名称"); err != nil {
		t.Fatalf("聚焦名称：%v", err)
	}
	tt.Type("开发服务")
	if err := tt.Click("命令"); err != nil {
		t.Fatalf("聚焦命令：%v", err)
	}
	tt.Type("npm run dev")
	app.taskCtl.StateOf(pid).EnvDraft = "PORT=3900"
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}

	tt.Key(ui.Cmd, ui.KeyK)
	tt.Type("PORT=3900")
	flat := app.paletteCtl.FlatHits()
	if len(flat) == 0 || !strings.HasPrefix(flat[0].Candidate.ID, "task:") {
		t.Fatalf("应命中任务候选：%+v", flat)
	}
	if title := flat[0].Candidate.Title; !strings.HasSuffix(title, " · 开发服务") {
		t.Errorf("任务标题应带项目前缀：%q", title)
	}
	if flat[0].Snippet == "" {
		t.Error("正文命中应带片段")
	}

	tt.Key(0, ui.KeyEnter)
	if got, want := app.router.Path(), projectRoute(pid, tabNames[1]); got != want {
		t.Errorf("回车后路由 = %q，期望任务页 %q", got, want)
	}
}

// TestSidebarSearchShortcut 验证 ⌘F 把焦点交给当前模块侧栏的过滤框。
func TestSidebarSearchShortcut(t *testing.T) {
	app, _ := testApp(t, config{})
	app.AddProject(mkProject(t, "alpha-app"))
	tt := ui.NewTester(app.View, 900, 640)

	tt.Key(ui.Cmd, ui.KeyF)
	tt.Type("alp")
	if app.navCtl.Project != "alp" {
		t.Errorf("⌘F 后输入应进入侧栏过滤框，得到 %q", app.navCtl.Project)
	}
}
