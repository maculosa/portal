package shell

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"cc.banmao.portal/portal/internal/domain"

	"github.com/egoist/mygo/ui"
)

func TestProjectGroupsByOwner(t *testing.T) {
	app, s := testApp(t, config{})
	for _, name := range []string{"a", "b", "c"} {
		app.AddProject(mkProject(t, name))
	}
	projects := s.Projects()
	s.Update(projects[0].ID, func(p *domain.Project) { p.Owner = "web" })
	s.Update(projects[1].ID, func(p *domain.Project) { p.Owner = "go" })
	// projects[2] 保持未指定归属

	got := make([]string, 0, 3)
	_, groups := app.projectDisplay()
	for _, g := range groups {
		got = append(got, g.title)
	}
	if want := []string{"go", "web", unowned}; !slices.Equal(got, want) {
		t.Errorf("分组顺序为 %v，期望 %v", got, want)
	}
}

// TestProjectSidebarGroupFlattenAndCollapse 验证侧栏分组的标题规则与折叠：
// 有归属的分组（含单项目）都显示标题；「未归属」的孤项拆成平铺、不显示孤标题；
// 多项目分组可折叠 / 展开。
func TestProjectSidebarGroupFlattenAndCollapse(t *testing.T) {
	app, s := testApp(t, config{})
	for _, name := range []string{"alpha", "beta", "solo", "loose"} {
		app.AddProject(mkProject(t, name))
	}
	projects := s.Projects()
	s.Update(projects[0].ID, func(p *domain.Project) { p.Owner = "工作" })
	s.Update(projects[1].ID, func(p *domain.Project) { p.Owner = "工作" })
	s.Update(projects[2].ID, func(p *domain.Project) { p.Owner = "个人" })
	// projects[3]（loose）保持未指定归属：孤项应平铺、无「未归属」孤标题
	app.router.Push(projectRoute(projects[0].ID, tabNames[0]))
	tt := ui.NewTester(app.View, 1100, 720)

	for _, want := range []string{"工作", "个人", "alpha", "beta", "solo", "loose"} {
		if !tt.HasText(want) {
			t.Fatalf("侧栏应显示 %q：%q", want, tt.Texts())
		}
	}
	if tt.HasText(unowned) {
		t.Errorf("未归属的孤项不应显示孤标题：%q", tt.Texts())
	}

	// 折叠多项目分组：标题留在侧栏、未选中的项目项隐藏；再点恢复。
	// 注意用「beta · 概览」断言：「alpha」是当前项目，它的文本已上移到页面头部，
	// 侧栏项的无障碍标签在折叠后仍会留在标签表里，不能作为可见性依据。
	if err := tt.Click("工作"); err != nil {
		t.Fatalf("点击分组标题：%v", err)
	}
	if _, ok := tt.Find("beta"); ok {
		t.Fatalf("折叠后项目项应隐藏：%q", tt.Texts())
	}
	if r, ok := tt.Find("工作"); !ok || r.X > 300 {
		t.Fatalf("折叠后分组标题应留在侧栏：%+v ok=%v", r, ok)
	}
	if err := tt.Click("工作"); err != nil {
		t.Fatalf("再次点击分组标题：%v", err)
	}
	if _, ok := tt.Find("beta"); !ok {
		t.Errorf("展开后项目项应恢复：%q", tt.Texts())
	}
}

// TestHeaderProjectNameTruncatesBeforeTabs 验证窄窗（960）下先压缩项目名而不是页签：
// 名字最多占 240 且自动省略，六个页签仍完整可点。
func TestHeaderProjectNameTruncatesBeforeTabs(t *testing.T) {
	app, s := testApp(t, config{})
	app.AddProject(mkProject(t, "header-long-name"))
	p := s.Projects()[0]
	longName := strings.Repeat("很长的项目名称", 8)
	s.Update(p.ID, func(p *domain.Project) { p.Name = longName })
	app.router.Push(projectRoute(p.ID, tabNames[0]))
	tt := ui.NewTester(app.View, 960, 720)

	name, ok := tt.Find(longName)
	if !ok {
		t.Fatalf("页头应显示项目名：%q", tt.Texts())
	}
	if name.W > 240 {
		t.Errorf("窄窗下项目名应省略到 240 以内，实际宽 %.0f", name.W)
	}
	// 页签不该被压缩：960 下每个页签的文字宽度应与 1200 宽窗一致。
	wide := ui.NewTester(app.View, 1200, 720)
	for _, tab := range tabLabels {
		narrowRect, ok := tt.Find(tab)
		if !ok {
			t.Fatalf("窄窗下页签 %q 不应消失：%q", tab, tt.Texts())
		}
		wideRect, ok := wide.Find(tab)
		if !ok {
			t.Fatalf("宽窗下找不到页签 %q", tab)
		}
		if diff := wideRect.W - narrowRect.W; diff > 0.5 || diff < -0.5 {
			t.Errorf("窄窗下页签 %q 被挤压（窄 %.1f / 宽 %.1f），应优先压缩项目名",
				tab, narrowRect.W, wideRect.W)
		}
	}
	if err := tt.Click("服务器"); err != nil {
		t.Errorf("窄窗下点阅页签应可用：%v", err)
	}
}

