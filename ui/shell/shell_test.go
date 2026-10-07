package shell

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"portal/core"
	"portal/store"
)

// fakePicker 返回预设目录，替代系统目录选择对话框。
type fakePicker struct {
	dir string
	err error
}

// PickFolder 返回预设目录。
func (f fakePicker) PickFolder() (string, error) { return f.dir, f.err }

// fakeOpener 记录外部打开调用，替代系统命令。
type fakeOpener struct{ calls []string }

// Open 记录一次打开调用。
func (f *fakeOpener) Open(kind core.OpenKind, path string) error {
	f.calls = append(f.calls, string(kind)+":"+path)
	return nil
}

// fakeProber 返回预设的探测结果，替代真实命令探测。
type fakeProber struct{ info core.Info }

// Probe 返回预设结果。
func (f fakeProber) Probe(string) core.Info { return f.info }

// testApp 构造使用临时数据目录与假依赖的应用。
func testApp(t *testing.T, cfg config) (*App, *store.Store) {
	t.Helper()
	s, err := store.Load(t.TempDir())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.opener == nil {
		cfg.opener = &fakeOpener{}
	}
	return newApp(s, cfg), s
}

// mkProject 在临时目录下建一个名为 name 的项目目录并返回路径。
func mkProject(t *testing.T, name string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), name)
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

// TestWelcomeAddAndSelect 验证：空库显示欢迎页 → 添加项目 → 侧边栏出现并进入概览页。
func TestWelcomeAddAndSelect(t *testing.T) {
	projectDir := mkProject(t, "demo-app")
	app, s := testApp(t, config{picker: fakePicker{dir: projectDir}})
	tt := ui.NewTester(app.View, 900, 640)

	if !tt.HasText("还没有项目，添加一个本地项目开始吧") {
		t.Fatalf("空库应显示欢迎页，当前文本：%q", tt.Texts())
	}

	if err := tt.Click("添加项目"); err != nil {
		t.Fatalf("点击添加项目：%v", err)
	}
	if len(s.Projects()) != 1 {
		t.Fatalf("应有 1 个项目，得到 %d", len(s.Projects()))
	}
	if !tt.HasText("demo-app") {
		t.Errorf("侧边栏应出现项目名，当前文本：%q", tt.Texts())
	}
	if got, want := app.router.Path(), projectRoute(s.Projects()[0].ID, "overview"); got != want {
		t.Errorf("应进入新项目，路由为 %q，期望 %q", got, want)
	}
	if !tt.HasText("概览") {
		t.Errorf("项目页应显示页签，当前文本：%q", tt.Texts())
	}
}

// TestAddRejectsNonDirectory 验证文件路径不会被添加。
func TestAddRejectsNonDirectory(t *testing.T) {
	file := filepath.Join(t.TempDir(), "a.txt")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	app, s := testApp(t, config{})
	app.AddProject(file)
	if len(s.Projects()) != 0 {
		t.Errorf("文件不应被添加：%+v", s.Projects())
	}
	if app.pending == "" {
		t.Error("应提示路径无效")
	}
}

// TestDuplicateAddSelectsExisting 验证重复添加不新增条目，只提示并选中已有项目。
func TestDuplicateAddSelectsExisting(t *testing.T) {
	dir := mkProject(t, "dup")
	app, s := testApp(t, config{})
	app.AddProject(dir)
	app.pending = ""
	app.AddProject(dir + string(filepath.Separator))

	if len(s.Projects()) != 1 {
		t.Fatalf("重复添加应保持 1 个项目，得到 %d", len(s.Projects()))
	}
	if app.currentProjectID() != s.Projects()[0].ID {
		t.Error("重复添加应选中已有项目")
	}
	if app.pending == "" {
		t.Error("重复添加应给出提示")
	}
}

// TestOnFileDrop 验证拖入的目录被添加，拖入的文件被跳过。
func TestOnFileDrop(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "dropped")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(base, "a.txt")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	app, s := testApp(t, config{})
	app.OnFileDrop(&mygo.FileDropEvent{Paths: []string{dir, file}})
	if len(s.Projects()) != 1 || s.Projects()[0].Name != "dropped" {
		t.Errorf("拖入结果异常：%+v", s.Projects())
	}
}

// TestTabNavigation 验证页签切换改变路由并显示对应页面。
func TestTabNavigation(t *testing.T) {
	app, s := testApp(t, config{})
	app.AddProject(mkProject(t, "tabs"))
	tt := ui.NewTester(app.View, 900, 640)

	if err := tt.Click("Git"); err != nil {
		t.Fatalf("点击 Git 页签：%v", err)
	}
	if got, want := app.router.Path(), projectRoute(s.Projects()[0].ID, "git"); got != want {
		t.Errorf("路由应切到 Git 页，得到 %q，期望 %q", got, want)
	}
	if !tt.HasText("在此查看提交日志与分支") {
		t.Errorf("Git 占位页内容缺失：%q", tt.Texts())
	}
}

// TestRemoveProject 验证移除后清单为空并回到欢迎页。
func TestRemoveProject(t *testing.T) {
	app, s := testApp(t, config{})
	app.AddProject(mkProject(t, "gone"))
	id := s.Projects()[0].ID

	app.RemoveProject(id)
	if len(s.Projects()) != 0 {
		t.Fatalf("移除后应为空，得到 %d", len(s.Projects()))
	}
	if app.router.Path() != pathWelcome {
		t.Errorf("移除后应回到欢迎页，得到 %q", app.router.Path())
	}
}

// TestStartPathPrefersLastOpened 验证启动时进入最近打开的项目。
func TestStartPathPrefersLastOpened(t *testing.T) {
	s, err := store.Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	first, _ := s.Add(filepath.Join(t.TempDir(), "one"), "")
	second, _ := s.Add(filepath.Join(t.TempDir(), "two"), "")
	s.Update(first.ID, func(p *store.Project) { p.LastOpenedAt = time.Now().Add(-time.Hour) })
	s.Update(second.ID, func(p *store.Project) { p.LastOpenedAt = time.Now() })

	if got, want := startPath(s), projectRoute(second.ID, "overview"); got != want {
		t.Errorf("启动路由为 %q，期望 %q", got, want)
	}
}

// TestProbeFillsState 验证选中项目后探测结果进入状态（假探测器同步返回）。
func TestProbeFillsState(t *testing.T) {
	app, s := testApp(t, config{prober: fakeProber{info: core.Info{PathExists: true, IsGit: true, Branch: "main"}}})
	app.AddProject(mkProject(t, "probe"))

	info, probing := app.probeState(s.Projects()[0].ID)
	if probing {
		t.Error("同步返回的假探测器不应停留在探测中")
	}
	if !info.IsGit || info.Branch != "main" {
		t.Errorf("探测结果未进入状态：%+v", info)
	}
}

// TestTabTablesAligned 验证页签的路由名与显示名一一对应。
func TestTabTablesAligned(t *testing.T) {
	if len(tabNames) != len(tabLabels) {
		t.Fatalf("页签表长度不一致：%d 与 %d", len(tabNames), len(tabLabels))
	}
}
