package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/platform/dock"
	execpkg "cc.banmao.portal/portal/internal/platform/exec"
	"cc.banmao.portal/portal/internal/platform/keychain"
	"cc.banmao.portal/portal/internal/platform/remote"
	"cc.banmao.portal/portal/internal/storage"
)

// fakePicker 返回预设目录，替代系统目录选择对话框。
type fakePicker struct {
	dir string
	err error
}

// PickFolder 返回预设目录。
func (f fakePicker) PickFolder() (string, error) { return f.dir, f.err }

// fakeOpener 记录外部打开调用，替代系统命令。
type fakeOpener struct {
	calls []string
	err   error // 非空时模拟打开失败
}

// Open 记录一次打开调用，并按需返回错误。
func (f *fakeOpener) Open(kind dock.OpenKind, path string) error {
	f.calls = append(f.calls, string(kind)+":"+path)
	return f.err
}

// fakeProber 返回预设的探测结果，替代真实命令探测。
type fakeProber struct{ info dock.Info }

// Probe 返回预设结果。
func (f fakeProber) Probe(string) dock.Info { return f.info }

// fakeRemote 是同步的假 RemoteRunner：Start 立即回调脚本化的输出；
// hold 为真时不回调退出，交给测试用 finish 触发（用于观察运行中状态）。
type fakeRemote struct {
	lines    []string
	code     int
	codes    []int // 依次为每次 Start 的退出码；为空时用 code（用于按阶段区分结果）
	stopped  bool
	startErr error
	hold     bool

	calls   []remote.RemoteTarget // 每次 Start 的目标
	cmds    []string              // 每次 Start 的命令
	stops   int                   // Stop 调用次数
	onExit  func(code int, stopped bool)
	started int
}

// Start 记录调用并按脚本回调输出与退出。
func (f *fakeRemote) Start(target remote.RemoteTarget, command string,
	onLine func(string), onExit func(code int, stopped bool)) (execpkg.Session, error) {
	f.calls = append(f.calls, target)
	f.cmds = append(f.cmds, command)
	f.started++
	if f.startErr != nil {
		return nil, f.startErr
	}
	for _, line := range f.lines {
		onLine(line)
	}
	if f.hold {
		f.onExit = onExit
		return fakeSession{stops: &f.stops}, nil
	}
	code := f.code
	if len(f.codes) > 0 {
		code, f.codes = f.codes[0], f.codes[1:]
	}
	onExit(code, f.stopped)
	return fakeSession{stops: &f.stops}, nil
}

// finish 触发等待中的退出回调。
func (f *fakeRemote) finish(code int, stopped bool) {
	if f.onExit != nil {
		f.onExit(code, stopped)
	}
}

// fakeSSHTerminal 记录「在终端中打开」的调用。
type fakeSSHTerminal struct {
	calls []remote.RemoteTarget
	err   error
}

// OpenSSH 记录一次打开调用，并按需返回错误。
func (f *fakeSSHTerminal) OpenSSH(target remote.RemoteTarget) error {
	f.calls = append(f.calls, target)
	return f.err
}

// fakeSecrets 是内存版 SecretStore：记录调用，可注入不可用 / 错误 / 未找到。
type fakeSecrets struct {
	unsupported bool              // 为真时 Available() 为 false，其余方法返回 ErrUnsupported
	err         error             // 非空时 Set / Get / Delete 返回它
	missing     bool              // 为真时 Get 一律报告未找到
	items       map[string]string // ref → 密码（模拟钥匙串内容）
	getErrs     map[string]error  // ref → Get 返回的错误（按项注入）
	setErrs     map[string]error  // ref → Set 返回的错误（按项注入）
	deleteErrs  map[string]error  // ref → Delete 返回的错误（按项注入）
	sets        []string          // 记录写入，形如 "ref=password"
	deletes     []string          // 记录删除的 ref
}

// Available 报告钥匙串是否可用。
func (f *fakeSecrets) Available() bool { return !f.unsupported }

// Set 记录一次写入，并按需返回错误。
func (f *fakeSecrets) Set(ref, password string) error {
	if f.unsupported {
		return execpkg.ErrUnsupported
	}
	f.sets = append(f.sets, ref+"="+password)
	if err := f.setErrs[ref]; err != nil {
		return err
	}
	if f.err != nil {
		return f.err
	}
	if f.items == nil {
		f.items = map[string]string{}
	}
	f.items[ref] = password
	return nil
}

// Get 返回已存的密码，或按注入的失败 / 未找到返回。
func (f *fakeSecrets) Get(ref string) (string, error) {
	if f.unsupported {
		return "", execpkg.ErrUnsupported
	}
	if err := f.getErrs[ref]; err != nil {
		return "", err
	}
	if f.err != nil {
		return "", f.err
	}
	if f.missing {
		return "", keychain.ErrNoSecret
	}
	password, ok := f.items[ref]
	if !ok {
		return "", keychain.ErrNoSecret
	}
	return password, nil
}

