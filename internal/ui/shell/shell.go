// Package shell 是 Portal 的界面层：根视图、侧边栏、各页面，以及系统交互的生产实现。
//
// 视图是状态的函数：App 持有全部状态，窗口每次重绘都会重新构建界面。
// 所有状态变更都发生在主线程（视图、菜单回调、窗口事件都在主线程）；
// 后台探测的结果经 win.Update 回到主线程后再写状态。
package shell

import (
	"net/http"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/platform/dock"
	"cc.banmao.portal/portal/internal/platform/docs"
	execpkg "cc.banmao.portal/portal/internal/platform/exec"
	"cc.banmao.portal/portal/internal/platform/gitx"
	"cc.banmao.portal/portal/internal/platform/keychain"
	"cc.banmao.portal/portal/internal/platform/remote"
	"cc.banmao.portal/portal/internal/platform/share"
	"cc.banmao.portal/portal/internal/platform/systemauth"
	"cc.banmao.portal/portal/internal/platform/webdav"
	"cc.banmao.portal/portal/internal/service"
	"cc.banmao.portal/portal/internal/storage"
	accpkg "cc.banmao.portal/portal/internal/ui/accountstate"
	"cc.banmao.portal/portal/internal/ui/bookmarkstate"
	"cc.banmao.portal/portal/internal/ui/docstate"
	"cc.banmao.portal/portal/internal/ui/gitstate"
	"cc.banmao.portal/portal/internal/ui/helpstate"
	"cc.banmao.portal/portal/internal/ui/onboardstate"
	palettestate "cc.banmao.portal/portal/internal/ui/palettestate"
	"cc.banmao.portal/portal/internal/ui/projsettingsstate"
	remotepkg "cc.banmao.portal/portal/internal/ui/remotestate"
	serverpkg "cc.banmao.portal/portal/internal/ui/serverstate"
	"cc.banmao.portal/portal/internal/ui/settingsstate"
	"cc.banmao.portal/portal/internal/ui/shell/apps"
	backuppkg "cc.banmao.portal/portal/internal/ui/shell/backup"
	"cc.banmao.portal/portal/internal/ui/shell/forms"
	"cc.banmao.portal/portal/internal/ui/shell/layout"
	"cc.banmao.portal/portal/internal/ui/shell/nav"
	"cc.banmao.portal/portal/internal/ui/shell/notes"
	"cc.banmao.portal/portal/internal/ui/shell/probe"
	"cc.banmao.portal/portal/internal/ui/shell/shortcut"
	taskpkg "cc.banmao.portal/portal/internal/ui/taskstate"
	"cc.banmao.portal/portal/internal/ui/vaultstate"
	"cc.banmao.portal/portal/internal/ui/workstate"
)

// defaultSidebarWidth 是模块侧栏的默认宽度（DIP）。侧栏与内容区同处一张卡片，
// 中间的分栏线可按住拖动调整宽度，调整结果写回设置（Settings.SidebarWidth），下次启动沿用。
const defaultSidebarWidth = 248

// railWidth（图标栏基准宽度）等紧凑尺寸常量与模块项一起定义在 rail.go。

// pathWelcome 是欢迎页的路由路径：没有选中项目时显示。
const pathWelcome = "/"

// pathAccounts 是「账号管理」模块的路由前缀。
const pathAccounts = "/accounts"

// pathHelp 是「使用帮助」模块的路由路径。
const pathHelp = "/help"

// accountNewRoute 是新建账号的路由路径（与 /accounts/{id} 共用处理分支）。
const accountNewRoute = pathAccounts + "/new"

// tabNames 与 tabLabels 一一对应：项目页的页签路由名与显示名。
var (
	tabNames  = []string{"overview", "tasks", "git", "docs", "servers", "accounts", "settings"}
	tabLabels = []string{"概览", "任务", "Git", "文档", "服务器", "账号", "设置"}
)

// docTabIndex 是文档页在页签里的下标（供路由与测试引用）。
const docTabIndex = 3

// accountTabIndex 是账号页在页签里的下标（供路由与测试引用）。
const accountTabIndex = 5

// projectSettingsTabIndex 是项目「设置」页签在页签表里的下标。
const projectSettingsTabIndex = 6

