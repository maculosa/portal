// 文件：designsystem_test.go
// 功能：视觉地基（栅格、三态、备注高度）与脏标记的单元测试。
// 作者：Portal
// 日期：2026-11-05

package shell

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"portal/store"
)

// TestPlaceGridFields 验证 12 列栅格的排布：放不下换行、越界列数被收敛。
func TestPlaceGridFields(t *testing.T) {
	cases := []struct {
		name  string
		spans []int
		want  []gridPlacement
	}{
		{
			name:  "整行",
			spans: []int{12},
			want:  []gridPlacement{{Row: 1, Col: 1, Span: 12}},
		},
		{
			name:  "两个半行",
			spans: []int{6, 6},
			want:  []gridPlacement{{Row: 1, Col: 1, Span: 6}, {Row: 1, Col: 7, Span: 6}},
		},
		{
			name:  "放不下换行",
			spans: []int{6, 4, 4},
			want:  []gridPlacement{{Row: 1, Col: 1, Span: 6}, {Row: 1, Col: 7, Span: 4}, {Row: 2, Col: 1, Span: 4}},
		},
		{
			name:  "三个五列各自换行",
			spans: []int{5, 5, 5},
			want:  []gridPlacement{{Row: 1, Col: 1, Span: 5}, {Row: 1, Col: 6, Span: 5}, {Row: 2, Col: 1, Span: 5}},
		},
		{
			name:  "越界列数收敛",
			spans: []int{0, -3, 20},
			want:  []gridPlacement{{Row: 1, Col: 1, Span: 1}, {Row: 1, Col: 2, Span: 1}, {Row: 2, Col: 1, Span: 12}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := placeGridFields(tc.spans)
			if len(got) != len(tc.want) {
				t.Fatalf("位置数应为 %d，得到 %d：%+v", len(tc.want), len(got), got)
			}
			for i := range tc.want {
				if got[i] != tc.want[i] {
					t.Errorf("第 %d 项应为 %+v，得到 %+v", i+1, tc.want[i], got[i])
				}
			}
		})
	}
}

// TestEffectiveSpans 验证窄窗回退规则：宽窗原样、成对字段 6+6、其余短字段整行。
func TestEffectiveSpans(t *testing.T) {
	cases := []struct {
		name   string
		fields []gridField
		narrow bool
		want   []int
	}{
		{
			name:   "宽窗保持声明列数",
			fields: []gridField{{Span: 5}, {Span: 2}, {Span: 3}, {Span: 7}},
			narrow: false,
			want:   []int{5, 2, 3, 7},
		},
		{
			name:   "窄窗成对五列变两个半行",
			fields: []gridField{{Span: 5}, {Span: 5}},
			narrow: true,
			want:   []int{6, 6},
		},
		{
			name:   "窄窗四连五列两两成行",
			fields: []gridField{{Span: 5}, {Span: 5}, {Span: 5}, {Span: 5}},
			narrow: true,
			want:   []int{6, 6, 6, 6},
		},
		{
			name:   "窄窗三列字段回到整行",
			fields: []gridField{{Span: 3}, {Span: 3}},
			narrow: true,
			want:   []int{12, 12},
		},
		{
			name:   "窄窗单列短字段独占一行",
			fields: []gridField{{Span: 5}, {Span: 2}, {Span: 12}},
			narrow: true,
			want:   []int{12, 12, 12},
		},
		{
			name:   "窄窗六列与整行保持不变",
			fields: []gridField{{Span: 6}, {Span: 6}, {Span: 12}},
			narrow: true,
			want:   []int{6, 6, 12},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := effectiveSpans(tc.fields, tc.narrow)
			if len(got) != len(tc.want) {
				t.Fatalf("列数应为 %d 项，得到 %d：%v", len(tc.want), len(got), got)
			}
			for i := range tc.want {
				if got[i] != tc.want[i] {
					t.Errorf("第 %d 个字段应为 %d 列，得到 %d（全部：%v）", i+1, tc.want[i], got[i], got)
				}
			}
		})
	}
}

// TestFormGridNarrowStacksLoneShortField 验证真实渲染下窄窗把单独的五列字段拉成整行，
// 而宽窗里它只占半行：同一份字段定义，宽度由窗口决定。
func TestFormGridNarrowStacksLoneShortField(t *testing.T) {
	var name, host, port string
	view := statesView(func(c *ui.Context) {
		formGrid(c,
			gridField{Label: "名称", Span: 5, Input: true, Build: func() {
				ui.TextInput(c, &name).Label("名称输入").FillWidth()
			}},
			gridField{Label: "IP", Span: 5, Input: true, Build: func() {
				ui.TextInput(c, &host).Label("IP 输入").FillWidth()
			}},
			gridField{Label: "端口", Span: 2, Input: true, Build: func() {
				ui.TextInput(c, &port).Label("端口输入").FillWidth()
			}},
		)
	})

	wide := ui.NewTester(view, 1200, 700)
	nameRect, ok := wide.Find("名称输入")
	if !ok {
		t.Fatalf("宽窗找不到名称输入：%q", wide.Texts())
	}
	portRect, ok := wide.Find("端口输入")
	if !ok {
		t.Fatalf("宽窗找不到端口输入：%q", wide.Texts())
	}
	if portRect.W >= nameRect.W {
		t.Errorf("宽窗里端口（2 列）应比名称（5 列）窄：端口 %.0f / 名称 %.0f", portRect.W, nameRect.W)
	}

	narrow := ui.NewTester(view, 760, 700)
	narrowPort, ok := narrow.Find("端口输入")
	if !ok {
		t.Fatalf("窄窗找不到端口输入：%q", narrow.Texts())
	}
	narrowName, ok := narrow.Find("名称输入")
	if !ok {
		t.Fatalf("窄窗找不到名称输入：%q", narrow.Texts())
	}
	if narrowPort.W < narrowName.W*1.5 {
		t.Errorf("窄窗里端口应回到整行（明显宽于半行名称）：端口 %.0f / 名称 %.0f", narrowPort.W, narrowName.W)
	}
	if narrowPort.Y <= narrowName.Y {
		t.Errorf("窄窗里端口应换到名称下方：端口 Y=%.0f / 名称 Y=%.0f", narrowPort.Y, narrowName.Y)
	}
}

