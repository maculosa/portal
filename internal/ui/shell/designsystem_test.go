// 文件：designsystem_test.go
// 功能：备注高度、脏标记与可访问性等界面行为的单元测试。
// 作者：Portal
// 日期：2026-11-05

package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	"testing"

	"github.com/egoist/mygo/ui"

	accpkg "cc.banmao.portal/portal/internal/ui/accountstate"
	"cc.banmao.portal/portal/internal/ui/exec"
	"cc.banmao.portal/portal/internal/ui/pages/runview"
)

// statesView 把一段内容包成可测的根视图（带上玻璃主题）。
func statesView(content func(c *ui.Context)) func(c *ui.Context) {
	return func(c *ui.Context) {
		applyGlassTheme(c)
		ui.Column(c).Fill().Children(func() { content(c) })
	}
}

// TestNotesAreaHeight 验证备注框高度随行数增长并夹在上下限内。
func TestNotesAreaHeight(t *testing.T) {
	cases := []struct {
		name string
		text string
		want float32
	}{
		{name: "空内容压下限", text: "", want: notesMinHeight},
		{name: "两行仍在下限内", text: "a\nb", want: notesMinHeight},
		{name: "随行数增长", text: "a\nb\nc\nd\ne\nf\ng", want: 7*notesLineHeight + notesPadding},
		{name: "超过上限被截", text: "a\nb\nc\nd\ne\nf\ng\nh\ni\nj\nk\nl\nm\nn\no\np", want: notesMaxHeight},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := notesAreaHeight(tc.text); got != tc.want {
				t.Errorf("高度应为 %.0f，得到 %.0f", tc.want, got)
			}
		})
	}
}

// TestAccountDraftDirty 验证账号脏标记：干净的副本算干净，新建与各类改动算脏。
func TestAccountDraftDirty(t *testing.T) {
	app, s := testApp(t, config{})
	cred := domain.Credential{ID: "c1", Account: "admin", Notes: "仅后台使用"}
	acc := s.AddAccount(domain.Account{ID: "a1", Name: "前台", URL: "admin.example.com", Credentials: []domain.Credential{cred}})

	draft := app.accountCtl.DraftOf(*acc)
	if app.accountCtl.DraftDirty(draft) {
		t.Fatalf("刚载入的草稿不应算改动：%+v", draft)
	}

	draft.Name = "管理后台"
	if !app.accountCtl.DraftDirty(draft) {
		t.Error("改服务名应算改动")
	}

	draft = app.accountCtl.DraftOf(*acc)
	draft.URL = "admin.example.com.cn"
	if !app.accountCtl.DraftDirty(draft) {
		t.Error("改域名应算改动")
	}

	draft = app.accountCtl.DraftOf(*acc)
	draft.Credentials[0].Account = "root"
	if !app.accountCtl.DraftDirty(draft) {
		t.Error("改凭据账号应算改动")
	}

	draft = app.accountCtl.DraftOf(*acc)
	draft.Credentials[0].Password = "pwd"
	if !app.accountCtl.DraftDirty(draft) {
		t.Error("待写入的密码应算改动")
	}

	draft = app.accountCtl.DraftOf(*acc)
	draft.Credentials = nil
	if !app.accountCtl.DraftDirty(draft) {
		t.Error("移除凭据应算改动")
	}

	draft = accpkg.NewDraft()
	if !app.accountCtl.DraftDirty(draft) {
		t.Error("新建账号应算改动")
	}
}

// TestOutputHiddenHintKeyboard 验证「已隐藏更早 N 行」提示是自绘可点行：
// 在 Tab 顺序里、回车能展开（改造前是只有鼠标能点的 Row）。
func TestOutputHiddenHintKeyboard(t *testing.T) {
	buf := exec.Buffer{
		Lines:   []string{"line 3", "line 4"},
		Archive: []string{"line 0", "line 1", "line 2"},
	}
	showHidden := false
	var list ui.ListState
	tt := ui.NewTester(statesView(func(c *ui.Context) {
		runview.OutputTextPanel(c, &buf, &list, &showHidden, buf.LinesSnapshot(), "任务输出")
	}), 720, 480)

	if !tt.HasText("已隐藏更早 3 行，点击展开") {
		t.Fatalf("应显示折叠提示：%q", tt.Texts())
	}
	// 提示排在列表之前，第一次 Tab 就落在它上面。
	tt.Key(0, ui.KeyTab)
	if !tt.Focused("展开更早的 3 行输出") {
		t.Fatal("折叠提示应能被 Tab 聚焦（自绘可点行要走 ButtonBase）")
	}
	tt.Key(0, ui.KeyEnter)
	if !showHidden {
		t.Error("回车应展开折叠的更早输出")
	}
	if tt.HasText("已隐藏更早 3 行，点击展开") {
		t.Error("展开后折叠提示应消失")
	}
}

