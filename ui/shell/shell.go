// Package shell 是 Portal 的界面层：根视图、侧边栏、各页面，以及系统交互的生产实现。
//
// 视图是状态的函数：App 持有全部状态，窗口每次重绘都会重新构建界面。
// 所有状态变更都发生在主线程（视图、菜单回调、窗口事件都在主线程）；
// 后台探测的结果经 win.Update 回到主线程后再写状态。
package shell

import (
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"portal/internal/platform"
	"portal/internal/storage"
)

// defaultSidebarWidth 是模块侧栏的默认宽度（DIP）。侧栏与内容区同处一张卡片，
// 中间的分栏线可按住拖动调整宽度，调整结果写回设置（Settings.SidebarWidth），下次启动沿用。
const defaultSidebarWidth = 208

// railWidth（图标栏基准宽度）等紧凑尺寸常量与模块项一起定义在 rail.go。

// pathWelcome 是欢迎页的路由路径：没有选中项目时显示。
const pathWelcome = "/"

// pathAccounts 是「账号管理」模块的路由前缀。
const pathAccounts = "/accounts"

// accountNewRoute 是新建账号的路由路径（与 /accounts/{id} 共用处理分支）。
const accountNewRoute = pathAccounts + "/new"

// accountRoute 返回账号管理页里某个账号的路由路径。
func accountRoute(id string) string { return pathAccounts + "/" + id }

// tabNames 与 tabLabels 一一对应：项目页的页签路由名与显示名。
var (
	tabNames  = []string{"overview", "tasks", "git", "docs", "servers", "accounts"}
	tabLabels = []string{"概览", "任务", "Git", "文档", "服务器", "账号"}
)

// docTabIndex 是文档页在页签里的下标（供路由与测试引用）。
const docTabIndex = 3

// accountTabIndex 是账号页在页签里的下标（供路由与测试引用）。
const accountTabIndex = 5