// App 是应用的全部状态与外部依赖。
type App struct {
	store  *storage.Store // 数据与持久化
	svc    *service.Core  // 用例编排层：备份、恢复等业务操作下沉到 service
	router *ui.Router     // 导航：路由路径即状态

	picker      dock.Picker            // 选择本地文件夹
	opener      dock.Opener            // 在外部程序中打开
	prober      dock.Prober            // 项目探测
	git         gitx.GitReader         // 只读 git 查询
	runner      execpkg.Runner         // 任务进程启停
	docs        docs.DocReader         // 项目文档扫描与读写
	remote      remote.RemoteRunner    // 远端命令执行（经系统 ssh）
	sshTerminal remote.SSHTerminal     // 在终端中打开 ssh 会话
	secrets     keychain.SecretStore   // 生效的密码存储：未创建密码库时即系统钥匙串
	sync        remote.SyncEngine      // 部署上传（rsync）
	nutstore    webdav.NutstoreBackend // 坚果云备份（WebDAV）

	keychain     keychain.SecretStore   // 系统钥匙串：密码库未创建时的存储，也是托管主密码的来源
	secretRouter *keychain.SecretRouter // 钥匙串 / 密码库路由；未创建密码库时为 nil
	vault        *keychain.Vault        // 本地加密密码库；nil 表示未创建
	vaultBroken  error                  // 启动时读取密码库失败的原因（损坏 / 不可读）
	clipboard    clipboardAPI           // 系统剪贴板；测试注入内存实现
	clip         *clipboardGuard        // 复制密码后的 30 秒清除守卫
	vaultUI      vaultstate.UIState     // 解锁弹层与解锁后的待执行动作
	vaultStop    chan struct{}          // 闲置检查循环的停止信号；nil 表示未启动
	vaultParams  domain.KDFParams       // 创建密码库使用的 Argon2id 参数
	vaultMaster  []byte                 // 解锁期间记住的主密码（托管 / 轮换用），锁定时清零
	vaultForm    vaultstate.FormState   // 设置页「密码库」分类的表单与会话状态

	win         *mygo.Window          // 主窗口引用，创建后由 SetWindow 回填
	settingsWin *mygo.Window          // 设置窗口引用；nil 表示未打开（关闭后清空）
	webviews    map[string]*webWindow // 复用键 → 应用内网页窗口
	// webOpen 是内置浏览器打开入口的测试注入点：非 nil 时只记录（复用键 / 标题 / 地址）
	// 而不创建原生窗口，无窗口的单元测试据此断言内置浏览器确实被打开；生产恒为 nil。
	webOpen func(key, title, rawURL string)

	openSettings windowOpener // 打开设置窗口：生产创建真实窗口，测试注入替换
	notifySystem notifyFunc   // 系统通知：生产用系统命令（osascript / notify-send），测试注入记录器
	themeApply   func(string) // 应用界面外观：生产用 mygo.Theme；nil 表示测试环境不触达原生接口

	settingsOpen    bool                          // 设置窗口是否打开（图标栏「设置」点亮、快捷键打开）
	onboardCtl      *onboardstate.Controller      // 首次引导的步骤与窗口引用
	navCtl          *nav.Controller               // 侧栏与导航的会话状态（过滤词、折叠、模块记忆、⌘F）
	layoutCtl       *layout.Controller            // 面板宽度（可拖拽，退出时写回设置）
	probeCtl        *probe.Controller             // 项目探测的结果缓存与进行中标记
	appsCtl         *apps.Controller              // 终端 / 编辑器候选表（启动时探测）
	gitCtl          *gitstate.Controller          // Git 页状态与加载流程
	taskCtl         *taskpkg.Controller           // 任务页状态与运行流程
	docCtl          *docstate.Controller          // 文档页状态与读写流程
	serverCtl       *serverpkg.Controller         // 服务器模块的草稿、页签与连接测试
	remoteCtl       *remotepkg.Controller         // 项目服务器页的远端执行与部署
	accountCtl      *accpkg.Controller            // 账号模块的草稿、引用与账号库会话
	paletteCtl      *palettestate.Controller      // 命令面板（⌘K）的会话状态与执行分派
	helpCtl         *helpstate.Controller         // 使用帮助页的搜索词与选中主题
	projSettingsCtl *projsettingsstate.Controller // 项目「设置」页签的会话状态与草稿
	pending         string                        // 待显示的一次性提示，下一帧作为 toast 显示
	pendingKind     toastKind                     // 提示的类型：决定色标与停留时长
	pendingAction   string                        // 提示里的行动按钮文案；空为纯文本提示
	pendingRun      func()                        // 按钮动作（主线程执行）
	// 设置窗口里的提示单独一套：两个窗口同时渲染，共用一条会被先渲染的那个抢走，
	// 导致另一个窗口看不到自己操作的反馈。
	settingsPending       string
	settingsPendingKind   toastKind
	settingsPendingAction string
	settingsPendingRun    func()
	windowTitle           string                    // 最近一次设置到窗口标题栏的文案（相同值不重复设置）
	lastSave              time.Time                 // 最近一次成功落盘的时间；状态栏「已保存」用
	ovWindow              int                       // 概览页运行统计的时间窗口（14 或 30 天）
	backupCtl             *backuppkg.Controller     // 坚果云备份 / 恢复的状态与流程
	formsCtl              *forms.Controller         // 表单草稿与会话开关（标签、归属、导出含密码等）
	shortcutCtl           *shortcut.Controller      // 快捷键录制态与生效键位缓存
	notesCtl              *notes.Controller         // 备注草稿：装载、防抖保存与落盘
	workCtl               *workstate.Controller     // 个人工作台的会话状态（四页共用一个控制器）
	bookmarkCtl           *bookmarkstate.Controller // 书签模块的会话状态（筛选、门禁、分享、海报、推荐）
	systemAuth            systemauth.Verifier       // 隐藏书签门禁：校验电脑密码
	llmHTTP               *http.Client              // 大模型请求的 HTTP 客户端（测试注入）
	metaHTTP              *http.Client              // 书签自动识别抓取网页的 HTTP 客户端（测试注入）
	enrichSeq             int                       // 书签自动识别的全局请求序号：每次发起递增，丢弃过期回调
	shareSrv              *share.Server             // 内置的限时分享 HTTP 服务（惰性启动）
	noteMD                *markdown.Options         // 预览（笔记页 / 概览备注）的 Markdown 选项（按主题与显示设置缓存）
	noteMDTheme           ui.Theme                  // noteMD 对应的主题（变化时重建）
	noteMDStyle           domain.MarkdownStyle      // noteMD 对应的 Markdown 显示设置（变化时重建）
	noteLinkAnchor        string                    // 预览里刚点下的页内 #锚点，下一帧消费（重滚一次）
	confirm               confirmFunc               // 二次确认（测试注入以避免弹出真实对话框）
	fileSaver             fileSaver                 // 导出文件的保存位置选择（测试注入以避免弹出真实对话框）
	imagePicker           imagePicker               // 背景图片的选择对话框（测试注入以避免弹出真实对话框）
	appPicker             appPicker                 // 终端 / 编辑器的应用选择对话框（测试注入以避免弹出真实对话框）
	bgImage               *ui.Bitmap                // 已解码的当前背景图片缓存；nil 表示未加载或已清除
	bgImageName           string                    // 当前缓存对应的图片文件名
	bgImageLoaded         bool                      // 是否已尝试加载当前设置里的背景图片
	bgMissing             bool                      // 图片模式但文件缺失或解码失败
	bgMissingNotified     bool                      // 图片缺失提示是否已发过，避免每帧重复
	cropData              []byte                    // 待剪裁图片的原始字节；nil 表示没有剪裁会话
	cropImage             *ui.Bitmap                // 待剪裁图片的解码结果
	cropID                int                       // 剪裁会话编号，用于页面识别新会话
	mainSize              [2]float32                // 主窗口最近一帧的尺寸（DIP），剪裁按它的比例取景
	bgHistoryImages       map[string]*ui.Bitmap     // 历史背景缩略图缓存（已缩小），键为图片文件名
	bgHistoryMissing      map[string]bool           // 历史图片缺失标记，避免每帧重复读盘
	bgHistoryLoading      map[string]bool           // 正在后台生成缩略图的图片，避免重复派发
	winOpacity            float64                   // 最近一次设到主窗口的不透明度；0 表示还没设过
	bgPersistTimer        *time.Timer               // 背景设置落盘的防抖计时器；nil 表示没有待落盘改动
	bgColorStreak         domain.Background         // 本次调色加入历史的那条颜色；Mode 为空表示不在调色中
	nutstorePersistTimer  *time.Timer               // 坚果云账号落盘的防抖计时器；nil 表示没有待落盘改动
}

