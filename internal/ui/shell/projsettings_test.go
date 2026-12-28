// 文件：internal/ui/shell/projsettings_test.go
// 功能：项目「设置」页签与三类分组、文档排除、任务分组快捷 chips 的 ui.Tester 无头端到端测试。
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
	"cc.banmao.portal/portal/internal/platform/docs"
	"cc.banmao.portal/portal/internal/storage"
	"cc.banmao.portal/portal/internal/ui/projsettingsstate"
)

// openProjSettings 跳转到项目的设置页签并返回测试器。
func openProjSettings(t *testing.T, app *App, pid string, w, h int) *ui.Tester {
	t.Helper()
	app.router.Push(projectRoute(pid, tabNames[projectSettingsTabIndex]))
	tt := ui.NewTester(app.View, w, h)
	if app.router.Path() != "/p/"+pid+"/settings" {
		t.Fatalf("设置页路由应为 /p/%s/settings，实际 %s", pid, app.router.Path())
	}
	return tt
}

// jumpToSettingsSection 点击子分类锚点导航，并推进测试时钟直到平滑滚动完成、scroll-spy 稳定。
func jumpToSettingsSection(t *testing.T, tt *ui.Tester, st *projsettingsstate.Controller, id, label string) {
	t.Helper()
	if err := tt.Click("设置分类：" + label); err != nil {
		t.Fatalf("点击设置分类导航 %q：%v", label, err)
	}
	settleSettingsScroll(tt, st)
	_ = id // 非末块被 MaxY 夹紧到底时高亮按底部规则落末项；这里只保证目标分块已滚入视口可交互。
}

// settleSettingsScroll 以小步推进时钟驱动 ui.Smooth 弹簧动画到结束（不依赖固定睡死时长）。
func settleSettingsScroll(tt *ui.Tester, st *projsettingsstate.Controller) {
	for i := 0; i < 80; i++ {
		if st.PendingAnchor() == "" && !st.Scroll.Scrolling() {
			break
		}
		tt.Advance(50 * time.Millisecond)
	}
	tt.Frame()
	tt.Frame()
}

