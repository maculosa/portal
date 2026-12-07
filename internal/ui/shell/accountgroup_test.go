// 文件：accountgroup_test.go
// 功能：账号管理侧栏分组的完整交互：折叠、搜索、移动、新建、重命名与解散。
// 作者：Portal
// 日期：2026-12-07

package shell

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/storage"
)

// TestAccountGroupSidebarCollapseAndSearch 验证命名分组与未分组标题、折叠恢复，
// 以及搜索时强制展开并可按分组名命中。
func TestAccountGroupSidebarCollapseAndSearch(t *testing.T) {
	app, s := testApp(t, config{})
	a := s.AddAccount(domain.Account{Name: "甲", Group: "客户"})
	b := s.AddAccount(domain.Account{Name: "乙", Group: "客户"})
	u := s.AddAccount(domain.Account{Name: "丙"})
	app.router.Push(accountRoute(a.ID))
	tt := ui.NewTester(app.View, 1100, 720)

	for _, want := range []string{"客户", "未分组", "甲", "乙", "丙"} {
		if !tt.HasText(want) {
			t.Fatalf("侧栏应显示 %q：%q", want, tt.Texts())
		}
	}
	if err := tt.Click("客户"); err != nil {
		t.Fatalf("点击分组标题：%v", err)
	}
	if _, ok := tt.Find(b.Name); ok {
		t.Fatalf("折叠后乙应隐藏：%q", tt.Texts())
	}
	if !tt.HasText("未分组") || !tt.HasText(u.Name) {
		t.Error("折叠客户不应影响未分组")
	}

	// 搜索态强制展开；清空搜索后恢复此前的折叠状态。
	if err := tt.Click("搜索账号"); err != nil {
		t.Fatal(err)
	}
	tt.Type("客户")
	if got := app.matchedAccounts(); len(got) != 2 {
		t.Fatalf("分组名应参与搜索并命中 2 个账号：%+v", got)
	}
	if !tt.HasText(b.Name) {
		t.Errorf("搜索时应强制展开客户组：%q", tt.Texts())
	}
	app.navCtl.Account = ""
	tt.Frame()
	if _, ok := tt.Find(b.Name); ok {
		t.Fatalf("清空搜索后应恢复折叠：%q", tt.Texts())
	}
	if err := tt.Click("客户"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText(b.Name) {
		t.Error("再次点击应展开分组")
	}
}

// TestAccountGroupMoveAndPrompt 验证右键移动到已有分组、新建分组弹层校验与落盘。
func TestAccountGroupMoveAndPrompt(t *testing.T) {
	app, s := testAppDir(t, t.TempDir(), config{})
	a := s.AddAccount(domain.Account{Name: "甲"})
	b := s.AddAccount(domain.Account{Name: "乙", Group: "Work"})
	app.router.Push(accountRoute(a.ID))
	tt := ui.NewTester(app.View, 1100, 720)

	if err := tt.RightClick(a.Name); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("移动到分组", "Work"); err != nil {
		t.Fatalf("移动到已有分组：%v", err)
	}
	if got, _ := s.AccountByID(a.ID); got.Group != "Work" {
		t.Fatalf("甲应进入 Work 组：%+v", got)
	}

	// 新建重名分组：显示行内错误且不关闭弹层。
	if err := tt.RightClick(a.Name); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("移动到分组", "新建分组…"); err != nil {
		t.Fatalf("%v；菜单=%q 文本=%q", err, tt.Menu(), tt.Texts())
	}
	if !tt.HasText("新建分组") {
		t.Fatalf("应打开新建分组弹层：%q", tt.Texts())
	}
	if err := tt.Click("分组名称"); err != nil {
		t.Fatal(err)
	}
	tt.Type("Work")
	tt.Key(0, ui.KeyEnter)
	if !tt.HasText("分组名已存在：Work") {
		t.Fatalf("应提示重名：%q", tt.Texts())
	}

	// 改成合法名称并提交，首尾空白在控制器中清理。
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type(" Personal ")
	tt.Key(0, ui.KeyEnter)
	if got, _ := s.AccountByID(a.ID); got.Group != "Personal" {
		t.Errorf("新分组名应去空格并保存：%+v", got)
	}
	if app.accountCtl.Lib().GroupPrompt.Open {
		t.Error("提交成功后弹层应关闭")
	}
	if !tt.HasText("已移动到分组：Personal") {
		t.Errorf("应提示移动成功：%q", tt.Texts())
	}

	// 移出分组。
	if err := tt.RightClick(a.Name); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("移动到分组", "未分组"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.AccountByID(a.ID); got.Group != "" {
		t.Errorf("应移出分组：%+v", got)
	}
	if b.Group != "Work" {
		t.Fatal("前置数据异常")
	}
}

// TestAccountGroupRenameAndDissolve 验证分组标题右键的重命名、解散与取消确认。
func TestAccountGroupRenameAndDissolve(t *testing.T) {
	confirmed := false
	app, s := testApp(t, config{confirm: func(title, message string) bool {
		return confirmed
	}})
	a := s.AddAccount(domain.Account{Name: "甲", Group: "Work"})
	b := s.AddAccount(domain.Account{Name: "乙", Group: "Work"})
	other := s.AddAccount(domain.Account{Name: "丙", Group: "Personal"})
	app.router.Push(accountRoute(a.ID))
	tt := ui.NewTester(app.View, 1100, 720)

	if err := tt.RightClick("Work"); err != nil {
		t.Fatalf("右键分组标题：%v；文本=%q", err, tt.Texts())
	}
	if err := tt.ChooseMenuItem("重命名分组…"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("分组名称"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("Important")
	tt.Key(0, ui.KeyEnter)
	for _, id := range []string{a.ID, b.ID} {
		if got, _ := s.AccountByID(id); got.Group != "Important" {
			t.Errorf("组内账号 %s 应同步改名：%+v", id, got)
		}
	}

	// 第一次取消确认：分组保留；第二次确认：只解散 Important。
	if err := tt.RightClick("Important"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("解散分组"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.AccountByID(a.ID); got.Group != "Important" {
		t.Error("取消确认不应解散分组")
	}
	confirmed = true
	if err := tt.RightClick("Important"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("解散分组"); err != nil {
		t.Fatal(err)
	}
	if len(s.Accounts()) != 3 {
		t.Error("解散不应删除账号")
	}
	for _, id := range []string{a.ID, b.ID} {
		if got, _ := s.AccountByID(id); got.Group != "" {
			t.Errorf("%s 应移到未分组：%+v", id, got)
		}
	}
	if got, _ := s.AccountByID(other.ID); got.Group != "Personal" {
		t.Errorf("其他分组不应受影响：%+v", got)
	}
}

// TestAccountDraftKeepsGroup 验证编辑保存与复制账号不会丢掉原有分组。
func TestAccountDraftKeepsGroup(t *testing.T) {
	app, s := testApp(t, config{})
	acc := s.AddAccount(domain.Account{ID: storage.NewID(), Name: "甲", Group: "客户"})
	if !s.PinAccount(acc.ID) {
		t.Fatal("置顶失败")
	}
	acc, _ = s.AccountByID(acc.ID)
	draft := app.accountCtl.DraftOf(*acc)
	if draft.Group != "客户" || app.accountCtl.DraftDirty(draft) {
		t.Fatalf("草稿应回填分组且无其他改动：%+v", draft)
	}
	draft.Name = "甲改"
	if _, ok := app.accountCtl.SaveDraft(*draft, ""); !ok {
		t.Fatal("保存失败")
	}
	if got, _ := s.AccountByID(acc.ID); got.Group != "客户" || got.Name != "甲改" ||
		got.PinnedAt.IsZero() {
		t.Errorf("编辑保存应保留分组与置顶：%+v", got)
	}
	app.accountCtl.Duplicate(acc.ID)
	duplicated := app.accountCtl.TakeDuplicateDraft()
	if duplicated.Group != "客户" || duplicated.ID == acc.ID {
		t.Errorf("复制账号应保留分组并使用新 ID：%+v", duplicated)
	}
}

// TestAccountGroupMoveUnpins 验证置顶账号移入分组后立即取消置顶，分组名保留。
func TestAccountGroupMoveUnpins(t *testing.T) {
	app, s := testApp(t, config{})
	acc := s.AddAccount(domain.Account{Name: "甲", Group: "旧组"})
	if !s.PinAccount(acc.ID) {
		t.Fatal("置顶失败")
	}
	app.accountCtl.MoveToGroup(acc.ID, "新组")
	got, _ := s.AccountByID(acc.ID)
	if !got.PinnedAt.IsZero() || got.Group != "新组" {
		t.Errorf("移动后应取消置顶并进入新组：%+v", got)
	}
	if !slices.Equal(domain.AccountGroupNames(s.Accounts()), []string{"新组"}) {
		t.Errorf("旧组应随最后一个账号移走而消失：%v", domain.AccountGroupNames(s.Accounts()))
	}
}