// windowOpener 打开设置窗口；生产实现创建真实窗口（创建窗口要求应用已就绪），
// 测试注入替换，以便在没有原生窗口的环境里断言入口并单独驱动设置视图。
type windowOpener func()

// config 组装 App 时可替换的依赖；零值表示使用系统实现。
type config struct {
	picker      dock.Picker
	opener      dock.Opener
	prober      dock.Prober
	gitReader   gitx.GitReader
	runner      execpkg.Runner
	docs        docs.DocReader
	remote      remote.RemoteRunner
	sshTerminal remote.SSHTerminal
	secrets     keychain.SecretStore
	sync        remote.SyncEngine
	confirm     confirmFunc
	fileSaver   fileSaver
	imagePicker imagePicker            // 背景图片选择；缺省用系统对话框
	appPicker   appPicker              // 终端 / 编辑器应用选择；缺省用系统对话框
	nutstore    webdav.NutstoreBackend // 坚果云备份（WebDAV）；缺省用真实实现
	settingsWin windowOpener           // 打开设置窗口；缺省用真实实现
	terms       []dock.AppChoice       // 终端候选；测试注入固定列表，缺省时真实探测
	editors     []dock.AppChoice       // 编辑器候选；同上
	clipboard   clipboardAPI           // 剪贴板；缺省用系统实现，测试注入内存实现
	notify      notifyFunc             // 系统通知；缺省用系统命令，测试注入记录器
	vaultParams domain.KDFParams       // 创建密码库的 Argon2id 参数；零值用生产默认
	systemAuth  systemauth.Verifier    // 电脑密码校验器；缺省用系统实现
	llmHTTP     *http.Client           // 大模型请求的 HTTP 客户端；缺省用标准客户端
	metaHTTP    *http.Client           // 书签自动识别抓取网页的 HTTP 客户端；缺省用标准客户端
}

