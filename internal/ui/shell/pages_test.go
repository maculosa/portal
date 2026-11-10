package shell

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/storage"
)

// TestWelcomeCopyMentionsVault 验证欢迎页把密码存储说成「本地加密库」，
// 并说明云端备份只上传密文。
func TestWelcomeCopyMentionsVault(t *testing.T) {
	app, _ := testApp(t, config{})
	tt := ui.NewTester(app.View, 900, 640)

	for _, want := range []string{"密码存本地加密库", "密码以密文上传"} {
		if !tt.HasText(want) {
			t.Errorf("欢迎页文案应包含 %q，当前文本：%q", want, tt.Texts())
		}
	}
	if tt.HasText("安全存钥匙串") {
		t.Errorf("欢迎页不应再承诺密码存钥匙串：%q", tt.Texts())
	}
}

// TestAboutShowsVaultFileAndState 验证「关于 Portal」显示密码库文件位置与当前状态。
func TestAboutShowsVaultFileAndState(t *testing.T) {
	app, s := testApp(t, config{})
	tt := ui.NewTester(app.settingsView, settingsWindowWidth, settingsWindowHeight)
	openSettingsSection(t, tt, "关于 Portal")

	path := filepath.Join(s.Dir(), vaultFileName)
	if !tt.HasText(path) {
		t.Errorf("关于页应显示密码库路径 %q，当前文本：%q", path, tt.Texts())
	}
	if !tt.HasText("未创建，密码仍存系统钥匙串") {
		t.Errorf("关于页应说明密码库尚未创建，当前文本：%q", tt.Texts())
	}
}

// TestAboutVaultStateFollowsLock 验证密码库状态随解锁 / 锁定更新。
func TestAboutVaultStateFollowsLock(t *testing.T) {
	dir := t.TempDir()
	createShellVault(t, dir, shellVaultMaster, map[string]string{})
	app, _ := testAppDir(t, dir, config{})
	tt := ui.NewTester(app.settingsView, settingsWindowWidth, settingsWindowHeight)
	openSettingsSection(t, tt, "关于 Portal")

	if !tt.HasText("已锁定，密码以密文保存") {
		t.Errorf("锁定态应显示已锁定，当前文本：%q", tt.Texts())
	}
	if err := app.vault.Unlock(shellVaultMaster); err != nil {
		t.Fatalf("解锁密码库：%v", err)
	}
	tt.Frame()
	if !tt.HasText("已解锁，密码以密文保存") {
		t.Errorf("解锁后应显示已解锁，当前文本：%q", tt.Texts())
	}
}

// shellProjectView 给应用加一个项目、进入它的概览页，并返回无窗口测试器。
func shellProjectView(t *testing.T, app *App, s *storage.Store) *ui.Tester {
	t.Helper()
	app.AddProject(mkProject(t, "proj"))
	app.router.Push(projectRoute(s.Projects()[0].ID, tabNames[0]))
	tt := ui.NewTester(app.View, 1100, 720)
	tt.Frame() // 再走一帧：分栏线读到整行宽度，上下限才算得出
	return tt
}