// App 是应用的全部状态与外部依赖。
type App struct {
	store  *storage.Store // 数据与持久化
	router *ui.Router     // 导航：路由路径即状态

	picker      platform.Picker          // 选择本地文件夹
	opener      platform.Opener          // 在外部程序中打开
	prober      platform.Prober          // 项目探测
	git         platform.GitReader       // 只读 git 查询
	runner      platform.Runner          // 任务进程启停
	docs        platform.DocReader       // 项目文档扫描与读写
	remote      platform.RemoteRunner    // 远端命令执行（经系统 ssh）
	sshTerminal platform.SSHTerminal     // 在终端中打开 ssh 会话
	secrets     platform.SecretStore     // 生效的密码存储：未创建密码库时即系统钥匙串
	sync        platform.SyncEngine      // 部署上传（rsync）
	nutstore    platform.NutstoreBackend // 坚果云备份（WebDAV）

	keychain     platform.SecretStore   // 系统钥匙串：密码库未创建时的存储，也是托管主密码的来源
	secretRouter *platform.SecretRouter // 钥匙串 / 密码库路由；未创建密码库时为 nil
	vault        *platform.Vault        // 本地加密密码库；nil 表示未创建
	vaultBroken  error                  // 启动时读取密码库失败的原因（损坏 / 不可读）
	clipboard    clipboardAPI           // 系统剪贴板；测试注入内存实现
	clip         *clipboardGuard        // 复制密码后的 30 秒清除守卫
	vaultUI      vaultUIState           // 解锁弹层与解锁后的待执行动作
	vaultStop    chan struct{}          // 闲置检查循环的停止信号；nil 表示未启动
	vaultParams  platform.KDFParams     // 创建密码库使用的 Argon2id 参数
	vaultMaster  []byte                 // 解锁期间记住的主密码（托管 / 轮换用），锁定时清零
	vaultForm    vaultFormState         // 设置页「密码库」分类的表单与会话状态

	win         *mygo.Window // 主窗口引用，创建后由 SetWindow 回填
	settingsWin *mygo.Window // 设置窗口引用；nil 表示未打开（关闭后清空）
	onboardWin  *mygo.Window // 首次使用引导窗口引用；nil 表示未打开或已完成

	openSettings windowOpener  // 打开设置窗口：生产创建真实窗口，测试注入替换
	updateCheck  func()        // 「检查更新」入口：main 传入 mygo 内置更新；nil 表示未接入
	notifySystem notifyFunc    // 系统通知：生产用 osascript，测试注入记录器
	themeApply   func(string)  // 应用界面外观：生产用 mygo.Theme；nil 表示测试环境不触达原生接口
	sched        taskScheduler // 任务定时运行：检查循环与每任务上次运行基准

	palette            paletteState // 命令面板（⌘K）的会话状态
	sidebarSearchFocus bool         // 下一帧把焦点交给侧栏过滤框（⌘F）

	query           string                   // 项目侧栏搜索词
	settingsOpen    bool                     // 设置窗口是否打开（图标栏「设置」点亮、快捷键打开）
	onboardStep     int                      // 首次引导窗口当前步骤（0 起始）
	serverQuery     string                   // 服务器侧栏搜索词
	accountQuery    string                   // 账号模块侧栏搜索词
	accountLib      accountLibState          // 「账号管理」模块的会话状态
	collapsedGroups map[string]bool          // 项目侧栏分组的折叠状态（会话级，按分组标题记）
	module          string                   // 粘性模块：路由不属于任何模块（如欢迎页）时沿用
	modulePaths     map[string]string        // 模块 → 上次停留的路由，供切换模块时回到原处
	gitPaneW        float32                  // Git 页分支面板宽度（可拖拽，退出时写回设置）
	taskPaneW       float32                  // 任务页列表宽度（可拖拽，退出时写回设置）
	docPaneW        float32                  // 文档页文件列表宽度（可拖拽，退出时写回设置）
	remotePaneW     float32                  // 服务器页引用列表宽度（可拖拽，退出时写回设置）
	accountPaneW    float32                  // 账号页列表宽度（可拖拽，退出时写回设置）
	sidebarW        float32                  // 模块侧栏宽度（分栏线可拖拽，退出时写回设置）
	probes          map[string]platform.Info // 项目 ID → 最近一次探测结果
	probing         map[string]bool          // 项目 ID → 探测进行中
	probeSeq        map[string]int           // 项目 ID → 探测代号，用于丢弃过期结果
	gitStates       map[string]*gitState     // 项目 ID → Git 页状态
	gitSeq          map[string]int           // 项目 ID → Git 加载代号，用于丢弃过期结果
	taskStates      map[string]*tasksState   // 项目 ID → 任务页状态
	docStates       map[string]*docsState    // 项目 ID → 文档页状态
	docSearch       docSearchState           // 文档正文搜索索引（进程内缓存）
	remoteStates    map[string]*remoteState  // 项目 ID → 服务器页状态
	accountStates   map[string]*accountState // 项目 ID → 账号页状态
	termApps        []platform.AppChoice     // 探测到的终端候选（设置页与默认解析共用）
	editorApps      []platform.AppChoice     // 探测到的编辑器候选
	remoteTests     map[string]*remoteTest   // 服务器 ID → 最近一次连接测试（只在内存里）
	pending         string                   // 待显示的一次性提示，下一帧作为 toast 显示
	pendingKind     toastKind                // 提示的类型：决定色标与停留时长
	pendingAction   string                   // 提示里的行动按钮文案；空为纯文本提示
	pendingRun      func()                   // 按钮动作（主线程执行）
	// 设置窗口里的提示单独一套：两个窗口同时渲染，共用一条会被先渲染的那个抢走，
	// 导致另一个窗口看不到自己操作的反馈。
	settingsPending       string
	settingsPendingKind   toastKind
	settingsPendingAction string
	settingsPendingRun    func()
	windowTitle           string                // 最近一次设置到窗口标题栏的文案（相同值不重复设置）
	tagDraft              string                // 标签输入框草稿
	metaEditing           string                // 概览页「项目信息」正处于编辑态的项目 ID；空表示只读
	ownerDraft            string                // 归属清单输入框草稿（设置页）
	nutstoreAccount       string                // 坚果云账号输入框的会话镜像（改动即落盘）
	backup                backupState           // 坚果云备份 / 恢复的会话状态
	settingsSection       string                // 设置窗口左侧选中的分类；空表示默认第一项
	shortcutRecord        string                // 正在录制快捷键的动作 ID；空表示没有在录制
	keymapCache           map[string]keyBinding // 生效键位缓存；自定义改动后置 nil 重算
	notes                 notesDraft            // 备注编辑状态
	serverDraft           *serverDraft          // 全局服务器页的表单草稿；nil 表示按已存数据装载
	serverTab             map[string]string     // 全局服务器页按服务器记的停留页签（详情 / 管理面板）；切页签不推路由
	confirm               confirmFunc           // 二次确认（测试注入以避免弹出真实对话框）
	fileSaver             fileSaver             // 导出文件的保存位置选择（测试注入以避免弹出真实对话框）

	// 设置页「导出」分区里两个「包含密码」开关：会话级、默认关、不持久化。
	exportServersSecrets  bool
	exportAccountsSecrets bool
}