// statesView 把一段内容包成可测的根视图（带上玻璃主题）。
func statesView(content func(c *ui.Context)) func(c *ui.Context) {
	return func(c *ui.Context) {
		applyGlassTheme(c)
		ui.Column(c).Fill().Children(func() { content(c) })
	}
}

// TestEmptyStatePrimaryAction 验证空态渲染标题 / 说明 / 主按钮，且主按钮真的可点。
func TestEmptyStatePrimaryAction(t *testing.T) {
	clicked := false
	tt := ui.NewTester(statesView(func(c *ui.Context) {
		emptyState(c, emptyStateOptions{
			Title:   "还没有项目",
			Detail:  "把文件夹拖进窗口，或点下面的按钮选择目录。",
			Primary: stateAction{Label: "选择文件夹", OnClick: func() { clicked = true }},
		})
	}), 640, 480)

	for _, want := range []string{"还没有项目", "把文件夹拖进窗口，或点下面的按钮选择目录。", "选择文件夹"} {
		if !tt.HasText(want) {
			t.Errorf("空态应显示 %q：%q", want, tt.Texts())
		}
	}
	if err := tt.Click("选择文件夹"); err != nil {
		t.Fatalf("点击主按钮：%v", err)
	}
	if !clicked {
		t.Error("主按钮应触发回调")
	}
}

// TestEmptyStateCompactWithoutAction 验证紧凑空态省掉主按钮，只留标题与说明。
func TestEmptyStateCompactWithoutAction(t *testing.T) {
	tt := ui.NewTester(statesView(func(c *ui.Context) {
		emptyState(c, emptyStateOptions{Title: "没有匹配的项目", Detail: "换个关键词试试。", Compact: true})
	}), 320, 480)

	if !tt.HasText("没有匹配的项目") || !tt.HasText("换个关键词试试。") {
		t.Errorf("紧凑空态应显示标题与说明：%q", tt.Texts())
	}
}

// TestErrorStateRetry 验证错误态就地展示原因，重试按钮可点。
func TestErrorStateRetry(t *testing.T) {
	retried := false
	tt := ui.NewTester(statesView(func(c *ui.Context) {
		errorState(c, errorStateOptions{
			Title:  "读取失败",
			Reason: "没有权限",
			Retry:  stateAction{Label: "重试", OnClick: func() { retried = true }},
		})
	}), 640, 480)

	for _, want := range []string{"读取失败", "没有权限", "重试"} {
		if !tt.HasText(want) {
			t.Errorf("错误态应显示 %q：%q", want, tt.Texts())
		}
	}
	if err := tt.Click("重试"); err != nil {
		t.Fatalf("点击重试：%v", err)
	}
	if !retried {
		t.Error("重试按钮应触发回调")
	}
}

// TestLoadingStateLabel 验证加载态展示给定的说明文案。
func TestLoadingStateLabel(t *testing.T) {
	tt := ui.NewTester(statesView(func(c *ui.Context) {
		loadingState(c, "正在读取 Git 历史…")
	}), 640, 480)

	if !tt.HasText("正在读取 Git 历史…") {
		t.Errorf("加载态应显示说明文案：%q", tt.Texts())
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
	cred := store.Credential{ID: "c1", Account: "admin", Notes: "仅后台使用"}
	acc := s.AddAccount(store.Account{ID: "a1", Name: "前台", URL: "admin.example.com", Credentials: []store.Credential{cred}})

	draft := app.draftOfAccount(*acc)
	if app.accountDraftDirty(draft) {
		t.Fatalf("刚载入的草稿不应算改动：%+v", draft)
	}

	draft.Name = "管理后台"
	if !app.accountDraftDirty(draft) {
		t.Error("改服务名应算改动")
	}

	draft = app.draftOfAccount(*acc)
	draft.URL = "admin.example.com.cn"
	if !app.accountDraftDirty(draft) {
		t.Error("改域名应算改动")
	}

	draft = app.draftOfAccount(*acc)
	draft.Credentials[0].Account = "root"
	if !app.accountDraftDirty(draft) {
		t.Error("改凭据账号应算改动")
	}

	draft = app.draftOfAccount(*acc)
	draft.Credentials[0].Password = "pwd"
	if !app.accountDraftDirty(draft) {
		t.Error("待写入的密码应算改动")
	}

	draft = app.draftOfAccount(*acc)
	draft.Credentials = nil
	if !app.accountDraftDirty(draft) {
		t.Error("移除凭据应算改动")
	}

	draft = newAccountDraft()
	if !app.accountDraftDirty(draft) {
		t.Error("新建账号应算改动")
	}
}