// TestShellCardMergesSidebarAndContent 验证侧栏与内容区同处一张卡片：
// 分栏线紧贴侧栏右缘、只有 1 DIP 宽，内容区从它右侧开始；图标栏仍是分开的一块玻璃。
func TestShellCardMergesSidebarAndContent(t *testing.T) {
	app, s := testApp(t, config{})
	tt := shellProjectView(t, app, s)

	search, ok := tt.Find("搜索项目")
	if !ok {
		t.Fatalf("找不到侧栏搜索框：%q", tt.Texts())
	}
	div, ok := tt.Find("调整侧栏宽度")
	if !ok {
		t.Fatalf("找不到侧栏与内容区之间的分栏线：%q", tt.Texts())
	}
	// 侧栏外壳有 12 DIP 内边距：卡片左缘 = 搜索框左缘 - 12，分栏线落在侧栏宽度之外。
	cardLeft := search.X - 12
	if got := div.X - cardLeft; got != app.layoutCtl.Sidebar {
		t.Errorf("分栏线应紧贴侧栏右缘（偏移 %v），实际 %v", app.layoutCtl.Sidebar, got)
	}
	if div.W != sidebarSplitLine {
		t.Errorf("分栏线应为 %v DIP，实际 %v", sidebarSplitLine, div.W)
	}
	rail, ok := tt.Find("切换到项目")
	if !ok {
		t.Fatalf("找不到图标栏入口：%q", tt.Texts())
	}
	if rail.X+rail.W > cardLeft {
		t.Errorf("图标栏应与合并卡片分开：图标栏右缘 %v，卡片左缘 %v", rail.X+rail.W, cardLeft)
	}
	tab, ok := tt.Find(tabLabels[0])
	if !ok {
		t.Fatalf("找不到页签：%q", tt.Texts())
	}
	if tab.X <= div.X {
		t.Errorf("内容区应在分栏线右侧：页签 %+v，分栏线 %+v", tab, div)
	}
}

// TestSidebarSplitDrag 验证拖动分栏线会改变侧栏宽度，两侧各留下限，
// 拖完后分栏线拿到键盘焦点，方向键还能继续微调。
func TestSidebarSplitDrag(t *testing.T) {
	app, s := testApp(t, config{})
	tt := shellProjectView(t, app, s)

	drag := func(dx float32) ui.Rect {
		t.Helper()
		tt.Frame()
		r, ok := tt.Find("调整侧栏宽度")
		if !ok {
			t.Fatal("找不到侧栏分栏线")
		}
		x, y := r.X+r.W/2, r.Y+r.H/2
		tt.Press(x, y)
		tt.Move(x+dx, y)
		tt.Release(x+dx, y)
		return r
	}

	start := app.layoutCtl.Sidebar
	drag(60)
	if app.layoutCtl.Sidebar <= start {
		t.Fatalf("向右拖动后侧栏应变宽：%v → %v", start, app.layoutCtl.Sidebar)
	}

	drag(-4000)
	if app.layoutCtl.Sidebar != minSidebarWidth {
		t.Errorf("向左拖到底应停在侧栏下限 %v，实际 %v", minSidebarWidth, app.layoutCtl.Sidebar)
	}

	drag(4000)
	after := app.layoutCtl.Sidebar
	drag(4000)
	if app.layoutCtl.Sidebar != after {
		t.Errorf("向右拖到底应停住：两次宽度 %v 与 %v 不同", after, app.layoutCtl.Sidebar)
	}
	// 卡片右缘在窗口右侧留白之内（见 View 的 Padding(4, 8, 8, 8)）。
	if content := 1100 - 8 - after; content < minContentWidth {
		t.Errorf("内容区应至少留下 %v DIP，实际 %v", minContentWidth, content)
	}

	// 拖到底时侧栏正卡在上限，方向键从「调窄」这一侧验证（拖动已把焦点给了分栏线）。
	before := app.layoutCtl.Sidebar
	tt.Key(0, ui.KeyLeft)
	tt.Frame()
	if app.layoutCtl.Sidebar >= before {
		t.Errorf("方向键应把侧栏调窄：%v → %v", before, app.layoutCtl.Sidebar)
	}
}

// TestSidebarWidthPersisted 验证侧栏宽度的默认值、写回与重启恢复。
func TestSidebarWidthPersisted(t *testing.T) {
	dir := t.TempDir()
	app, _ := testAppDir(t, dir, config{})
	if app.layoutCtl.Sidebar != defaultSidebarWidth {
		t.Fatalf("默认宽度应为 %v，得到 %v", defaultSidebarWidth, app.layoutCtl.Sidebar)
	}

	app.layoutCtl.Sidebar = 320 // 模拟用户拖动到更宽
	app.Flush()

	restarted, _ := testAppDir(t, dir, config{})
	if restarted.layoutCtl.Sidebar != 320 {
		t.Errorf("重启后应恢复宽度 320，得到 %v", restarted.layoutCtl.Sidebar)
	}
}