// notesDraft 是备注编辑区的状态。
type notesDraft struct {
	id     string    // 草稿所属的项目 ID
	text   string    // 草稿文本
	seen   string    // 上一帧的草稿文本，用于判断输入何时停下
	edited bool      // 备注区是否曾获得焦点（用于识别失焦）
	at     time.Time // 草稿最近一次变化的时间（防抖基准）
}

// windowOpener 打开设置窗口；生产实现创建真实窗口（创建窗口要求应用已就绪），
// 测试注入替换，以便在没有原生窗口的环境里断言入口并单独驱动设置视图。
type windowOpener func()

// config 组装 App 时可替换的依赖；零值表示使用系统实现。
type config struct {
	picker      platform.Picker
	opener      platform.Opener
	prober      platform.Prober
	gitReader   platform.GitReader
	runner      platform.Runner
	docs        platform.DocReader
	remote      platform.RemoteRunner
	sshTerminal platform.SSHTerminal
	secrets     platform.SecretStore
	sync        platform.SyncEngine
	confirm     confirmFunc
	fileSaver   fileSaver
	nutstore    platform.NutstoreBackend // 坚果云备份（WebDAV）；缺省用真实实现
	settingsWin windowOpener             // 打开设置窗口；缺省用真实实现
	terms       []platform.AppChoice     // 终端候选；测试注入固定列表，缺省时真实探测
	editors     []platform.AppChoice     // 编辑器候选；同上
	clipboard   clipboardAPI             // 剪贴板；缺省用系统实现，测试注入内存实现
	notify      notifyFunc               // 系统通知；缺省用 osascript，测试注入记录器
	vaultParams platform.KDFParams       // 创建密码库的 Argon2id 参数；零值用生产默认
}

// New 加载 dir 下的数据并组装应用（生产入口）。
// dir 不存在或不可读时返回错误；数据文件损坏会被降级处理并通过首帧 toast 提示。
func New(dir string) (*App, error) {
	s, err := storage.Load(dir)
	if err != nil {
		return nil, err
	}
	return newApp(s, config{}), nil
}

