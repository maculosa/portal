package shell

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cc.banmao.portal/portal/internal/domain"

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

// clickFieldLabel 点击表单字段标签（按标签框中心落点）。
//
// mygo 新版 Tester.Click 增加了「点击点必须落在控件自身」的校验：表单字段的
// 无障碍标签框与输入框重叠，中心点落在输入框上时会被判定成「不是输入目标」而
// 直接报错。字段本身仍能正常聚焦，所以这里按标签框中心直接点击，保持与旧版
// Tester.Click 一致的落点语义。
//
// 参数：
//   - t：测试上下文；
//   - tt：测试器；
//   - label：标签文字（与 Find 一致）。
func clickFieldLabel(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("找不到字段标签 %q", label)
	}
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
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

// enterMetaEditing 通过页头 ⋯ 菜单进入项目信息编辑态。
func enterMetaEditing(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if err := tt.Click("更多项目操作"); err != nil {
		t.Fatalf("打开项目菜单：%v", err)
	}
	if err := tt.ChooseMenuItem("编辑项目信息"); err != nil {
		t.Fatalf("进入项目信息编辑态：%v", err)
	}
}

// TestOverviewShowsProbe 验证概览页展示探测摘要。
func TestOverviewShowsProbe(t *testing.T) {
	info := dock.Info{PathExists: true, IsGit: true, Branch: "main", Stacks: []string{"Go", "Node"}}
	app, _ := testApp(t, config{prober: fakeProber{info: info}})
	app.AddProject(mkProject(t, "probe-view"))
	tt := ui.NewTester(app.View, 900, 640)

	if !tt.HasText("main") {
		t.Errorf("缺少分支摘要，当前文本：%q", tt.Texts())
	}
	if !tt.HasText("工作区干净") {
		t.Errorf("缺少工作区状态，当前文本：%q", tt.Texts())
	}
	if !tt.HasText(goVersionLabel()) {
		t.Errorf("缺少 Go 技术栈芯片，当前文本：%q", tt.Texts())
	}
	if !tt.HasText("Node") {
		t.Errorf("缺少 Node 技术栈芯片，当前文本：%q", tt.Texts())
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

	if err := tt.Click("更多项目操作"); err != nil { // 点页头菜单按钮，使备注区失焦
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

	if err := tt.Click("打开目录"); err != nil {
		t.Fatalf("点击打开目录：%v", err)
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

	enterMetaEditing(t, tt) // 标签的移除入口只在编辑态出现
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

	enterMetaEditing(t, tt) // 名称输入框在编辑态才出现
	if err := tt.Click("项目名称"); err != nil {
		t.Fatalf("聚焦名称输入框：%v", err)
	}
	tt.Type("X")
	if got := s.Projects()[0].Name; !strings.Contains(got, "X") {
		t.Errorf("输入应写入名称，得到 %q", got)
	}
}

// TestProjectGroupsByOwner 验证按归属分组：归属名排序，且「未归属」置底。