// New 获取数据目录的 App 生命周期锁，再加载数据并组装应用（生产入口）。
// dir 不可读、已被其他 App/CLI 锁定或加载失败时返回错误；数据文件损坏仍按 Load
// 的原逻辑降级处理，并通过首帧 toast 提示。锁在 App.Flush 或进程退出时释放。
func New(dir string) (*App, error) {
	s, err := storage.LoadForApp(dir)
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
	if cfg.imagePicker == nil {
		cfg.imagePicker = &dialogImagePicker{}
	}
	if cfg.appPicker == nil {
		cfg.appPicker = &dialogAppPicker{}
	}
	// 应用候选：缺省时真实探测一次（供默认选择与界面选择器共用）。
	if cfg.terms == nil || cfg.editors == nil {
		terms, editors := dock.DetectApps()
		if cfg.terms == nil {
			cfg.terms = terms
		}
		if cfg.editors == nil {
			cfg.editors = editors
		}
	}
	// 选择解析：每次打开时读最新设置并解析，切换应用后立即生效。
	appsCtl := apps.NewController(cfg.terms, cfg.editors)
	chooser := appChooser{settings: s.Settings, apps: appsCtl}
	if cfg.opener == nil {
		cfg.opener = dock.NewOpener(chooser)
	}
	if cfg.prober == nil {
		cfg.prober = dock.NewProber()
	}
	if cfg.gitReader == nil {
		cfg.gitReader = gitx.NewGit()
	}
	if cfg.runner == nil {
		cfg.runner = execpkg.NewRunner()
	}
	if cfg.docs == nil {
		cfg.docs = docs.NewDocs()
	}
	if cfg.remote == nil {
		cfg.remote = remote.NewRemote()
	}
	if cfg.sshTerminal == nil {
		cfg.sshTerminal = dock.NewSSHTerminal(chooser)
	}
	if cfg.secrets == nil {
		cfg.secrets = keychain.NewSecrets()
	}
	if cfg.sync == nil {
		cfg.sync = remote.NewSync()
	}
	if cfg.nutstore == nil {
		cfg.nutstore = webdav.NewNutstore()
	}
	a := &App{
		store:        s,
		svc:          service.New(s),
		router:       ui.NewRouter(startPath(s)),
		picker:       cfg.picker,
		opener:       cfg.opener,
		prober:       cfg.prober,
		git:          cfg.gitReader,
		runner:       cfg.runner,
		docs:         cfg.docs,
		remote:       cfg.remote,
		sshTerminal:  cfg.sshTerminal,
		keychain:     cfg.secrets,
		secrets:      cfg.secrets,
		sync:         cfg.sync,
		nutstore:     cfg.nutstore,
		confirm:      cfg.confirm,
		fileSaver:    cfg.fileSaver,
		imagePicker:  cfg.imagePicker,
		appPicker:    cfg.appPicker,
		openSettings: cfg.settingsWin,
		pending:      s.Warning(), // 启动期的非致命问题（如文件损坏已备份），首帧提示
		systemAuth:   cfg.systemAuth,
		llmHTTP:      cfg.llmHTTP,
		metaHTTP:     cfg.metaHTTP,
	}
	if a.systemAuth == nil {
		a.systemAuth = systemauth.NewVerifier()
	}
	a.formsCtl = forms.NewController(s.Settings().NutstoreAccount)
	a.syncSettingsDrafts() // 大模型 / 书签分享默认设置的草稿初值
	a.onboardCtl = onboardstate.NewController()
	a.layoutCtl = layout.NewController(layout.Widths{
		GitBranch: gitPaneWidth(s),
		Task:      taskPaneWidth(s),
		Doc:       docPaneWidth(s),
		Remote:    remotepkg.PaneWidth(s),
		Account:   accpkg.PaneWidth(s),
		Sidebar:   sidebarPaneWidth(s),
	})
	a.probeCtl = probe.NewController(a)
	a.appsCtl = appsCtl
	a.gitCtl = gitstate.NewController(a) // 控制器需要 App 指针，构造后再注入
	a.taskCtl = taskpkg.NewController(a)
	a.docCtl = docstate.NewController(a)
	a.serverCtl = serverpkg.NewController(a)
	a.remoteCtl = remotepkg.NewController(a)
	a.backupCtl = backuppkg.NewController(a)
	a.accountCtl = accpkg.NewController(a)
	a.paletteCtl = palettestate.NewController(a)
	a.notesCtl = notes.NewController(a)
	a.shortcutCtl = shortcut.NewController(a)
	a.navCtl = nav.NewController()
	a.helpCtl = helpstate.NewController()
	a.workCtl = workstate.NewController()
	a.workCtl.Ensure(workstate.TodayStr())
	a.bookmarkCtl = bookmarkstate.NewController()
	// 启动就落在工作台时，第一帧把焦点交给今日页的捕捉框，打开即可打字。
	if startPath(s) == pathToday {
		a.workCtl.Today.CaptureFocus = true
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
		cfg.notify = systemNotify // 生产：系统命令；测试注入记录器
	}
	a.notifySystem = cfg.notify
	a.vaultParams = cfg.vaultParams
	if a.vaultParams == (domain.KDFParams{}) {
		a.vaultParams = domain.DefaultKDFParams // 生产参数：64 MiB / 3 次 / 4 线程
	}
	a.openVaultAtStartup()  // 有密码库时改用密码库路由（锁定态启动）
	a.lastSave = time.Now() // 启动时内存与磁盘一致，状态栏先显示一个真实保存时间
	a.ovWindow = 14         // 概览页默认看近 14 天
	return a
}