// newApp 用已加载的数据与依赖组装应用，并恢复上次打开的项目。
func newApp(s *storage.Store, cfg config) *App {
	if cfg.picker == nil {
		cfg.picker = &dialogPicker{}
	}
	if cfg.fileSaver == nil {
		cfg.fileSaver = &dialogSaver{}
	}
	// 应用候选：缺省时真实探测一次（供默认选择与界面选择器共用）。
	if cfg.terms == nil || cfg.editors == nil {
		terms, editors := platform.DetectApps()
		if cfg.terms == nil {
			cfg.terms = terms
		}
		if cfg.editors == nil {
			cfg.editors = editors
		}
	}
	// 选择解析：每次打开时读最新设置并解析，切换应用后立即生效。
	chooser := appChooser{settings: s.Settings, terms: cfg.terms, editors: cfg.editors}
	if cfg.opener == nil {
		cfg.opener = platform.NewOpener(chooser)
	}
	if cfg.prober == nil {
		cfg.prober = platform.NewProber()
	}
	if cfg.gitReader == nil {
		cfg.gitReader = platform.NewGit()
	}
	if cfg.runner == nil {
		cfg.runner = platform.NewRunner()
	}
	if cfg.docs == nil {
		cfg.docs = platform.NewDocs()
	}
	if cfg.remote == nil {
		cfg.remote = platform.NewRemote()
	}
	if cfg.sshTerminal == nil {
		cfg.sshTerminal = platform.NewSSHTerminal(chooser)
	}
	if cfg.secrets == nil {
		cfg.secrets = platform.NewSecrets()
	}
	if cfg.sync == nil {
		cfg.sync = platform.NewSync()
	}
	if cfg.nutstore == nil {
		cfg.nutstore = platform.NewNutstore()
	}
	a := &App{
		store:           s,
		router:          ui.NewRouter(startPath(s)),
		picker:          cfg.picker,
		opener:          cfg.opener,
		prober:          cfg.prober,
		git:             cfg.gitReader,
		runner:          cfg.runner,
		docs:            cfg.docs,
		remote:          cfg.remote,
		sshTerminal:     cfg.sshTerminal,
		keychain:        cfg.secrets,
		secrets:         cfg.secrets,
		sync:            cfg.sync,
		nutstore:        cfg.nutstore,
		confirm:         cfg.confirm,
		fileSaver:       cfg.fileSaver,
		openSettings:    cfg.settingsWin,
		nutstoreAccount: s.Settings().NutstoreAccount,
		gitPaneW:        gitPaneWidth(s),
		taskPaneW:       taskPaneWidth(s),
		docPaneW:        docPaneWidth(s),
		remotePaneW:     remotePaneWidth(s),
		accountPaneW:    accountPaneWidth(s),
		sidebarW:        sidebarPaneWidth(s),
		modulePaths:     map[string]string{},
		collapsedGroups: map[string]bool{},
		probes:          map[string]platform.Info{},
		probing:         map[string]bool{},
		probeSeq:        map[string]int{},
		gitStates:       map[string]*gitState{},
		gitSeq:          map[string]int{},
		taskStates:      map[string]*tasksState{},
		docStates:       map[string]*docsState{},
		remoteStates:    map[string]*remoteState{},
		accountStates:   map[string]*accountState{},
		termApps:        cfg.terms,
		editorApps:      cfg.editors,
		remoteTests:     map[string]*remoteTest{},
		pending:         s.Warning(), // 启动期的非致命问题（如文件损坏已备份），首帧提示
	}
	if a.openSettings == nil {
		a.openSettings = a.showSettingsWindow // 生产：创建真实的设置窗口
	}
	if cfg.clipboard == nil {
		cfg.clipboard = systemClipboard{}
	}
	a.clipboard = cfg.clipboard
	a.clip = newClipboardGuard(cfg.clipboard)
	a.clip.post = a.postMain // 到期清理由主线程执行（与复制串行）
	if cfg.notify == nil {
		cfg.notify = systemNotify // 生产：osascript；测试注入记录器
	}
	a.notifySystem = cfg.notify
	a.vaultParams = cfg.vaultParams
	if a.vaultParams == (platform.KDFParams{}) {
		a.vaultParams = platform.DefaultKDFParams // 生产参数：64 MiB / 3 次 / 4 线程
	}
	a.openVaultAtStartup() // 有密码库时改用密码库路由（锁定态启动）
	return a
}

// SetWindow 回填窗口引用：目录对话框需要父窗口，后台探测需要窗口回写。
func (a *App) SetWindow(w *mygo.Window) {
	a.win = w
	a.rebindDialogWindows(w)
}

// NeedsOnboarding 返回用户是否尚未完成首次使用引导（main 据此决定是否弹出引导窗口）。
func (a *App) NeedsOnboarding() bool { return a.store.NeedsOnboarding() }

// ShowOnboardWindow 打开首次使用引导窗口（由 main 在启动期调用）。
func (a *App) ShowOnboardWindow() { a.showOnboardWindow() }

// SetUpdateCheck 注入「检查更新」入口（由 main 传入 mygo 内置更新的 CheckForUpdates）。
// 未注入时（测试或未接入更新的构建）设置页的按钮禁用，避免调用未启用的插件。
func (a *App) SetUpdateCheck(fn func()) { a.updateCheck = fn }

// rebindDialogWindows 把系统对话框的父窗口指向 win：设置窗口打开时指向它
// （用户正在其中操作，对话框应挂在那里），关闭时指回主窗口。
// 注入的测试替身不是 *dialogPicker / *dialogSaver，因此不受影响。
func (a *App) rebindDialogWindows(win *mygo.Window) {
	if p, ok := a.picker.(*dialogPicker); ok {
		p.win = win
	}
	if s, ok := a.fileSaver.(*dialogSaver); ok {
		s.win = win
	}
}