// TestProjectOwnerGroupTitleShown 验证给单个项目设置归属后侧栏出现同名分组标题
// （回归：单项目分组的标题曾被「拆平铺」规则隐藏，归属在列表里完全不可见）。
func TestProjectOwnerGroupTitleShown(t *testing.T) {
	app, s := testApp(t, config{})
	app.AddProject(mkProject(t, "crm"))
	s.Update(s.Projects()[0].ID, func(p *domain.Project) { p.Owner = "万利财务" })
	tt := ui.NewTester(app.View, 1100, 720)

	if !tt.HasText("万利财务") {
		t.Errorf("归属分组应显示标题：%q", tt.Texts())
	}
	if !tt.HasText("crm") {
		t.Errorf("分组内应显示项目：%q", tt.Texts())
	}
}

// TestProjectOwnerPick 验证概览页从清单选择「所属」：选择即落盘、侧栏按归属分组。
func TestProjectOwnerPick(t *testing.T) {
	app, s := testApp(t, config{})
	if !s.AddOwner("万利财务") {
		t.Fatal("预置清单失败")
	}
	app.AddProject(mkProject(t, "crm"))
	tt := ui.NewTester(app.View, 1100, 720)

	if err := tt.Click("编辑"); err != nil { // 所属下拉在编辑态才出现
		t.Fatalf("进入项目信息编辑态：%v", err)
	}
	if err := tt.Click("项目所属"); err != nil {
		t.Fatalf("展开所属：%v", err)
	}
	tt.Key(0, ui.KeyDown)
	if err := tt.Click("万利财务"); err != nil {
		t.Fatalf("选择归属：%v", err)
	}
	if got, _ := s.ByID(s.Projects()[0].ID); got.Owner != "万利财务" {
		t.Fatalf("归属应落盘：%q", got.Owner)
	}
	if !tt.HasText("万利财务") {
		t.Errorf("侧栏应出现归属分组：%q", tt.Texts())
	}
}

// TestProjectSearchMatchesOwnerAndTags 验证项目搜索命中归属与标签。
func TestProjectSearchMatchesOwnerAndTags(t *testing.T) {
	app, s := testApp(t, config{})
	app.AddProject(mkProject(t, "alpha"))
	app.AddProject(mkProject(t, "beta"))
	ps := s.Projects()
	s.Update(ps[0].ID, func(p *domain.Project) { p.Owner = "万利财务" })
	s.Update(ps[1].ID, func(p *domain.Project) { p.Tags = []string{"外包"} })

	app.navCtl.Project = "万利"
	if _, groups := app.projectDisplay(); len(groups) != 1 ||
		len(groups[0].projects) != 1 || groups[0].projects[0].Name != "alpha" {
		t.Errorf("按归属搜索应命中 alpha：%+v", groups)
	}
	app.navCtl.Project = "外包"
	if _, groups := app.projectDisplay(); len(groups) != 1 ||
		len(groups[0].projects) != 1 || groups[0].projects[0].Name != "beta" {
		t.Errorf("按标签搜索应命中 beta：%+v", groups)
	}
}

// TestSettingsOwnerAddRemove 验证设置页归属清单的添加、去重与移除（未被引用时直接移除）。
func TestSettingsOwnerAddRemove(t *testing.T) {
	app, tt := settingsApp(t)
	openSettingsSection(t, tt, "资产归属")

	if err := tt.Click("添加归属"); err != nil {
		t.Fatalf("聚焦归属输入框：%v", err)
	}
	tt.Type("万利财务")
	tt.Key(0, ui.KeyEnter)
	if got := app.store.Owners(); !slices.Equal(got, []string{"万利财务"}) {
		t.Fatalf("归属应加入清单：%v", got)
	}
	if !tt.HasText("万利财务") {
		t.Errorf("清单应显示新条目：%q", tt.Texts())
	}

	// 重名：提示且不重复加入
	if err := tt.Click("添加归属"); err != nil {
		t.Fatalf("聚焦归属输入框：%v", err)
	}
	tt.Type("万利财务")
	tt.Key(0, ui.KeyEnter)
	if got := app.store.Owners(); len(got) != 1 {
		t.Errorf("重名不应重复加入：%v", got)
	}
	if !tt.HasText("归属名不能为空或在清单中已存在：万利财务") {
		t.Errorf("应有重名提示：%q", tt.Texts())
	}

	// 未被引用的条目：点击 × 直接移除
	if err := tt.Click("移除归属 万利财务"); err != nil {
		t.Fatalf("点击移除：%v", err)
	}
	if got := app.store.Owners(); len(got) != 0 {
		t.Errorf("应已移除：%v", got)
	}
	if !tt.HasText("清单为空，先在下方添加") {
		t.Errorf("空清单应有提示：%q", tt.Texts())
	}

	// 不按回车：点「添加」按钮同样加入清单。
	app.formsCtl.OwnerDraft = ""
	if err := tt.Click("添加归属"); err != nil {
		t.Fatalf("聚焦归属输入框：%v", err)
	}
	tt.Type("恒信科技")
	if err := tt.Click("添加到归属清单"); err != nil {
		t.Fatalf("点击添加按钮：%v", err)
	}
	if got := app.store.Owners(); !slices.Equal(got, []string{"恒信科技"}) {
		t.Errorf("点击添加应加入清单：%v", got)
	}
}