// replaceInput 聚焦指定无障碍名的输入框，清空已有内容后输入新文本。
func replaceInput(t *testing.T, tt *ui.Tester, label, text string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("聚焦输入框 %q：%v", label, err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	if text != "" {
		tt.Type(text)
	}
}

func TestProjectSettingsTabAndShortcuts(t *testing.T) {
	app, s := testApp(t, config{})
	p, err := s.Add(mkProject(t, "settings-tab"), "settings-tab")
	if err != nil {
		t.Fatal(err)
	}
	s.Update(p.ID, func(p *domain.Project) {
		p.Tasks = append(p.Tasks, domain.Task{ID: "t1", Name: "构建", Command: "go build ./..."})
	})

	app.router.Push(projectRoute(p.ID, tabNames[0]))
	tt := ui.NewTester(app.View, 1280, 860)
	if !tt.HasText("运行任务") {
		t.Fatalf("概览页应保留「运行任务」主按钮：%q", tt.Texts())
	}
	if err := tt.Click("设置"); err != nil {
		t.Fatalf("点击「设置」页签：%v", err)
	}
	if got := app.router.Path(); got != "/p/"+p.ID+"/settings" {
		t.Fatalf("点击设置页签后路由为 %q", got)
	}
	if tt.HasText("运行任务") {
		t.Errorf("设置页头不应出现「运行任务」主按钮：%q", tt.Texts())
	}
	for _, label := range []string{"基本信息", "任务分组", "服务器分组", "账号分组", "文档排除"} {
		if _, ok := tt.Find("设置分类：" + label); !ok {
			t.Errorf("左子导航缺少 %q：%q", label, tt.Texts())
		}
	}
	if app.hint(tabNames[projectSettingsTabIndex]) != "" {
		t.Error("设置页签右侧 hint 应为空")
	}

	// 快捷键：⌘2 到任务页，⌘7 回设置页；actNavTab7 别名指向正确动作。
	tt.Key(ui.Cmd, ui.Key2)
	if got := app.router.Path(); got != projectRoute(p.ID, tabNames[1]) {
		t.Fatalf("⌘2 应切到任务页，实际 %q", got)
	}
	if actNavTab7 != "nav.tab7" {
		t.Fatalf("actNavTab7 常量应为 nav.tab7：%s", actNavTab7)
	}
	mods, key, ok := app.binding(actNavTab7)
	if !ok || mods != ui.Cmd || key != ui.Key7 {
		t.Fatalf("nav.tab7 默认键位应为 ⌘7：mods=%v key=%v ok=%v", mods, key, ok)
	}
	tt.Key(ui.Cmd, ui.Key7)
	if got := app.router.Path(); got != "/p/"+p.ID+"/settings" {
		t.Fatalf("⌘7 应切回设置页，实际 %q", got)
	}

	// 窄窗口下 7 个页签文字均不被挤压。
	wide := ui.NewTester(app.View, 1200, 720)
	narrow := ui.NewTester(app.View, 960, 720)
	app.router.Push(projectRoute(p.ID, tabNames[0]))
	narrow.Frame()
	for _, label := range tabLabels {
		wr, ok1 := wide.Find(label)
		nr, ok2 := narrow.Find(label)
		if !ok1 || !ok2 {
			t.Fatalf("宽/窄窗口都应找到页签 %q", label)
		}
		if diff := wr.W - nr.W; diff > 0.5 || diff < -0.5 {
			t.Errorf("窄窗下页签 %q 被挤压：%.1f vs %.1f", label, nr.W, wr.W)
		}
	}
}

func TestProjectSettingsBasicForm(t *testing.T) {
	dir := t.TempDir()
	app, s := testAppDir(t, dir, config{})
	p, err := s.Add(mkProject(t, "basic-src"), "原名")
	if err != nil {
		t.Fatal(err)
	}
	s.Update(p.ID, func(p *domain.Project) {
		p.Description = "旧描述"
		p.Owner = "原归属"
		p.Tags = []string{"旧标签"}
	})
	s.AddOwner("客户甲")
	tt := openProjSettings(t, app, p.ID, 1280, 900)

	replaceInput(t, tt, "项目名称", "新项目名称")
	replaceInput(t, tt, "项目描述", "新描述")
	replaceInput(t, tt, "项目标签", "go, 工具, go")
	if !tt.HasText("有未保存的更改") {
		t.Fatalf("输入后应显示未保存提示：%q", tt.Texts())
	}
	if err := tt.Click("选择归属：客户甲"); err != nil {
		t.Fatalf("点击归属候选 chip：%v", err)
	}
	if err := tt.Click("复制项目本地路径"); err != nil {
		t.Fatalf("点击复制路径：%v", err)
	}
	if tt.Clipboard() != p.Path {
		t.Errorf("复制路径应写入剪贴板：%q", tt.Clipboard())
	}

	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存基本信息：%v", err)
	}
	got, _ := s.ByID(p.ID)
	if got.Name != "新项目名称" || got.Description != "新描述" || got.Owner != "客户甲" ||
		strings.Join(got.Tags, ",") != "go,工具" {
		t.Fatalf("基本信息保存结果不符合预期：%+v", got)
	}
	// 直接重新加载磁盘文件验证持久化。
	loaded, err := storage.Load(dir)
	if err != nil {
		t.Fatalf("重新加载 portal.json：%v", err)
	}
	saved, ok := loaded.ByID(p.ID)
	if !ok || saved.Name != "新项目名称" || saved.Owner != "客户甲" {
		t.Fatalf("保存结果未写入 portal.json：%+v", saved)
	}
	if !tt.HasText("项目基本信息已保存") {
		t.Errorf("保存成功应提示：%q", tt.Texts())
	}

	// 空名称被拒绝并显示错误，「放弃更改」恢复当前项目值。
	replaceInput(t, tt, "项目名称", "   ")
	tt.Frame()
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存（空名称）：%v", err)
	}
	if !tt.HasText("项目名称不能为空") {
		t.Errorf("空名称应显示错误文案：%q", tt.Texts())
	}
	if got, _ := s.ByID(p.ID); got.Name != "新项目名称" {
		t.Errorf("空名称保存不应修改库内名称：%q", got.Name)
	}
	if err := tt.Click("放弃更改"); err != nil {
		t.Fatalf("点击放弃更改：%v", err)
	}
	if st := app.ProjSettingsController(); st.Basic.Name != "新项目名称" {
		t.Errorf("放弃更改后草稿应恢复为项目名：%q", st.Basic.Name)
	}
}