// Flush 把内存中的变更落盘（退出前调用）；失败静默，避免阻断退出流程。
func (a *App) Flush() {
	a.stopVaultAutoLock() // 先停闲置检查，避免退出过程中再锁一次
	a.lockVault("")       // 锁定密码库并清掉本次复制的剪贴板内容
	a.flushNotes()
	a.stopAllTasks()          // 不留残留的 dev server
	a.stopTaskSchedulerLoop() // 先停定时检查，避免退出过程中再拉起任务
	a.stopAllRemotes()        // 不留残留的 ssh 连接
	a.stopAllDeploys()        // 中断进行中的部署
	a.stopAutoBackupLoop()    // 停掉自动备份的检查循环
	a.flushDocsNow()          // 未保存的文档草稿在退出前落盘
	a.store.SetGitBranchWidth(a.gitPaneW)
	a.store.SetTaskPaneWidth(a.taskPaneW)
	a.store.SetDocPaneWidth(a.docPaneW)
	a.store.SetRemotePaneWidth(a.remotePaneW)
	a.store.SetAccountPaneWidth(a.accountPaneW)
	a.store.SetSidebarWidth(a.sidebarW)
	_ = a.store.Save()
}

// resetSession 清空会话状态：从云端恢复后，内存里的草稿与缓存可能指向已不存在的数据。
// 正在运行的任务 / 远端命令 / 部署一并停掉——它们绑定的项目可能已经不在了。
func (a *App) resetSession() {
	a.stopAllTasks()
	a.stopAllRemotes()
	a.stopAllDeploys()

	a.serverDraft = nil
	a.serverTab = nil
	a.accountLib = accountLibState{}
	a.notes = notesDraft{}
	a.backup.list = nil
	a.backup.listLoaded = false
	a.backup.listLoading = false

	a.tagDraft, a.ownerDraft = "", ""
	a.query, a.serverQuery, a.accountQuery = "", "", ""
	a.windowTitle = "" // 让 setPageTitle 重新写一次窗口标题
	a.modulePaths = map[string]string{}
	a.collapsedGroups = map[string]bool{}
	a.gitStates = map[string]*gitState{}
	a.gitSeq = map[string]int{}
	a.taskStates = map[string]*tasksState{}
	a.docStates = map[string]*docsState{}
	a.remoteStates = map[string]*remoteState{}
	a.accountStates = map[string]*accountState{}
	a.probes = map[string]platform.Info{}
	a.probing = map[string]bool{}
	a.probeSeq = map[string]int{}
	a.remoteTests = map[string]*remoteTest{}
}

// startPath 返回启动时的路由：有项目时进入最近打开的一个，否则显示欢迎页。
func startPath(s *storage.Store) string {
	projects := s.Projects()
	var best *storage.Project
	for i := range projects {
		if best == nil || projects[i].LastOpenedAt.After(best.LastOpenedAt) {
			best = &projects[i]
		}
	}
	if best == nil {
		return pathWelcome
	}
	return projectRoute(best.ID, tabNames[0])
}

// projectRoute 返回项目某个页签的路由路径。
func projectRoute(id, tab string) string {
	return "/p/" + id + "/" + tab
}

// currentProjectID 返回当前路由所在的项目 ID；不在项目页时返回空串。
func (a *App) currentProjectID() string {
	path := a.router.Path()
	if !strings.HasPrefix(path, "/p/") {
		return ""
	}
	id, _, _ := strings.Cut(strings.TrimPrefix(path, "/p/"), "/")
	return id
}

// currentTab 返回当前路由的页签路由名；不在项目页时返回空串。
func (a *App) currentTab() string {
	rest, ok := strings.CutPrefix(a.router.Path(), "/p/")
	if !ok {
		return ""
	}
	_, tab, _ := strings.Cut(rest, "/")
	return tab
}

// currentServerID 返回当前路由所在服务器的 ID（新建时为 "new"）；不在服务器页时返回空串。
func (a *App) currentServerID() string {
	rest, ok := strings.CutPrefix(a.router.Path(), "/s/")
	if !ok || rest == "" || strings.Contains(rest, "/") {
		return ""
	}
	return rest
}

// currentAccountID 返回当前路由所在账号的 ID；不在账号详情页（新建、其它模块）时返回空串。
func (a *App) currentAccountID() string {
	rest, ok := strings.CutPrefix(a.router.Path(), pathAccounts+"/")
	if !ok || rest == "" || rest == "new" || strings.Contains(rest, "/") {
		return ""
	}
	return rest
}

