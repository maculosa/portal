package shell

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/platform/gitx"
	"cc.banmao.portal/portal/internal/ui/docstate"
	"cc.banmao.portal/portal/internal/ui/exec"
)

// TestTabShortcuts 验证 ⌘1–⌘6 切换页签，当前页签再按为空操作。
func TestTabShortcuts(t *testing.T) {
	app, s := testApp(t, config{})
	app.AddProject(mkProject(t, "shortcut-proj"))
	pid := s.Projects()[0].ID
	app.router.Push(projectRoute(pid, tabNames[0]))
	tt := ui.NewTester(app.View, 1100, 720)

	tt.Key(ui.Cmd, ui.Key2)
	if got := app.currentTab(); got != tabNames[1] {
		t.Fatalf("⌘2 应切到任务页，得到 %q", got)
	}
	tt.Key(ui.Cmd, ui.Key6)
	if got := app.currentTab(); got != tabNames[accountTabIndex] {
		t.Fatalf("⌘6 应切到账号页，得到 %q", got)
	}
	// 当前页签再按：路径不变
	before := app.router.Path()
	tt.Key(ui.Cmd, ui.Key6)
	if app.router.Path() != before {
		t.Errorf("当前页签再按应为空操作：%q → %q", before, app.router.Path())
	}
}

// TestShortcutHints 验证页签行提示只显示没有按钮可挂的键。
func TestShortcutHints(t *testing.T) {
	app, _ := testApp(t, config{})
	cases := []struct{ tab, want string }{
		{tabNames[2], bindingLabel(ui.Cmd, ui.KeyF) + " 搜索"},
		{tabNames[docTabIndex], bindingLabel(ui.Cmd, ui.KeyE) + " 编辑 / 预览"},
	}
	for _, c := range cases {
		if got := app.hint(c.tab); !strings.Contains(got, c.want) {
			t.Errorf("%s 的提示应含 %q，得到 %q", c.tab, c.want, got)
		}
	}
	// 有按钮承载的键（⌘N/⌘E/⌘R/⌘K/⌘D/⌘S/Esc）不再占页签行
	for _, tab := range []string{tabNames[0], tabNames[1], tabNames[4], tabNames[accountTabIndex]} {
		if got := app.hint(tab); got != "" {
			t.Errorf("%s 不应有页签行提示（键已标在按钮上），得到 %q", tab, got)
		}
	}
}

// TestShortcutLabelsOnButtons 验证快捷键标识的两种承载方式：
// 宽松区域的按钮把键位拼在文字后（「新建任务 ⌘N」）；工具栏按钮只显示图标，
// 键位放进气泡，但无障碍名仍保持纯动作名，供测试与读屏定位。
func TestShortcutLabelsOnButtons(t *testing.T) {
	// 任务页：新建任务在列表头部，是图标 + 文字；运行/清空/编辑在工具栏，只有图标。
	app, pid := tasksTestApp(t, &fakeRunner{})
	addTask(t, app, pid, "构建", "make build")
	tt := taskView(t, app, pid)
	if !tt.HasText("新建任务 " + bindingLabel(ui.Cmd, ui.KeyN)) {
		t.Errorf("任务页新建按钮应带快捷键：%q", tt.Texts())
	}
	for _, label := range []string{"运行", "清空", "编辑"} {
		if _, ok := tt.Find(label); !ok {
			t.Errorf("任务页工具栏应有名为 %q 的按钮：%q", label, tt.Texts())
		}
	}

	// 服务器页：运行与一键部署都在工具栏，只有图标。
	app2, pid2, _ := serverTabApp(t, &fakeRemote{}, config{})
	tt2 := serverTabView(t, app2, pid2)
	for _, label := range []string{"运行", "一键部署"} {
		if _, ok := tt2.Find(label); !ok {
			t.Errorf("服务器页工具栏应有名为 %q 的按钮：%q", label, tt2.Texts())
		}
	}

	// 账号页：新建账号在列表头部，是图标 + 文字。
	app3, _ := accountsTestApp(t)
	tt3 := accountView(t, app3)
	if !tt3.HasText("新建账号 " + bindingLabel(ui.Cmd, ui.KeyN)) {
		t.Errorf("账号页应标出新建快捷键：%q", tt3.Texts())
	}

	// Git 页：刷新在工具栏，只有图标。
	git := &fakeGit{
		commits:  fakeCommits(1),
		branches: []gitx.Branch{{Name: "main", Local: true, Current: true}},
	}
	app4, id4 := gitTestApp(t, git)
	tt4 := gitView(t, app4, id4)
	if _, ok := tt4.Find("刷新"); !ok {
		t.Errorf("Git 页工具栏应有刷新按钮：%q", tt4.Texts())
	}

	// 文档页：重新加载在工具栏，只有图标。
	app5, pid5, _ := docsTestApp(t, map[string]string{"a.md": "# 内容"})
	tt5 := docView(t, app5, pid5)
	if err := tt5.Click("a.md"); err != nil {
		t.Fatalf("点选文件：%v", err)
	}
	if _, ok := tt5.Find("重新加载"); !ok {
		t.Errorf("文档页工具栏应有重新加载按钮：%q", tt5.Texts())
	}
}

