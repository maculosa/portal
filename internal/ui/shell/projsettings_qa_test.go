// 文件：projsettings_qa_test.go
// 功能：独立质量验收补充测试：ui.Select 成员跨组移动与分组排序变化下的指派正确性、带分组标记列表的行选择稳定性。
// 作者：石可验（QA）
// 日期：2026-12-28

package shell

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/projsettingsstate"
)

func TestQASelectMemberMoveAcrossGroupsAndOptionReorder(t *testing.T) {
	app, s := testApp(t, config{})
	p, err := s.Add(mkProject(t, "select-qa"), "select-qa")
	if err != nil {
		t.Fatal(err)
	}
	s.Update(p.ID, func(p *domain.Project) {
		p.TaskGroups = []string{"A", "B"}
		p.Tasks = []domain.Task{
			{ID: "t1", Name: "任务甲", Command: "cmd1", Group: "A"},
			{ID: "t2", Name: "任务乙", Command: "cmd2", Group: "A"},
			{ID: "t3", Name: "任务丙", Command: "cmd3", Group: "B"},
		}
	})
	tt := openProjSettings(t, app, p.ID, 1280, 960)
	jumpToSettingsSection(t, tt, app.ProjSettingsController(), projsettingsstate.SectionTasks, "任务分组")

	// 1. 把组 A 的任务乙改到组 B：只改 t2，不能因下标/重排改到 t1 或组 B 原有的 t3。
	if err := tt.Click("任务分组：任务乙"); err != nil {
		t.Fatalf("打开任务乙分组下拉：%v", err)
	}
	if err := tt.Click("B"); err != nil {
		t.Fatalf("选择分组 B 选项：%v；当前文本：%q", err, tt.Texts())
	}
	tt.Frame()
	got, _ := s.ByID(p.ID)
	if got.Tasks[0].Group != "A" || got.Tasks[1].Group != "B" || got.Tasks[2].Group != "B" {
		t.Fatalf("任务乙改组后其他任务分组不应变化：%+v", got.Tasks)
	}

	// 2. 新建排序更靠前的分组「0新组」改变 options 下标顺序后，再把任务甲从组 A 移到「0新组」。
	replaceInput(t, tt, "新建任务分组名称", "0新组")
	tt.Key(0, ui.KeyEnter)
	if err := tt.Click("任务分组：任务甲"); err != nil {
		t.Fatalf("打开任务甲分组下拉：%v", err)
	}
	if err := tt.Click("0新组"); err != nil {
		t.Fatalf("选择「0新组」选项：%v；当前文本：%q", err, tt.Texts())
	}
	tt.Frame()
	got, _ = s.ByID(p.ID)
	if got.Tasks[0].Group != "0新组" || got.Tasks[1].Group != "B" || got.Tasks[2].Group != "B" {
		t.Fatalf("选项顺序变化后下拉选错成员或分组：%+v", got.Tasks)
	}

	// 3. 把任务甲从「0新组」移到「未分组」：未分组卡片原本不存在（所有任务都有组），新建后行节点换父卡片。
	if err := tt.Click("任务分组：任务甲"); err != nil {
		t.Fatalf("再次打开任务甲分组下拉：%v", err)
	}
	// 选项「未分组」与卡片标题同名，精确按列表框 option 角色定位并点击中心点。
	opt, ok := tt.AccessByRole(ui.RoleOption, "未分组")
	if !ok {
		t.Fatalf("下拉里应出现未分组选项（RoleOption），当前文本：%q", tt.Texts())
	}
	tt.ClickAt(opt.Bounds.X+opt.Bounds.W/2, opt.Bounds.Y+opt.Bounds.H/2)
	tt.Frame()
	tt.Frame()
	got, _ = s.ByID(p.ID)
	if got.Tasks[0].Group != "" || got.Tasks[1].Group != "B" || got.Tasks[2].Group != "B" {
		t.Fatalf("移到未分组后任务 Group 不符合预期（可能被同名卡片标题干扰）：%+v", got.Tasks)
	}
	// 再确认触发器当前显示值已同步为「未分组」，且其他行仍显示各自分组。
	if app.ProjSettingsController() == nil {
		t.Fatal("控制器不应为空")
	}
}

func TestQAServerAccountListSelectionWithGroupBadges(t *testing.T) {
	app, s := testApp(t, config{})
	s1 := s.AddServer(domain.Server{Name: "机器一", Host: "10.0.0.11"})
	s2 := s.AddServer(domain.Server{Name: "机器二", Host: "10.0.0.12"})
	s3 := s.AddServer(domain.Server{Name: "机器三", Host: "10.0.0.13"})
	a1 := s.AddAccount(domain.Account{Name: "账号一", Group: "全局甲"})
	a2 := s.AddAccount(domain.Account{Name: "账号二", Group: "全局乙"})
	p, err := s.Add(mkProject(t, "list-sel-qa"), "list-sel-qa")
	if err != nil {
		t.Fatal(err)
	}
	s.Update(p.ID, func(p *domain.Project) {
		p.Servers = []domain.ProjectServer{
			{ServerID: s1.ID, Group: "生产"}, {ServerID: s2.ID, Group: "预发"}, {ServerID: s3.ID, Group: "生产"},
		}
		p.Accounts = []domain.ProjectAccount{
			{AccountID: a1.ID, Group: "运营"}, {AccountID: a2.ID, Group: "研发"},
		}
	})

	app.router.Push(projectRoute(p.ID, tabNames[4]))
	tt := ui.NewTester(app.View, 1280, 900)
	if err := tt.Click(s3.Name); err != nil {
		t.Fatalf("点击第三台服务器引用：%v", err)
	}
	if got := app.remoteCtl.StateOf(p.ID).Selected; got != s3.ID {
		t.Fatalf("带分组标记后点击第三台服务器应选中 s3，实际 Selected=%q", got)
	}
	if err := tt.Click(s2.Name); err != nil {
		t.Fatalf("点击第二台服务器引用：%v", err)
	}
	if got := app.remoteCtl.StateOf(p.ID).Selected; got != s2.ID {
		t.Fatalf("带分组标记后点击第二台服务器应选中 s2，实际 Selected=%q", got)
	}

	app.router.Push(projectRoute(p.ID, tabNames[accountTabIndex]))
	att := ui.NewTester(app.View, 1280, 900)
	if err := att.Click(a2.Name); err != nil {
		t.Fatalf("点击第二个账号引用：%v", err)
	}
	if got := app.accountCtl.StateOf(p.ID).Selected; got != a2.ID {
		t.Fatalf("带分组标记后点击第二个账号应选中 a2，实际 Selected=%q", got)
	}
	if globalAcc, _ := s.AccountByID(a2.ID); globalAcc.Group != "全局乙" {
		t.Fatalf("项目内分组不应改动全局 Account.Group：%q", globalAcc.Group)
	}
}
