package shell

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"portal/core"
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

// TestShortcutHints 验证各页的快捷键提示文案与概览页不显示提示。
func TestShortcutHints(t *testing.T) {
	cases := []struct{ tab, want string }{
		{tabNames[1], "⌘N 新建"},
		{tabNames[2], "⌘F 搜索"},
		{tabNames[docTabIndex], "⌘E 编辑 / 预览"},
		{tabNames[4], "⌘D 部署"},
		{tabNames[accountTabIndex], "Esc 取消"},
	}
	for _, c := range cases {
		if got := shortcutHint(c.tab); !strings.Contains(got, c.want) {
			t.Errorf("%s 的提示应含 %q，得到 %q", c.tab, c.want, got)
		}
	}
	if shortcutHint(tabNames[0]) != "" {
		t.Error("概览页不应有提示")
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
	if s := app.taskStateOf(pid); s.edit == nil {
		t.Fatalf("⌘E 应进入编辑态：%+v", s)
	}
	tt.Key(0, ui.KeyEscape)
	if app.taskStateOf(pid).edit != nil {
		t.Fatal("Esc 应取消编辑")
	}

	// ⌘R 运行选中任务
	tt.Key(ui.Cmd, ui.KeyR)
	run := app.taskStateOf(pid).runFor(taskID)
	if run == nil || run.status != statusExited {
		t.Fatalf("⌘R 应运行任务：%+v", run)
	}

	// ⌘K 清空输出
	tt.Key(ui.Cmd, ui.KeyK)
	if got := strings.Join(run.out.linesSnapshot(), "\n"); got != "" {
		t.Errorf("⌘K 应清空输出，得到 %q", got)
	}

	// ⌘N 进新建；编辑态 ⌘R 被忽略
	tt.Key(ui.Cmd, ui.KeyN)
	if s := app.taskStateOf(pid); s.edit == nil || s.edit.ID == taskID {
		t.Fatalf("⌘N 应进入新建态：%+v", s.edit)
	}
	tt.Key(ui.Cmd, ui.KeyR)
	if app.taskStateOf(pid).edit == nil {
		t.Error("编辑态 ⌘R 应被忽略")
	}
}

// TestGitShortcuts 验证 ⌘R 刷新与 ⌘F 聚焦提交搜索。
func TestGitShortcuts(t *testing.T) {
	git := &fakeGit{
		commits:  fakeCommits(1),
		branches: []core.Branch{{Name: "main", Local: true, Current: true}},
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
	if got := app.docStateOf(pid).mode; got != docModePreview {
		t.Fatalf("默认应为预览：%d", got)
	}
	tt.Key(ui.Cmd, ui.KeyE)
	if app.docStateOf(pid).mode != docModeEdit {
		t.Error("⌘E 应切到编辑")
	}
	tt.Key(ui.Cmd, ui.KeyE)
	if app.docStateOf(pid).mode != docModePreview {
		t.Error("再按 ⌘E 应回到预览")
	}

	// ⌘R：脏时先确认（取消保留草稿、确认才重载）
	state := app.docStateOf(pid)
	state.draft = "# 未保存"
	state.dirty = true
	tt.Frame()
	confirmed = false
	tt.Key(ui.Cmd, ui.KeyR)
	if app.docStateOf(pid).draft != "# 未保存" {
		t.Error("取消确认后草稿应保留")
	}
	confirmed = true
	tt.Key(ui.Cmd, ui.KeyR)
	if got := app.docStateOf(pid).draft; got != "# 内容" {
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
	app.remoteStateOf(pid).cmd = "uname -a"
	tt.Key(ui.Cmd, ui.KeyR)
	if len(remote.calls) != 1 {
		t.Errorf("⌘R 应运行远端命令：%+v", remote.calls)
	}

	// ⌘D：一键部署
	tt.Key(ui.Cmd, ui.KeyD)
	if run := deployRunOf(app, pid, sid); run == nil || run.status != statusExited {
		t.Fatalf("⌘D 应触发部署：%+v", run)
	}
}