// SetWindow 回填窗口引用：目录对话框需要父窗口，后台探测需要窗口回写。
func (a *App) SetWindow(w *mygo.Window) {
	a.win = w
	a.winOpacity = 0 // 新窗口还没设过不透明度，下面这次必须真正下发
	a.rebindDialogWindows(w)
	// 启动即按已保存的背景不透明度设置窗口整体不透明度，不用等用户再动滑杆。
	stored := settingsstate.NormalizeBackground(a.store.Settings().Background)
	a.syncWindowOpacity(settingsstate.BackgroundOpacity(stored))
}

// NeedsOnboarding 返回用户是否尚未完成首次使用引导（main 据此决定是否弹出引导窗口）。
func (a *App) NeedsOnboarding() bool { return a.store.NeedsOnboarding() }

// ShowOnboardWindow 打开首次使用引导窗口（由 main 在启动期调用）。
func (a *App) ShowOnboardWindow() { a.showOnboardWindow() }

// SetUpdateCheck 注入「检查更新」入口（由 main 传入 mygo 内置更新的 CheckForUpdates）。
// 未注入时（测试或未接入更新的构建）设置页的按钮禁用，避免调用未启用的插件。
func (a *App) SetUpdateCheck(fn func()) { a.svc.SetUpdateCheck(fn) }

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

// toastActionTimeout 是带按钮提示的停留时长：用户需要时间够到按钮。
const toastActionTimeout = 8 * time.Second

// toastDwellTimeout 是警告与错误的默认停留时长：比普通提示久一点，留出阅读时间。
const toastDwellTimeout = 6 * time.Second