// TestTaskShortcuts 验证任务页快捷键：⌘N / ⌘E / Esc / ⌘R / ⌘K。
func TestTaskShortcuts(t *testing.T) {
	runner := &fakeRunner{lines: []string{"done"}, code: 0}
	app, pid := tasksTestApp(t, runner)
	taskID := addTask(t, app, pid, "构建", "make build")
	tt := taskView(t, app, pid)

	// ⌘E 进编辑、Esc 取消
	tt.Key(ui.Cmd, ui.KeyE)
	if s := app.taskCtl.StateOf(pid); s.Edit == nil {
		t.Fatalf("⌘E 应进入编辑态：%+v", s)
	}
	tt.Key(0, ui.KeyEscape)
	if app.taskCtl.StateOf(pid).Edit != nil {
		t.Fatal("Esc 应取消编辑")
	}

	// ⌘R 运行选中任务
	tt.Key(ui.Cmd, ui.KeyR)
	run := app.taskCtl.StateOf(pid).RunFor(taskID)
	if run == nil || run.Status != exec.StatusExited {
		t.Fatalf("⌘R 应运行任务：%+v", run)
	}

	// ⌘⇧K 清空输出（⌘K 留给命令面板）
	tt.Key(ui.Cmd|ui.Shift, ui.KeyK)
	if got := strings.Join(run.Out.LinesSnapshot(), "\n"); got != "" {
		t.Errorf("⌘⇧K 应清空输出，得到 %q", got)
	}

	// ⌘N 进新建；编辑态 ⌘R 被忽略
	tt.Key(ui.Cmd, ui.KeyN)
	if s := app.taskCtl.StateOf(pid); s.Edit == nil || s.Edit.ID == taskID {
		t.Fatalf("⌘N 应进入新建态：%+v", s.Edit)
	}
	tt.Key(ui.Cmd, ui.KeyR)
	if app.taskCtl.StateOf(pid).Edit == nil {
		t.Error("编辑态 ⌘R 应被忽略")
	}
}

// TestGitShortcuts 验证 ⌘R 刷新与 ⌘F 聚焦提交搜索。
func TestGitShortcuts(t *testing.T) {
	git := &fakeGit{
		commits:  fakeCommits(1),
		branches: []gitx.Branch{{Name: "main", Local: true, Current: true}},
	}
	app, id := gitTestApp(t, git)
	tt := gitView(t, app, id)
	calls := len(git.logCalls)

	tt.Key(ui.Cmd, ui.KeyR)
	if len(git.logCalls) <= calls {
		t.Errorf("⌘R 应触发重新加载：%d → %d", calls, len(git.logCalls))
	}

	tt.Key(ui.Cmd, ui.KeyF)
	if !tt.Focused("搜索提交") {
		t.Error("⌘F 应聚焦提交搜索框")
	}
}

// TestDocShortcuts 验证 ⌘E 切换编辑 / 预览与 ⌘R 重载（脏时仍先确认）。
func TestDocShortcuts(t *testing.T) {
	app, pid, _ := docsTestApp(t, map[string]string{"a.md": "# 内容"})
	confirmed := true
	app.confirm = func(string, string) bool { return confirmed }
	tt := docView(t, app, pid)
	if err := tt.Click("a.md"); err != nil {
		t.Fatalf("点选文件：%v", err)
	}

	// 默认预览 → ⌘E 编辑 → 再按回预览
	if got := app.docCtl.StateOf(pid).Mode; got != docstate.ModePreview {
		t.Fatalf("默认应为预览：%d", got)
	}
	tt.Key(ui.Cmd, ui.KeyE)
	if app.docCtl.StateOf(pid).Mode != docstate.ModeEdit {
		t.Error("⌘E 应切到编辑")
	}
	tt.Key(ui.Cmd, ui.KeyE)
	if app.docCtl.StateOf(pid).Mode != docstate.ModePreview {
		t.Error("再按 ⌘E 应回到预览")
	}

	// ⌘R：脏时先确认（取消保留草稿、确认才重载）
	state := app.docCtl.StateOf(pid)
	state.Draft = "# 未保存"
	state.Dirty = true
	tt.Frame()
	confirmed = false
	tt.Key(ui.Cmd, ui.KeyR)
	if app.docCtl.StateOf(pid).Draft != "# 未保存" {
		t.Error("取消确认后草稿应保留")
	}
	confirmed = true
	tt.Key(ui.Cmd, ui.KeyR)
	if got := app.docCtl.StateOf(pid).Draft; got != "# 内容" {
		t.Errorf("确认后应重载磁盘内容，得到 %q", got)
	}
}

// TestServerTabShortcuts 验证 ⌘R 运行远端命令与 ⌘D 一键部署。
func TestServerTabShortcuts(t *testing.T) {
	remote := &fakeRemote{lines: []string{"ok"}, code: 0}
	runner := &fakeRunner{lines: []string{"built"}, code: 0}
	sync := &fakeSync{lines: []string{"sent"}}
	app, pid, sid := serverTabDeployApp(t, runner, remote, sync, config{})
	tt := serverTabView(t, app, pid)

	// ⌘R：命令非空时运行
	app.remoteCtl.StateOf(pid).Cmd = "uname -a"
	tt.Key(ui.Cmd, ui.KeyR)
	if len(remote.calls) != 1 {
		t.Errorf("⌘R 应运行远端命令：%+v", remote.calls)
	}

	// ⌘D：一键部署
	tt.Key(ui.Cmd, ui.KeyD)
	if run := deployRunOf(app, pid, sid); run == nil || run.Status != exec.StatusExited {
		t.Fatalf("⌘D 应触发部署：%+v", run)
	}
}