// TestSettingsOwnerRemoveUsedConfirm 验证移除仍被使用的归属：先二次确认；
// 确认后从清单移除，但已有数据保留原值。
func TestSettingsOwnerRemoveUsedConfirm(t *testing.T) {
	app, s := testApp(t, config{})
	if !s.AddOwner("万利财务") {
		t.Fatal("预置清单失败")
	}
	app.AddProject(mkProject(t, "crm"))
	s.Update(s.Projects()[0].ID, func(p *domain.Project) { p.Owner = "万利财务" })
	var message string
	confirmed := false
	app.confirm = func(_, msg string) bool { message = msg; return confirmed }
	tt := ui.NewTester(app.settingsView, settingsWindowWidth, settingsWindowHeight)
	openSettingsSection(t, tt, "资产归属")

	if err := tt.Click("移除归属 万利财务"); err != nil {
		t.Fatalf("点击移除：%v", err)
	}
	if !strings.Contains(message, "1 个项目") {
		t.Errorf("确认文案应含引用数：%q", message)
	}
	if got := s.Owners(); len(got) != 1 {
		t.Errorf("取消确认不应移除：%v", got)
	}

	confirmed = true
	if err := tt.Click("移除归属 万利财务"); err != nil {
		t.Fatalf("再次点击移除：%v", err)
	}
	if got := s.Owners(); len(got) != 0 {
		t.Errorf("确认后应移除：%v", got)
	}
	if got, _ := s.ByID(s.Projects()[0].ID); got.Owner != "万利财务" {
		t.Errorf("已有数据不应被清洗：%q", got.Owner)
	}
}

// TestProjectSidebarDuplicateNames 验证同名项目在侧栏补一行父目录名以便区分，
// 非重名项目不显示第二行。
func TestProjectSidebarDuplicateNames(t *testing.T) {
	app, _ := testApp(t, config{})
	dir := t.TempDir()
	for _, parent := range []string{"a", "b"} { // a/portal 与 b/portal：同名
		if err := os.MkdirAll(filepath.Join(dir, parent, "portal"), 0o755); err != nil {
			t.Fatal(err)
		}
		app.AddProject(filepath.Join(dir, parent, "portal"))
	}
	if err := os.MkdirAll(filepath.Join(dir, "c", "solo"), 0o755); err != nil {
		t.Fatal(err)
	}
	app.AddProject(filepath.Join(dir, "c", "solo"))
	tt := ui.NewTester(app.View, 1100, 720)

	for _, parent := range []string{"a", "b"} {
		if _, ok := tt.Find(parent); !ok {
			t.Errorf("同名项目的父目录名 %q 应显示：%q", parent, tt.Texts())
		}
	}
	if _, ok := tt.Find("c"); ok {
		t.Errorf("非重名项目不应显示父目录名：%q", tt.Texts())
	}
}

// TestSidebarSearchFilters 验证搜索词按名称过滤并平铺为一组，无命中时返回空。
func TestSidebarSearchFilters(t *testing.T) {
	app, _ := testApp(t, config{})
	app.AddProject(mkProject(t, "alpha"))
	app.AddProject(mkProject(t, "beta"))

	app.navCtl.Project = "alph"
	_, groups := app.projectDisplay()
	if len(groups) != 1 || groups[0].title != "搜索结果" || len(groups[0].projects) != 1 {
		t.Fatalf("搜索结果异常：%+v", groups)
	}
	if groups[0].projects[0].Name != "alpha" {
		t.Errorf("命中的项目应为 alpha，得到 %s", groups[0].projects[0].Name)
	}

	app.navCtl.Project = "不存在的关键字"
	if pinned, groups := app.projectDisplay(); groups != nil || pinned != nil {
		t.Errorf("无命中时应返回空，得到 %+v / %+v", pinned, groups)
	}
}

// TestProjectMenu 验证项目项的右键菜单：条目与快捷键一一对应，选择即执行。