// TestTagRemoveButtonKeyboard 验证标签上的 × 有可访问名、点击区域够大，
// 并且能 Tab 到、用空格移除。
func TestTagRemoveButtonKeyboard(t *testing.T) {
	app, s := testApp(t, config{})
	app.AddProject(mkProject(t, "chip"))
	p, _ := s.ByID(s.Projects()[0].ID)
	app.addTag(p, "go")
	tt := ui.NewTester(app.View, 900, 640)

	if err := tt.Click("编辑"); err != nil { // 标签的移除入口只在编辑态出现
		t.Fatalf("进入项目信息编辑态：%v", err)
	}
	r, ok := tt.Find("移除标签 go")
	if !ok {
		t.Fatal("标签移除按钮应有无障碍名「移除标签 go」")
	}
	if r.W < 18 || r.H < 18 {
		t.Errorf("移除按钮的点击区域应不小于 18×18，得到 %.0f×%.0f", r.W, r.H)
	}

	var reached bool
	for i := 0; i < 60 && !reached; i++ {
		tt.Key(0, ui.KeyTab)
		reached = tt.Focused("移除标签 go")
	}
	if !reached {
		t.Fatal("标签移除按钮应能通过 Tab 到达")
	}
	tt.Key(0, ui.KeySpace)
	if len(p.Tags) != 0 {
		t.Errorf("空格应移除该标签，得到 %v", p.Tags)
	}
}

// TestOwnerChipRemoveKeyboard 验证设置页归属的 × 与标签一致：
// 有可访问名、点击区域够大、可 Tab 到并用空格移除。
func TestOwnerChipRemoveKeyboard(t *testing.T) {
	app, tt := settingsApp(t)
	if !app.store.AddOwner("万利财务") {
		t.Fatal("预置归属失败")
	}
	openSettingsSection(t, tt, "资产归属")

	r, ok := tt.Find("移除归属 万利财务")
	if !ok {
		t.Fatal("归属移除按钮应有无障碍名「移除归属 万利财务」")
	}
	if r.W < 18 || r.H < 18 {
		t.Errorf("移除按钮的点击区域应不小于 18×18，得到 %.0f×%.0f", r.W, r.H)
	}

	var reached bool
	for i := 0; i < 60 && !reached; i++ {
		tt.Key(0, ui.KeyTab)
		reached = tt.Focused("移除归属 万利财务")
	}
	if !reached {
		t.Fatal("归属移除按钮应能通过 Tab 到达")
	}
	tt.Key(0, ui.KeySpace)
	if got := app.store.Owners(); len(got) != 0 {
		t.Errorf("空格应移除该归属，得到 %v", got)
	}
}

// newOutputTester 构建只渲染一行任务输出的测试视图，返回测试器与链接文案。
func newOutputTester(t *testing.T, line string) *ui.Tester {
	t.Helper()
	buf := &exec.Buffer{Lines: []string{line}}
	var list ui.ListState
	var showHidden bool
	return ui.NewTester(statesView(func(c *ui.Context) {
		runview.OutputTextPanel(c, buf, &list, &showHidden, buf.LinesSnapshot(), "任务输出")
	}), 720, 480)
}

// TestOutputLinkDoubleClick 验证任务输出里的链接：双击用默认浏览器打开，单击不触发。
func TestOutputLinkDoubleClick(t *testing.T) {
	const url = "http://localhost:3000"

	tt := newOutputTester(t, "  - Local: "+url)
	r, ok := tt.Find(url)
	if !ok {
		t.Fatalf("输出里应单独渲染链接文本：%q", tt.Texts())
	}
	x, y := r.X+r.W/2, r.Y+r.H/2
	tt.ClickAt(x, y)
	tt.ClickAt(x, y)
	if got := tt.OpenedURLs(); len(got) != 1 || got[0] != url {
		t.Fatalf("双击应打开一次链接：%v", got)
	}

	single := newOutputTester(t, "  - Local: "+url)
	r, ok = single.Find(url)
	if !ok {
		t.Fatalf("输出里应单独渲染链接文本：%q", single.Texts())
	}
	single.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	if got := single.OpenedURLs(); len(got) != 0 {
		t.Errorf("单击不应打开链接：%v", got)
	}
}