func TestProjectSettingsTaskGroups(t *testing.T) {
	app, s := testApp(t, config{confirm: func(_, _ string) bool { return true }})
	p, err := s.Add(mkProject(t, "task-grp"), "task-grp")
	if err != nil {
		t.Fatal(err)
	}
	s.Update(p.ID, func(p *domain.Project) {
		p.Tasks = []domain.Task{
			{ID: "t1", Name: "编译", Command: "make", Group: "开发"},
			{ID: "t2", Name: "部署", Command: "deploy"},
		}
	})
	tt := openProjSettings(t, app, p.ID, 1280, 960)
	jumpToSettingsSection(t, tt, app.ProjSettingsController(), projsettingsstate.SectionTasks, "任务分组")

	// 新建空组 -> 显示 0 个任务；空名/保留名/重名报错且不清空输入。
	replaceInput(t, tt, "新建任务分组名称", "发布")
	tt.Key(0, ui.KeyEnter)
	if !tt.HasText("发布") || !tt.HasText("0 个任务") {
		t.Fatalf("新建空分组应显示名称与 0 个任务：%q", tt.Texts())
	}
	replaceInput(t, tt, "新建任务分组名称", "未分组")
	tt.Key(0, ui.KeyEnter)
	if !tt.HasText("分组名不能为空") {
		t.Errorf("保留名应报错：%q", tt.Texts())
	}
	if got := app.ProjSettingsController().NewGroupTask; got != "未分组" {
		t.Errorf("报错后不应清空输入：%q", got)
	}
	replaceInput(t, tt, "新建任务分组名称", "开发")
	if err := tt.Click("添加任务分组"); err != nil {
		t.Fatalf("点击添加分组：%v", err)
	}
	if !tt.HasText("分组已存在：开发") {
		t.Errorf("重名应报错：%q", tt.Texts())
	}

	// 下拉指派未分组任务「部署」到「发布」组。
	if err := tt.Click("任务分组：部署"); err != nil {
		t.Fatalf("打开任务分组下拉：%v", err)
	}
	if err := tt.Click("发布"); err != nil {
		t.Fatalf("选择「发布」选项：%v；当前菜单/文本：%q", err, tt.Texts())
	}
	if got, _ := s.ByID(p.ID); got.Tasks[1].Group != "发布" {
		t.Fatalf("任务 t2 应进入发布组：%+v", got.Tasks)
	}

	// 重命名冲突显示在弹层内，改为合法名后同步任务 Group。
	if err := tt.Click("重命名分组：发布"); err != nil {
		t.Fatalf("点击重命名分组：%v", err)
	}
	replaceInput(t, tt, "分组新名称", "开发")
	if err := tt.Click("保存分组重命名"); err != nil {
		t.Fatalf("提交冲突重命名：%v", err)
	}
	if !tt.HasText("分组已存在：开发") {
		t.Errorf("重命名重名应显示错误：%q", tt.Texts())
	}
	replaceInput(t, tt, "分组新名称", "发布二")
	if err := tt.Click("保存分组重命名"); err != nil {
		t.Fatalf("提交合法重命名：%v", err)
	}
	got, _ := s.ByID(p.ID)
	if got.Tasks[1].Group != "发布二" || app.ProjSettingsController().RenameOpen {
		t.Fatalf("重命名应同步任务并关闭弹层：%+v", got.Tasks)
	}

	// 解散确认后只清空标记，任务数不变。
	if err := tt.Click("解散分组：发布二"); err != nil {
		t.Fatalf("点击解散分组：%v", err)
	}
	got, _ = s.ByID(p.ID)
	if len(got.Tasks) != 2 || got.Tasks[1].Group != "" {
		t.Fatalf("解散后任务数应保持 2 且分组清空：%+v", got.Tasks)
	}
}