// tabIndex 返回页签路由名对应的序号，未知名称回落为概览（0）。
func tabIndex(tab string) int {
	for i, name := range tabNames {
		if name == tab {
			return i
		}
	}
	return 0
}

// tabName 返回页签序号对应的路由名，越界回落为概览。
func tabName(i int) string {
	if i < 0 || i >= len(tabNames) {
		return tabNames[0]
	}
	return tabNames[i]
}

// tabLabel 返回页签路由名对应的显示名。
func tabLabel(tab string) string { return tabLabels[tabIndex(tab)] }

// setPageTitle 设置当前页面的路由标题，并把它同步到窗口标题栏；
// 相同标题不重复设置，避免每帧调用原生窗口接口。
func (a *App) setPageTitle(r *ui.Route, title string) {
	r.Title(title)
	if a.windowTitle == title {
		return
	}
	a.windowTitle = title
	if a.win != nil {
		a.win.SetTitle(title)
	}
}

// toastKind 是提示的语义类型：成功、警告、错误各有一种色标，普通信息不画色标。
// 类型同时写进 ui.Toast.Type，外观与测试都按它区分。
type toastKind int

const (
	toastInfo    toastKind = iota // 普通信息：状态播报、轻量确认
	toastSuccess                  // 成功：保存、复制、删除等操作已完成
	toastWarning                  // 警告：已完成但伴随风险，或只有部分生效
	toastError                    // 错误：操作失败，需要用户处理
)

// toastTypeName 返回写进 ui.Toast.Type 的名字；普通信息返回空串。
func (k toastKind) typeName() string {
	switch k {
	case toastSuccess:
		return "success"
	case toastWarning:
		return "warning"
	case toastError:
		return "error"
	default:
		return ""
	}
}

// toastTypeLabel 返回类型的中文名，用作色标的无障碍名。
func toastTypeLabel(typ string) string {
	switch typ {
	case "success":
		return "成功"
	case "warning":
		return "警告"
	case "error":
		return "错误"
	default:
		return "提示"
	}
}

// toastActionTimeout 是带按钮提示的停留时长：用户需要时间够到按钮。
const toastActionTimeout = 8 * time.Second

// toastDwellTimeout 是警告与错误的默认停留时长：比普通提示久一点，留出阅读时间。
const toastDwellTimeout = 6 * time.Second

// showToast 把一条提示交给 MyGo 的 toast 队列：带按钮的停留更久，
// 警告与错误也比普通提示久；类型写进 Type，供 glassToastViewport 画色标。
//
// 参数：
//   - c：当前帧上下文；
//   - msg：提示正文；
//   - label / run：可选的动作按钮文案与回调（都非空才出现按钮）；
//   - kind：提示类型。
func showToast(c *ui.Context, msg, label string, run func(), kind toastKind) {
	timeout := time.Duration(0)
	switch {
	case label != "" && run != nil:
		timeout = toastActionTimeout
	case kind == toastWarning || kind == toastError:
		timeout = toastDwellTimeout
	}
	c.AddToast(ui.Toast{
		ID:       msg,
		Title:    msg,
		Type:     kind.typeName(),
		Timeout:  timeout,
		Action:   label,
		OnAction: run,
	})
}

// notify 记录一条普通提示，在下一帧以 toast 显示；菜单回调等没有 Context 的地方也能调用。
func (a *App) notify(msg string) {
	a.notifyKind(toastInfo, msg)
}

// notifySuccess 记录一条成功提示（保存、复制、删除等已完成）。
func (a *App) notifySuccess(msg string) {
	a.notifyKind(toastSuccess, msg)
}

// notifyWarn 记录一条警告提示（已完成但伴随风险，或只有部分生效）。
func (a *App) notifyWarn(msg string) {
	a.notifyKind(toastWarning, msg)
}

// notifyError 记录一条错误提示（操作失败，需要用户处理）。
func (a *App) notifyError(msg string) {
	a.notifyKind(toastError, msg)
}

// notifyKind 按类型记录一条不带按钮的提示。
func (a *App) notifyKind(kind toastKind, msg string) {
	a.pending, a.pendingKind = msg, kind
	a.pendingAction, a.pendingRun = "", nil
	a.invalidate()
}