// Has 报告 ref 对应的密码是否存在（不读取值）。
func (f *fakeSecrets) Has(ref string) bool {
	if f.unsupported {
		return false
	}
	_, ok := f.items[ref]
	return ok
}

// Delete 记录一次删除；不存在的项是空操作（幂等）。
func (f *fakeSecrets) Delete(ref string) error {
	if f.unsupported {
		return execpkg.ErrUnsupported
	}
	f.deletes = append(f.deletes, ref)
	if err := f.deleteErrs[ref]; err != nil {
		return err
	}
	if f.err != nil {
		return f.err
	}
	delete(f.items, ref)
	return nil
}

// seed 预置一项已保存的密码（模拟先前从界面保存过）。
func (f *fakeSecrets) seed(ref, password string) {
	if f.items == nil {
		f.items = map[string]string{}
	}
	f.items[ref] = password
}

// fakeSync 是同步的假 SyncEngine：Start 立即回调脚本化的输出与退出；
// hold 为真时不回调退出，交给测试用 finish 触发（用于观察部署进行中的状态）。
type fakeSync struct {
	lines    []string
	code     int
	stopped  bool
	startErr error
	hold     bool

	targets []remote.RemoteTarget
	locals  []string
	opts    []remote.SyncOptions
	stops   int // Stop 调用次数
	onExit  func(code int, stopped bool)
	started int
}

// Start 记录调用并按脚本回调输出与退出。
func (f *fakeSync) Start(target remote.RemoteTarget, local string, opts remote.SyncOptions,
	onLine func(string), onExit func(code int, stopped bool)) (execpkg.Session, error) {
	f.targets = append(f.targets, target)
	f.locals = append(f.locals, local)
	f.opts = append(f.opts, opts)
	f.started++
	if f.startErr != nil {
		return nil, f.startErr
	}
	for _, line := range f.lines {
		onLine(line)
	}
	if f.hold {
		f.onExit = onExit
		return fakeSession{stops: &f.stops}, nil
	}
	onExit(f.code, f.stopped)
	return fakeSession{stops: &f.stops}, nil
}

// finish 触发等待中的退出回调。
func (f *fakeSync) finish(code int, stopped bool) {
	if f.onExit != nil {
		f.onExit(code, stopped)
	}
}

// testApp 构造使用临时数据目录与假依赖的应用。
func testApp(t *testing.T, cfg config) (*App, *storage.Store) {
	t.Helper()
	return testAppDir(t, t.TempDir(), cfg)
}

// testAppDir 与 testApp 相同，但数据目录由调用方提供
// （落盘类用例用它重新 Load 同一目录，验证改动真的写进了 portal.json）。
func testAppDir(t *testing.T, dir string, cfg config) (*App, *storage.Store) {
	t.Helper()
	s, err := storage.Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.opener == nil {
		cfg.opener = &fakeOpener{}
	}
	if cfg.gitReader == nil {
		cfg.gitReader = &fakeGit{}
	}
	if cfg.runner == nil {
		cfg.runner = &fakeRunner{}
	}
	if cfg.docs == nil {
		cfg.docs = newFakeDocs(nil)
	}
	if cfg.remote == nil {
		cfg.remote = &fakeRemote{}
	}
	if cfg.sshTerminal == nil {
		cfg.sshTerminal = &fakeSSHTerminal{}
	}
	if cfg.secrets == nil {
		cfg.secrets = &fakeSecrets{}
	}
	if cfg.sync == nil {
		cfg.sync = &fakeSync{}
	}
	if cfg.nutstore == nil {
		cfg.nutstore = &fakeNutstore{} // 单元测试里不发真实网络请求
	}
	if cfg.clipboard == nil {
		cfg.clipboard = &fakeClipboard{} // 单元测试里不碰系统剪贴板
	}
	if cfg.notify == nil {
		cfg.notify = func(string, string) error { return nil } // 单元测试里不发真实通知
	}
	if cfg.vaultParams == (domain.KDFParams{}) {
		cfg.vaultParams = shellVaultParams // 测试用低成本 Argon2 参数
	}
	app := newApp(s, cfg)
	// 无头环境出帧不按真实时钟推进，路由过场动画会一直「进行中」并吞掉紧随的点击；
	// 测试里关掉过场（生产窗口保留滑入 / 淡入）。
	app.router.Transition = ui.TransitionNone
	return app, s
}