func TestProjectSettingsServerAndAccountGroups(t *testing.T) {
	app, s := testApp(t, config{confirm: func(_, _ string) bool { return true }})
	srv := s.AddServer(domain.Server{Name: "生产机A", Host: "10.0.0.1"})
	acc := s.AddAccount(domain.Account{Name: "GitHub 主号", Group: "全局组"})
	p, err := s.Add(mkProject(t, "srv-acc-grp"), "srv-acc-grp")
	if err != nil {
		t.Fatal(err)
	}
	s.Update(p.ID, func(p *domain.Project) {
		p.Servers = []domain.ProjectServer{{ServerID: srv.ID}}
		p.Accounts = []domain.ProjectAccount{{AccountID: acc.ID}}
	})

	// 服务器分组：新建、指派、服务器列表页标记、重命名、解散。
	st := app.ProjSettingsController()
	tt := openProjSettings(t, app, p.ID, 1280, 960)
	jumpToSettingsSection(t, tt, st, projsettingsstate.SectionServers, "服务器分组")
	replaceInput(t, tt, "新建服务器分组名称", "生产")
	tt.Key(0, ui.KeyEnter)
	if err := tt.Click("服务器分组：生产机A"); err != nil {
		t.Fatalf("打开服务器分组下拉：%v", err)
	}
	if err := tt.Click("生产"); err != nil {
		t.Fatalf("选择服务器分组「生产」：%v", err)
	}
	if got, _ := s.ByID(p.ID); got.Servers[0].Group != "生产" {
		t.Fatalf("服务器引用分组应为生产：%+v", got.Servers)
	}

	// 切到服务器页签：行内显示分组标记，点选引用仍然正常。
	app.router.Push(projectRoute(p.ID, tabNames[4]))
	srvTT := ui.NewTester(app.View, 1280, 860)
	if !srvTT.HasText("分组：生产") {
		t.Errorf("服务器页引用行应显示分组标记：%q", srvTT.Texts())
	}
	if err := srvTT.Click(srv.Name); err != nil {
		t.Errorf("服务器引用行仍可点击选中：%v", err)
	}

	// 重命名服务器分组并解散。
	tt = openProjSettings(t, app, p.ID, 1280, 960)
	jumpToSettingsSection(t, tt, st, projsettingsstate.SectionServers, "服务器分组")
	if err := tt.Click("重命名分组：生产"); err != nil {
		t.Fatal(err)
	}
	replaceInput(t, tt, "分组新名称", "线上")
	if err := tt.Click("保存分组重命名"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.ByID(p.ID); got.Servers[0].Group != "线上" {
		t.Fatalf("服务器引用应随重命名改为线上：%+v", got.Servers)
	}
	if err := tt.Click("解散分组：线上"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.ByID(p.ID); len(got.Servers) != 1 || got.Servers[0].Group != "" {
		t.Fatalf("解散服务器分组不应删除引用且要清空分组：%+v", got.Servers)
	}

	// 账号分组：新建、指派、列表页标记、重命名、解散；全局 Account.Group 绝不变。
	tt = openProjSettings(t, app, p.ID, 1280, 960)
	jumpToSettingsSection(t, tt, st, projsettingsstate.SectionAccounts, "账号分组")
	if !tt.HasText("项目内分组，不影响全局账号库的分组") {
		t.Errorf("账号分组页应有说明文案：%q", tt.Texts())
	}
	replaceInput(t, tt, "新建账号分组名称", "工作")
	tt.Key(0, ui.KeyEnter)
	if err := tt.Click("账号分组：GitHub 主号"); err != nil {
		t.Fatalf("打开账号分组下拉：%v", err)
	}
	if err := tt.Click("工作"); err != nil {
		t.Fatalf("选择账号分组「工作」：%v", err)
	}
	if got, _ := s.ByID(p.ID); got.Accounts[0].Group != "工作" {
		t.Fatalf("账号引用分组应为工作：%+v", got.Accounts)
	}

	app.router.Push(projectRoute(p.ID, tabNames[accountTabIndex]))
	accTT := ui.NewTester(app.View, 1280, 860)
	if !accTT.HasText("分组：工作") {
		t.Errorf("账号页引用行应显示分组标记：%q", accTT.Texts())
	}
	if err := accTT.Click(acc.Name); err != nil {
		t.Errorf("账号引用行仍可点击选中：%v", err)
	}

	tt = openProjSettings(t, app, p.ID, 1280, 960)
	jumpToSettingsSection(t, tt, st, projsettingsstate.SectionAccounts, "账号分组")
	if err := tt.Click("重命名分组：工作"); err != nil {
		t.Fatal(err)
	}
	replaceInput(t, tt, "分组新名称", "办公")
	if err := tt.Click("保存分组重命名"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("解散分组：办公"); err != nil {
		t.Fatal(err)
	}
	gotP, _ := s.ByID(p.ID)
	if len(gotP.Accounts) != 1 || gotP.Accounts[0].Group != "" {
		t.Fatalf("解散账号引用分组后引用应保留且分组清空：%+v", gotP.Accounts)
	}
	if globalAcc, _ := s.AccountByID(acc.ID); globalAcc.Group != "全局组" {
		t.Fatalf("全局账号分组绝不应被项目分组修改：%q", globalAcc.Group)
	}
}

func TestProjectSettingsDocExcludeFlow(t *testing.T) {
	projDir := mkProject(t, "doc-excl")
	for rel, content := range map[string]string{
		"README.md":           "# 保留文档",
		"draft/note.md":       "# 草稿秘密",
		"node_modules/dep.md": "# 内置忽略",
	} {
		full := filepath.Join(projDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	app, s := testApp(t, config{docs: docs.NewDocs()})
	p, err := s.Add(projDir, "doc-excl")
	if err != nil {
		t.Fatal(err)
	}
	tt := openProjSettings(t, app, p.ID, 1280, 900)
	jumpToSettingsSection(t, tt, app.ProjSettingsController(), projsettingsstate.SectionDocs, "文档排除")

	replaceInput(t, tt, "文档排除目录", "draft")
	if err := tt.Click("添加文档排除目录"); err != nil {
		t.Fatalf("添加排除目录：%v", err)
	}
	gotP, _ := s.ByID(p.ID)
	if len(gotP.DocExcludeDirs) != 1 || gotP.DocExcludeDirs[0] != "draft" {
		t.Fatalf("排除规则应保存到项目：%v", gotP.DocExcludeDirs)
	}
	st := app.docCtl.StateOf(p.ID)
	if len(st.Docs) != 1 || st.Docs[0].Rel != "README.md" {
		t.Fatalf("排除 draft 后扫描列表应只剩 README.md：%+v", st.Docs)
	}
	if app.docCtl.SearchState().Built {
		t.Error("排除规则变更后搜索索引应失效")
	}
	app.docCtl.EnsureSearchIndex()
	for _, entry := range app.docCtl.SearchState().Entries {
		if strings.HasPrefix(entry.Rel, "draft/") {
			t.Errorf("搜索索引不应包含被排除目录文件：%+v", entry)
		}
	}

	// 重复规则与非法规则提示。
	replaceInput(t, tt, "文档排除目录", "./draft/")
	tt.Key(0, ui.KeyEnter)
	if !tt.HasText("排除目录已存在：draft") {
		t.Errorf("重复规则应给出提示：%q", tt.Texts())
	}
	replaceInput(t, tt, "文档排除目录", "../secret")
	if err := tt.Click("添加文档排除目录"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("排除目录不能包含 .. 段：../secret") {
		t.Errorf("非法相对规则应给出错误：%q", tt.Texts())
	}

	// 点击 chip 上的 × 移除规则后重扫恢复。
	if err := tt.Click("移除排除目录 draft"); err != nil {
		t.Fatalf("移除排除规则 chip：%v", err)
	}
	gotP, _ = s.ByID(p.ID)
	if len(gotP.DocExcludeDirs) != 0 {
		t.Fatalf("移除后规则列表应为空：%v", gotP.DocExcludeDirs)
	}
	if len(app.docCtl.StateOf(p.ID).Docs) != 2 {
		t.Fatalf("移除排除规则后应恢复扫描 draft/note.md：%+v", app.docCtl.StateOf(p.ID).Docs)
	}
}

func TestTaskFormGroupQuickChips(t *testing.T) {
	app, s := testApp(t, config{})
	p, err := s.Add(mkProject(t, "chip-task"), "chip-task")
	if err != nil {
		t.Fatal(err)
	}
	s.Update(p.ID, func(p *domain.Project) {
		p.TaskGroups = []string{"后端", "前端"}
	})
	app.router.Push(projectRoute(p.ID, tabNames[1]))
	tt := ui.NewTester(app.View, 1200, 820)

	// 空分组时不显示 chips。
	if _, ok := tt.Find("使用分组：后端"); ok {
		t.Fatal("未新建任务表单时不应出现分组 chips")
	}
	if err := tt.Click("新建任务"); err != nil {
		t.Fatalf("点击新建任务：%v", err)
	}
	if err := tt.Click("使用分组：后端"); err != nil {
		t.Fatalf("点击使用分组 chip：%v", err)
	}
	if st := app.taskCtl.StateOf(p.ID); st.Edit == nil || st.Edit.Group != "后端" {
		t.Fatalf("点击 chip 应把草稿 Group 设为后端：%+v", app.taskCtl.StateOf(p.ID).Edit)
	}
	// 点击第二个 chip 覆盖草稿分组。
	if err := tt.Click("使用分组：前端"); err != nil {
		t.Fatalf("点击第二个分组 chip：%v", err)
	}
	if got := app.taskCtl.StateOf(p.ID).Edit.Group; got != "前端" {
		t.Errorf("再次点击 chip 应更新草稿 Group 为前端：%q", got)
	}
}