// notifyAction 记录一条带行动按钮的提示（如「打开所在文件夹」）：
// 按钮在主线程执行 run 后关闭提示；显示时间比普通 toast 更长。
func (a *App) notifyAction(msg, label string, run func()) {
	a.pending, a.pendingKind = msg, toastSuccess
	a.pendingAction, a.pendingRun = label, run
	a.invalidate()
}

// notifyInSettings 记录一条在设置窗口里显示的提示：设置窗口与主窗口各自渲染，
// 共用一条提示会被先渲染的那个窗口抢走，所以设置里的动作走这条通道。
func (a *App) notifyInSettings(msg string) {
	a.notifyInSettingsKind(toastInfo, msg)
}

// notifySettingsSuccess 记录设置窗口里的成功提示。
func (a *App) notifySettingsSuccess(msg string) {
	a.notifyInSettingsKind(toastSuccess, msg)
}

// notifySettingsWarn 记录设置窗口里的警告提示。
func (a *App) notifySettingsWarn(msg string) {
	a.notifyInSettingsKind(toastWarning, msg)
}

// notifySettingsError 记录设置窗口里的错误提示。
func (a *App) notifySettingsError(msg string) {
	a.notifyInSettingsKind(toastError, msg)
}

// notifyInSettingsKind 按类型记录一条设置窗口里的提示。
func (a *App) notifyInSettingsKind(kind toastKind, msg string) {
	a.settingsPending, a.settingsPendingKind = msg, kind
	a.settingsPendingAction, a.settingsPendingRun = "", nil
	a.invalidate()
}

// notifySettingsAction 记录设置窗口里带行动按钮的提示（如导出后的「打开所在文件夹」）。
func (a *App) notifySettingsAction(msg, label string, run func()) {
	a.settingsPending, a.settingsPendingKind = msg, toastSuccess
	a.settingsPendingAction, a.settingsPendingRun = label, run
	a.invalidate()
}

// invalidate 请求窗口重绘；窗口尚未创建时忽略。主窗口与设置窗口一起重绘，
// 因为应用状态（设置、归属、导出开关）被两者共用。
func (a *App) invalidate() {
	if a.win != nil {
		a.win.Invalidate()
	}
	if a.settingsWin != nil {
		a.settingsWin.Invalidate()
	}
	if a.onboardWin != nil {
		a.onboardWin.Invalidate()
	}
}

// dialogParent 返回系统对话框应挂的窗口：设置窗口打开时挂它，否则挂主窗口。
func (a *App) dialogParent() *mygo.Window {
	if a.settingsWin != nil {
		return a.settingsWin
	}
	return a.win
}

// asyncRun 在后台执行 work，并用 apply 在主线程处理结果（随后自动重绘）。
// 窗口尚未创建（单元测试）时同步执行，让测试能确定地观察结果。
func (a *App) asyncRun(work func() error, apply func(error)) {
	if a.win == nil {
		apply(work())
		return
	}
	go func() {
		err := work()
		a.win.Update(func() { apply(err) })
	}()
}

// postMain 把 fn 交给主线程执行并重绘（用于后台回调）；窗口尚未创建时直接执行。
func (a *App) postMain(fn func()) {
	if a.win == nil {
		fn()
		return
	}
	a.win.Update(fn)
}

// flushPending 把待显示提示作为 toast 显示（每帧最多一条）；带按钮的留更久。
func (a *App) flushPending(c *ui.Context) {
	if a.pending == "" {
		return
	}
	msg, label, run, kind := a.pending, a.pendingAction, a.pendingRun, a.pendingKind
	a.pending, a.pendingAction, a.pendingRun, a.pendingKind = "", "", nil, toastInfo
	showToast(c, msg, label, run, kind)
}

// flushSettingsPending 在设置窗口里显示待显示提示（每帧最多一条）；
// 与主窗口的提示各走一条通道，互不抢用。
func (a *App) flushSettingsPending(c *ui.Context) {
	if a.settingsPending == "" {
		return
	}
	msg, label, run, kind := a.settingsPending, a.settingsPendingAction, a.settingsPendingRun, a.settingsPendingKind
	a.settingsPending, a.settingsPendingAction, a.settingsPendingRun = "", "", nil
	a.settingsPendingKind = toastInfo
	showToast(c, msg, label, run, kind)
}