// openSettingsSection 切到设置窗口左侧的某个分类（点击该分类项）。
// 设置窗口是左分类 + 右内容的布局，用例要先切到目标分类才能操作其中的控件。
func openSettingsSection(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click("设置分类：" + label); err != nil {
		t.Fatalf("切换到设置分类 %q：%v", label, err)
	}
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

	if !tt.HasText("项目 · 服务器 · 账号资产管理工具") {
		t.Fatalf("空库应显示引导页，当前文本：%q", tt.Texts())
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

// TestAddProjectPickerCancelAndError 验证目录选择器的取消与失败分支。
func TestAddProjectPickerCancelAndError(t *testing.T) {
	app, s := testApp(t, config{picker: fakePicker{dir: ""}}) // 用户取消
	app.AddProjectByPicker()
	if len(s.Projects()) != 0 || app.pending != "" {
		t.Errorf("取消不应添加项目也不提示：%+v pending=%q", s.Projects(), app.pending)
	}

	app2, s2 := testApp(t, config{picker: fakePicker{err: errors.New("对话框不可用")}})
	app2.AddProjectByPicker()
	if len(s2.Projects()) != 0 || app2.pending == "" {
		t.Errorf("选择器失败应提示：%+v pending=%q", s2.Projects(), app2.pending)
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
	if !tt.HasText("仓库还没有提交") {
		t.Errorf("Git 页应显示空仓库说明：%q", tt.Texts())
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
	s, err := storage.Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	first, _ := s.Add(filepath.Join(t.TempDir(), "one"), "")
	second, _ := s.Add(filepath.Join(t.TempDir(), "two"), "")
	s.Update(first.ID, func(p *domain.Project) { p.LastOpenedAt = time.Now().Add(-time.Hour) })
	s.Update(second.ID, func(p *domain.Project) { p.LastOpenedAt = time.Now() })

	if got, want := startPath(s), projectRoute(second.ID, "overview"); got != want {
		t.Errorf("启动路由为 %q，期望 %q", got, want)
	}
}

// TestProbeFillsState 验证选中项目后探测结果进入状态（假探测器同步返回）。
func TestProbeFillsState(t *testing.T) {
	app, s := testApp(t, config{prober: fakeProber{info: dock.Info{PathExists: true, IsGit: true, Branch: "main"}}})
	app.AddProject(mkProject(t, "probe"))

	info, found, probing := app.probeCtl.State(s.Projects()[0].ID)
	if !found || probing {
		t.Fatalf("同步返回的假探测器应有结果且不在探测中：found=%v probing=%v", found, probing)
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

// TestOverviewShowsProbe 验证概览页展示探测摘要。
func TestOverviewShowsProbe(t *testing.T) {
	info := dock.Info{PathExists: true, IsGit: true, Branch: "main", Stacks: []string{"Go", "Node"}}
	app, _ := testApp(t, config{prober: fakeProber{info: info}})
	app.AddProject(mkProject(t, "probe-view"))
	tt := ui.NewTester(app.View, 900, 640)

	if !tt.HasText("Git：main（工作区干净）") {
		t.Errorf("缺少 git 摘要，当前文本：%q", tt.Texts())
	}
	if !tt.HasText("技术栈：Go、Node") {
		t.Errorf("缺少技术栈摘要，当前文本：%q", tt.Texts())
	}
}

// TestOverviewWarnsMissingPath 验证目录不存在时概览页给出警示。
func TestOverviewWarnsMissingPath(t *testing.T) {
	app, _ := testApp(t, config{prober: fakeProber{info: dock.Info{PathExists: false}}})
	app.AddProject(mkProject(t, "gone-dir"))
	tt := ui.NewTester(app.View, 900, 640)

	if !tt.HasText("目录不存在，可能已被移动或删除") {
		t.Errorf("缺少失效警示，当前文本：%q", tt.Texts())
	}
}

// TestNotesSavedOnBlur 验证备注在失焦时写入数据。
func TestNotesSavedOnBlur(t *testing.T) {
	app, s := testApp(t, config{})
	app.AddProject(mkProject(t, "notes-blur"))
	tt := ui.NewTester(app.View, 900, 640)

	if err := tt.Click("备注编辑区"); err != nil {
		t.Fatalf("聚焦备注区：%v", err)
	}
	tt.Type("构建用 make build")
	if got := *app.notesCtl.Text(); got != "构建用 make build" {
		t.Fatalf("草稿未写入：%q", got)
	}

	if err := tt.Click("编辑"); err != nil { // 点「项目信息」的编辑按钮，使备注区失焦
		t.Fatalf("切换焦点：%v", err)
	}
	if got := s.Projects()[0].Notes; got != "构建用 make build" {
		t.Errorf("失焦后应保存备注，数据为 %q", got)
	}
}

// TestNotesSavedWhenLeavingOverview 验证切走页签时备注草稿立即落盘。
func TestNotesSavedWhenLeavingOverview(t *testing.T) {
	app, s := testApp(t, config{})
	app.AddProject(mkProject(t, "notes-tab"))
	tt := ui.NewTester(app.View, 900, 640)

	if err := tt.Click("备注编辑区"); err != nil {
		t.Fatalf("聚焦备注区：%v", err)
	}
	tt.Type("切页签前写下")
	if err := tt.Click("任务"); err != nil {
		t.Fatalf("切换到任务页签：%v", err)
	}
	if got := s.Projects()[0].Notes; got != "切页签前写下" {
		t.Errorf("离开概览页时备注应落盘，数据为 %q", got)
	}
}

// TestQuickActionCallsOpener 验证快捷操作把路径交给外部打开器。
func TestQuickActionCallsOpener(t *testing.T) {
	opener := &fakeOpener{}
	app, s := testApp(t, config{opener: opener})
	app.AddProject(mkProject(t, "open-me"))
	tt := ui.NewTester(app.View, 900, 640)

	if err := tt.Click("在访达中显示"); err != nil {
		t.Fatalf("点击快捷操作：%v", err)
	}
	if len(opener.calls) != 1 {
		t.Fatalf("应调用打开器一次，得到 %v", opener.calls)
	}
	want := string(dock.KindFinder) + ":" + s.Projects()[0].Path
	if opener.calls[0] != want {
		t.Errorf("打开调用为 %q，期望 %q", opener.calls[0], want)
	}
}

// TestTagAddAndRemove 验证标签的添加、去重与移除。
func TestTagAddAndRemove(t *testing.T) {
	app, s := testApp(t, config{})
	app.AddProject(mkProject(t, "tags"))
	p, _ := s.ByID(s.Projects()[0].ID)

	app.addTag(p, "  go  ")
	if len(p.Tags) != 1 || p.Tags[0] != "go" {
		t.Fatalf("标签应去掉空白后添加：%v", p.Tags)
	}
	app.addTag(p, "go")
	if len(p.Tags) != 1 {
		t.Errorf("重复标签不应再次添加：%v", p.Tags)
	}
	app.addTag(p, "web")
	app.removeTag(p, 0)
	if len(p.Tags) != 1 || p.Tags[0] != "web" {
		t.Errorf("移除首个标签后应剩 web：%v", p.Tags)
	}
}

// TestTagChipRemovedByClick 验证点击标签上的 × 可移除该标签。
func TestTagChipRemovedByClick(t *testing.T) {
	app, s := testApp(t, config{})
	app.AddProject(mkProject(t, "chip"))
	p, _ := s.ByID(s.Projects()[0].ID)
	app.addTag(p, "go")
	tt := ui.NewTester(app.View, 900, 640)

	if err := tt.Click("编辑"); err != nil { // 标签的移除入口只在编辑态出现
		t.Fatalf("进入项目信息编辑态：%v", err)
	}
	if err := tt.Click("移除标签 go"); err != nil {
		t.Fatalf("点击标签移除按钮：%v", err)
	}
	if len(p.Tags) != 0 {
		t.Errorf("点击 × 后标签应被移除，得到 %v", p.Tags)
	}
}

// TestSidebarMarksMissingPath 验证已探测出目录失效的项目在侧边栏带「!」标记。
func TestSidebarMarksMissingPath(t *testing.T) {
	app, _ := testApp(t, config{prober: fakeProber{info: dock.Info{PathExists: false}}})
	app.AddProject(mkProject(t, "lost"))
	tt := ui.NewTester(app.View, 900, 640)

	if !tt.HasText("!") {
		t.Errorf("失效项目应有标记，当前文本：%q", tt.Texts())
	}
}

// TestWarningSurfacesAsToast 验证数据文件损坏的警告会作为首帧提示显示并清空。
func TestWarningSurfacesAsToast(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "portal.json"), []byte("坏文件"), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := storage.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	app := newApp(s, config{})
	if app.pending == "" {
		t.Fatal("损坏警告应作为待显示提示")
	}
	ui.NewTester(app.View, 900, 640)
	if app.pending != "" {
		t.Error("首帧之后待显示提示应被清空")
	}
}

// TestOpenFailureNotifies 验证打开外部程序失败时给出提示。
func TestOpenFailureNotifies(t *testing.T) {
	app, _ := testApp(t, config{opener: &fakeOpener{err: errBoom}})
	app.AddProject(mkProject(t, "no-editor"))
	app.openIn(dock.KindEditor, "/tmp/x")
	if app.pending == "" {
		t.Error("打开失败应有提示")
	}
}

// TestOpenInRejectsNonWebURL 验证只有 http/https 链接会交给系统打开，
// 恢复数据里的 file://、smb:// 等协议不会触发系统处理程序。
func TestOpenInRejectsNonWebURL(t *testing.T) {
	opener := &fakeOpener{}
	app, _ := testApp(t, config{opener: opener})
	for _, url := range []string{"file:///tmp/evil.app", "smb://nas/share", "x-apple.systempreferences:x"} {
		app.openIn(dock.KindURL, url)
	}
	if len(opener.calls) != 0 {
		t.Fatalf("非网页链接不应交给系统打开：%v", opener.calls)
	}
	if app.pending == "" {
		t.Error("被拒绝的链接应有提示")
	}

	app.openIn(dock.KindURL, "https://example.com")
	if len(opener.calls) != 1 {
		t.Fatalf("https 链接应被打开：%v", opener.calls)
	}
}

// errBoom 是测试用的固定错误。
var errBoom = errors.New("boom")

// TestNameEditPersists 验证就地编辑名称会写入数据。
func TestNameEditPersists(t *testing.T) {
	app, s := testApp(t, config{})
	app.AddProject(mkProject(t, "rename"))
	tt := ui.NewTester(app.View, 900, 640)

	if err := tt.Click("编辑"); err != nil { // 名称输入框在编辑态才出现
		t.Fatalf("进入项目信息编辑态：%v", err)
	}
	if err := tt.Click("项目名称"); err != nil {
		t.Fatalf("聚焦名称输入框：%v", err)
	}
	tt.Type("X")
	if got := s.Projects()[0].Name; !strings.Contains(got, "X") {
		t.Errorf("输入应写入名称，得到 %q", got)
	}
}

// TestProjectGroupsByOwner 验证按归属分组：归属名排序，且「未归属」置底。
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
func TestProjectMenu(t *testing.T) {
	opener := &fakeOpener{}
	app, s := testApp(t, config{opener: opener, confirm: func(string, string) bool { return true }})
	app.AddProject(mkProject(t, "demo"))
	soloDir := mkProject(t, "solo")
	app.AddProject(soloDir)
	first, second := s.Projects()[0], s.Projects()[1]
	tt := ui.NewTester(app.View, 1100, 720)

	// 右键「solo」：菜单条目固定（分隔线为 "-"）
	if err := tt.RightClick("solo"); err != nil {
		t.Fatalf("右键项目项：%v", err)
	}
	want := []string{"在访达中显示", "在终端中打开", "用编辑器打开", "复制路径", "-", "置顶", "-", "从清单中移除"}
	if got := tt.Menu(); !slices.Equal(got, want) {
		t.Fatalf("菜单条目为 %q，期望 %q", got, want)
	}

	// 打开三件套：分别调 opener
	for _, step := range []struct{ item, want string }{
		{"在访达中显示", "finder:" + soloDir},
		{"在终端中打开", "terminal:" + soloDir},
		{"用编辑器打开", "editor:" + soloDir},
	} {
		if err := tt.RightClick("solo"); err != nil {
			t.Fatalf("右键项目项：%v", err)
		}
		if err := tt.ChooseMenuItem(step.item); err != nil {
			t.Fatalf("选择 %s：%v", step.item, err)
		}
		if !slices.Contains(opener.calls, step.want) {
			t.Errorf("%s 调用为 %q，期望含 %q", step.item, opener.calls, step.want)
		}
	}

	// 复制路径：写入剪贴板
	if err := tt.RightClick("solo"); err != nil {
		t.Fatalf("右键项目项：%v", err)
	}
	if err := tt.ChooseMenuItem("复制路径"); err != nil {
		t.Fatalf("选择复制路径：%v", err)
	}
	if got := tt.Clipboard(); got != soloDir {
		t.Errorf("剪贴板应为项目路径，得到 %q", got)
	}

	// 置顶：落盘、移到库首并提示；菜单变「取消置顶」，再选取消
	if err := tt.RightClick("solo"); err != nil {
		t.Fatalf("右键项目项：%v", err)
	}
	if err := tt.ChooseMenuItem("置顶"); err != nil {
		t.Fatalf("选择置顶：%v", err)
	}
	if got, _ := s.ByID(second.ID); got.PinnedAt.IsZero() {
		t.Error("置顶应落盘")
	}
	if got := projectIDs(s.Projects()); got[0] != second.ID {
		t.Errorf("置顶的项目应排到库首：%v", got)
	}
	if !tt.HasText("已置顶：solo") {
		t.Errorf("应提示已置顶：%q", tt.Texts())
	}
	if err := tt.RightClick("solo"); err != nil {
		t.Fatalf("右键项目项：%v", err)
	}
	if got := tt.Menu(); !slices.Contains(got, "取消置顶") {
		t.Fatalf("已置顶的项目应显示取消置顶：%q", got)
	}
	if err := tt.ChooseMenuItem("取消置顶"); err != nil {
		t.Fatalf("选择取消置顶：%v", err)
	}
	if got, _ := s.ByID(second.ID); !got.PinnedAt.IsZero() {
		t.Error("取消置顶应清掉置顶时间")
	}

	// 从清单中移除：确认后删除（确认已注入为同意）
	if err := tt.RightClick("solo"); err != nil {
		t.Fatalf("右键项目项：%v", err)
	}
	if err := tt.ChooseMenuItem("从清单中移除"); err != nil {
		t.Fatalf("选择从清单中移除：%v", err)
	}
	if len(s.Projects()) != 1 || s.Projects()[0].ID != first.ID {
		t.Errorf("项目应被移除：%+v", s.Projects())
	}
}

// TestProjectListShortcuts 验证项目模块的列表快捷键：
// ⌘P 置顶 / 取消置顶、⌘⇧C 复制路径、⌘⇧F / ⌘⇧T / ⌘⇧E 打开、⌘⌫ 移除。
func TestProjectListShortcuts(t *testing.T) {
	opener := &fakeOpener{}
	app, s := testApp(t, config{opener: opener, confirm: func(string, string) bool { return true }})
	dir := mkProject(t, "demo")
	app.AddProject(dir)
	pid := s.Projects()[0].ID
	tt := ui.NewTester(app.View, 1100, 720)

	tt.Key(ui.Cmd, ui.KeyP)
	if got, _ := s.ByID(pid); got.PinnedAt.IsZero() {
		t.Error("⌘P 应置顶当前项目")
	}
	if !tt.HasText("已置顶：demo") {
		t.Errorf("应有置顶提示：%q", tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyP)
	if got, _ := s.ByID(pid); !got.PinnedAt.IsZero() {
		t.Error("再按 ⌘P 应取消置顶")
	}

	tt.Key(ui.Cmd|ui.Shift, ui.KeyC)
	if got := tt.Clipboard(); got != dir {
		t.Errorf("⌘⇧C 应复制路径，剪贴板为 %q", got)
	}
	for _, step := range []struct {
		key  ui.Key
		want string
	}{
		{ui.KeyF, "finder:" + dir},
		{ui.KeyT, "terminal:" + dir},
		{ui.KeyE, "editor:" + dir},
	} {
		tt.Key(ui.Cmd|ui.Shift, step.key)
		if !slices.Contains(opener.calls, step.want) {
			t.Errorf("调用为 %q，期望含 %q", opener.calls, step.want)
		}
	}

	// ⌘⌫ 只在概览页签移除项目：其它页签的焦点在页内列表，容易误删项目。
	if err := tt.Click("任务"); err != nil {
		t.Fatalf("切到任务页签：%v", err)
	}
	tt.Key(ui.Cmd, ui.KeyBackspace)
	if len(s.Projects()) != 1 {
		t.Fatalf("任务页签下 ⌘⌫ 不应移除项目：%+v", s.Projects())
	}
	if !tt.HasText("在「概览」页签可按 ⌘⌫ 移除项目") {
		t.Errorf("应提示快捷键的生效页签：%q", tt.Texts())
	}
	if err := tt.Click("概览"); err != nil {
		t.Fatalf("切回概览页签：%v", err)
	}
	tt.Key(ui.Cmd, ui.KeyBackspace)
	if len(s.Projects()) != 0 {
		t.Errorf("⌘⌫ 应移除当前项目：%+v", s.Projects())
	}
}

// TestProjectDragReorder 验证项目拖拽排序：组内换位并落盘；
// 跨组与跨置顶段无效；搜索过滤时禁用。
func TestProjectDragReorder(t *testing.T) {
	dir := t.TempDir()
	app, s := testAppDir(t, dir, config{})
	for _, name := range []string{"alpha", "beta", "gamma", "solo"} {
		app.AddProject(mkProject(t, name))
	}
	ps := s.Projects()
	work := []string{ps[0].ID, ps[1].ID, ps[2].ID}
	for _, id := range work {
		s.Update(id, func(p *domain.Project) { p.Owner = "工作" })
	}
	s.Update(ps[3].ID, func(p *domain.Project) { p.Owner = "个人" })
	app.openProject(work[0])
	tt := ui.NewTester(app.View, 1100, 720)

	// 组内换位：alpha 拖到 gamma → 工作组内变 beta, gamma, alpha
	// 显示与库内顺序：个人组 solo（标签字母序在前、单项目仍成组）→ 工作组
	x, y := centerOf(t, tt, "gamma")
	dragCard(t, tt, "alpha", x, y)
	want := []string{ps[3].ID, work[1], work[2], work[0]}
	if got := projectIDs(s.Projects()); !slices.Equal(got, want) {
		t.Errorf("组内换位后顺序应为 %v，得到 %v", want, got)
	}
	again, err := storage.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := projectIDs(again.Projects()); !slices.Equal(got, want) {
		t.Errorf("顺序应已落盘：%v", got)
	}

	// 跨组无效：beta 拖到 solo（不同标签组）
	x, y = centerOf(t, tt, "solo")
	dragCard(t, tt, "beta", x, y)
	if got := projectIDs(s.Projects()); !slices.Equal(got, want) {
		t.Errorf("跨组拖拽不应改变顺序：%v", got)
	}

	// 跨段无效：alpha 置顶后（移到库首）拖到 gamma（置顶区 ↔ 普通组）
	if !s.PinProject(work[0]) {
		t.Fatal("置顶失败")
	}
	tt.Frame()
	x, y = centerOf(t, tt, "gamma")
	dragCard(t, tt, "alpha", x, y)
	pinnedOrder := []string{work[0], ps[3].ID, work[1], work[2]}
	if got := projectIDs(s.Projects()); !slices.Equal(got, pinnedOrder) {
		t.Errorf("置顶项不应被拖进普通组：%v", got)
	}

	// 搜索过滤时禁用拖拽
	if err := tt.Click("搜索项目"); err != nil {
		t.Fatalf("聚焦搜索框：%v", err)
	}
	tt.Type("a") // 命中 alpha / beta / gamma
	x, y = centerOf(t, tt, "gamma")
	dragCard(t, tt, "beta", x, y)
	if got := projectIDs(s.Projects()); !slices.Equal(got, pinnedOrder) {
		t.Errorf("搜索态拖拽应被禁用：%v", got)
	}
}

// TestProjectPinnedZoneFirst 验证置顶项目排在整个列表最前（先于标签组的项目项）。
func TestProjectPinnedZoneFirst(t *testing.T) {
	app, s := testApp(t, config{})
	for _, name := range []string{"alpha", "beta", "solo"} {
		app.AddProject(mkProject(t, name))
	}
	ps := s.Projects()
	s.Update(ps[0].ID, func(p *domain.Project) { p.Owner = "工作" })
	s.Update(ps[1].ID, func(p *domain.Project) { p.Owner = "工作" })
	if !s.PinProject(ps[2].ID) {
		t.Fatal("置顶失败")
	}
	app.openProject(ps[0].ID)
	tt := ui.NewTester(app.View, 1100, 720)

	soloRect, ok := tt.Find("solo")
	if !ok {
		t.Fatalf("置顶项目应显示：%q", tt.Texts())
	}
	betaRect, ok := tt.Find("beta")
	if !ok {
		t.Fatalf("分组内项目应显示：%q", tt.Texts())
	}
	if soloRect.Y > betaRect.Y {
		t.Errorf("置顶项目应排在标签组项目之上：solo=%v beta=%v", soloRect.Y, betaRect.Y)
	}
}

// TestProjectMoveOrder 验证项目拖拽落点的顺序计算：同段换位、跨组 / 跨段无效。
func TestProjectMoveOrder(t *testing.T) {
	now := time.Now()
	projects := []domain.Project{
		{ID: "p1", Name: "P1", PinnedAt: now},
		{ID: "w1", Name: "W1", Owner: "工作"},
		{ID: "w2", Name: "W2", Owner: "工作"},
		{ID: "x1", Name: "X1", Owner: "个人"},
		{ID: "n1", Name: "N1"},
	}
	// 显示顺序：置顶 p1 → 各组按标签字母序（个人 x1 虽是单项目仍成组、工作 w1,w2）
	// → 「未分组」的孤项 n1 平铺在最后
	if got := projectIDs(projectDisplayOrder(projects)); !slices.Equal(got, []string{"p1", "x1", "w1", "w2", "n1"}) {
		t.Fatalf("显示顺序不符：%v", got)
	}
	if got := projectMoveOrder(projects, "w1", "w2"); !slices.Equal(got, []string{"p1", "x1", "w2", "w1", "n1"}) {
		t.Errorf("组内换位：%v", got)
	}
	if got := projectMoveOrder(projects, "p1", "w1"); got != nil {
		t.Errorf("置顶项与普通项互拖应无效：%v", got)
	}
	if got := projectMoveOrder(projects, "w1", "x1"); got != nil {
		t.Errorf("跨组拖拽应无效：%v", got)
	}
	if got := projectMoveOrder(projects, "x1", "n1"); got != nil {
		t.Errorf("不同单项目分组之间应无效：%v", got)
	}
	if got := projectMoveOrder(projects, "w1", "w1"); got != nil {
		t.Errorf("落到自己身上应无效：%v", got)
	}
	twoPinned := []domain.Project{{ID: "p1", PinnedAt: now}, {ID: "p2", PinnedAt: now}}
	if got := projectMoveOrder(twoPinned, "p1", "p2"); !slices.Equal(got, []string{"p2", "p1"}) {
		t.Errorf("置顶段内换位：%v", got)
	}
}

// TestHiddenTitleBarStrip 验证隐藏标题栏后的顶部窗口条：
// 系统上报标题栏高度时内容整体下移、让出窗口条，红绿灯落在窗口条里而不是图标栏里，
// 所以图标栏保持紧凑的基准宽度；只有窗口条不占位（全屏上报为零）而控件又超出基准宽度时，
// 图标栏才加宽把红绿灯包在栏内。
func TestHiddenTitleBarStrip(t *testing.T) {
	app, _ := testApp(t, config{})
	tt := ui.NewTester(app.View, 1100, 720)

	before, ok := tt.Find("搜索项目")
	if !ok {
		t.Fatalf("找不到搜索框：%q", tt.Texts())
	}
	railBefore, ok := tt.Find("切换到项目")
	if !ok {
		t.Fatalf("找不到图标栏入口：%q", tt.Texts())
	}
	tt.SetTitleBar(ui.TitleBar{Height: 28, Left: 72})
	tt.Frame()
	after, ok := tt.Find("搜索项目")
	if !ok {
		t.Fatalf("找不到搜索框：%q", tt.Texts())
	}
	if got := after.Y - before.Y; got < 27.5 || got > 28.5 {
		t.Errorf("内容应整体下移 28（让出窗口条），实际 %v", got)
	}
	railAfter, ok := tt.Find("切换到项目")
	if !ok {
		t.Fatalf("找不到图标栏入口：%q", tt.Texts())
	}
	if railAfter.X != railBefore.X {
		t.Errorf("窗口条已让出红绿灯时，图标栏不应为它加宽：%v vs %v", railAfter.X, railBefore.X)
	}

	tt.SetTitleBar(ui.TitleBar{}) // 全屏：上报为零
	tt.Frame()
	flat, _ := tt.Find("搜索项目")
	if flat.Y != before.Y {
		t.Errorf("全屏时窗口条不应占位：%v vs %v", flat.Y, before.Y)
	}
	railFlat, _ := tt.Find("切换到项目")
	if railFlat.X != railBefore.X {
		t.Errorf("全屏时图标栏应回到基准宽度：%v vs %v", railFlat.X, railBefore.X)
	}

	// 窗口条不占位、但控件超出基准宽度：图标栏加宽到 Left+12，条目右移加宽量的一半。
	tt.SetTitleBar(ui.TitleBar{Left: 72})
	tt.Frame()
	wide, _ := tt.Find("切换到项目")
	if want := float32(72+12-railWidth) / 2; wide.X-railFlat.X != want {
		t.Errorf("窗口条不占位时图标栏应加宽包住红绿灯（条目右移 %v），实际 %v", want, wide.X-railFlat.X)
	}
}

// TestWindowTitleFollowsPage 验证窗口标题缓存跟随当前页面（测试无窗口时只更新缓存）。
func TestWindowTitleFollowsPage(t *testing.T) {
	app, s := testApp(t, config{})
	app.AddProject(mkProject(t, "title-proj"))
	pid := s.Projects()[0].ID
	tt := ui.NewTester(app.View, 1100, 720)

	if app.windowTitle != "title-proj · 概览" {
		t.Fatalf("窗口标题应为「项目 · 页签」，得到 %q", app.windowTitle)
	}
	if err := tt.Click("任务"); err != nil {
		t.Fatalf("点击任务页签：%v", err)
	}
	if app.windowTitle != "title-proj · 任务" {
		t.Errorf("切换页签后标题应跟随，得到 %q", app.windowTitle)
	}
	app.RemoveProject(pid)
	tt.Frame()
	if app.windowTitle != "Portal" {
		t.Errorf("欢迎页标题应为 Portal，得到 %q", app.windowTitle)
	}
}

// TestAskRemoveRespectsConfirmation 验证移除项目前遵循二次确认的结果。
func TestAskRemoveRespectsConfirmation(t *testing.T) {
	app, s := testApp(t, config{confirm: func(string, string) bool { return false }})
	app.AddProject(mkProject(t, "keep"))
	p, _ := s.ByID(s.Projects()[0].ID)
	app.askRemove(p)
	if len(s.Projects()) != 1 {
		t.Error("取消确认后不应移除项目")
	}

	app2, s2 := testApp(t, config{confirm: func(string, string) bool { return true }})
	app2.AddProject(mkProject(t, "remove"))
	p2, _ := s2.ByID(s2.Projects()[0].ID)
	app2.askRemove(p2)
	if len(s2.Projects()) != 0 {
		t.Error("确认后应移除项目")
	}
}
