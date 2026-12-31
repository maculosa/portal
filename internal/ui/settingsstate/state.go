// 文件：internal/ui/settingsstate/state.go
// 功能：设置域的常量、会话表单状态与主题取值映射；不持有界面、不读写存储。
// 作者：Portal
// 日期：2026-11-15

package settingsstate

// 设置窗口的尺寸与排版常量。
const (
	AppAutoLabel    = "自动" // 「自动」选项的显示文本
	NavWidth        = 200  // 左侧分类列表的宽度（DIP）
	WindowWidth     = 780  // 设置窗口默认宽度
	WindowHeight    = 600  // 设置窗口默认高度
	MinWindowWidth  = 780  // 设置窗口最小宽度
	MinWindowHeight = 600  // 设置窗口最小高度
)

// 设置分类 ID：会话态记住选中项，也用于「快捷键」分类的特判。
const (
	SectionPrefs      = "prefs"
	SectionAppearance = "appearance"
	SectionOwners     = "owners"
	SectionVault      = "vault"
	SectionBackup     = "backup"
	SectionLLM        = "llm"
	SectionBookmark   = "bookmark"
	SectionKeys       = "keys"
	SectionAbout      = "about"
)

// 界面外观取值：与 domain.Settings.Theme 的存储值一致；空串表示跟随系统。
const (
	ThemeLight  = "light"
	ThemeDark   = "dark"
	ThemeSystem = "system"
)

// 设置页主题下拉的显示名：顺序即下拉里的顺序。
const (
	ThemeLightLabel  = "浅色"
	ThemeDarkLabel   = "深色"
	ThemeSystemLabel = "跟随系统"
)

type BackgroundDraft struct {
	GradientStop int // 渐变当前选中的颜色端：0 起始色，1 结束色
	GradientDrag int // 渐变位置拖拽状态：0 无，1/2 对应起止色
	Colors       [2]ColorDraft
}

type ColorDraft struct {
	Open    bool
	Text    string
	Format  int
	Drag    bool
	Invalid bool
	HSV     [3]float32
	HSVHex  string
}

// CropSession 是图片剪裁会话的临时状态：会话编号用于换图时重置取景框。
type CropSession struct {
	ID        int        // 当前剪裁会话编号
	Rect      [4]float32 // 取景框的归一化 x、y、w、h
	Drag      int        // 拖拽模式：0 无，1 移动，2~5 四角
	StartX    float32    // 拖拽起点 X（预览内像素）
	StartY    float32    // 拖拽起点 Y（预览内像素）
	StartRect [4]float32 // 拖拽开始时的取景框
	Free      bool       // 是否放开比例；默认按主窗口比例锁定
}

// FormState 是设置窗口的会话状态：选中分类、归属草稿、坚果云账号镜像与导出开关。
// 不进入持久化设置；落盘由外壳完成。
type FormState struct {
	AppManager            string
	AppPicking            string          // 正在等待系统应用选择对话框的应用类别；空表示没有进行中的选择
	SettingsSection       string          // 设置窗口左侧选中的分类；空表示默认第一项
	OwnerDraft            string          // 归属清单输入框草稿
	NutstoreAccount       string          // 坚果云账号输入框的会话镜像（改动即落盘）
	ExportServersSecrets  bool            // 导出服务器时的「包含密码」开关
	ExportAccountsSecrets bool            // 导出账号时的「包含密码」开关
	Background            BackgroundDraft // 窗口背景编辑器的拖拽与输入草稿
	Accent                ColorDraft
	MarkdownLink          ColorDraft  // Markdown 预览链接色的选色草稿
	Crop                  CropSession // 图片剪裁会话
	// 每日书签推荐的大模型设置草稿（与持久化设置同步，用户改动即落盘）。
	LLMEnabled  bool   // 是否启用大模型生成每日推荐
	LLMEndpoint string // 大模型服务地址（OpenAI 兼容 /chat/completions）
	LLMModel    string // 模型名
	LLMKeyDraft string // 待保存的大模型 API Key 草稿（不会入盘，保存后清空）
	// 书签与限时分享的默认配置草稿（字符串便于 TextInput 绑定，保存时解析校验）。
	BookmarkShareTTL       string // 新建分享的默认有效期（分钟）
	BookmarkShareMaxVisits string // 新建分享的默认访问次数上限（0 表示不限）
	BookmarkSharePort      string // 本地分享服务的固定端口（0 表示自动）
}

// ThemeOptions 返回主题下拉的全部选项。
//
// 返回：按下拉顺序排列的显示名。
func ThemeOptions() []string {
	return []string{ThemeLightLabel, ThemeDarkLabel, ThemeSystemLabel}
}

// ThemeChoice 把已存的外观值归一成下拉的取值：
// 非法值与空串都按「跟随系统」处理，避免旧数据或手改文件让下拉显示空白。
//
// 参数：
//   - theme：domain.Settings.Theme 的存储值。
//
// 返回：ThemeLight、ThemeDark 或 ThemeSystem。
func ThemeChoice(theme string) string {
	switch theme {
	case ThemeLight, ThemeDark:
		return theme
	default:
		return ThemeSystem
	}
}

// ThemeLabel 返回外观取值在下拉里的显示名。
//
// 参数：
//   - choice：已归一的外观取值。
//
// 返回：浅色 / 深色 / 跟随系统。
func ThemeLabel(choice string) string {
	switch choice {
	case ThemeLight:
		return ThemeLightLabel
	case ThemeDark:
		return ThemeDarkLabel
	default:
		return ThemeSystemLabel
	}
}

// ThemeChoiceOfLabel 把下拉显示名反解成外观取值；未知显示名回落为跟随系统。
//
// 参数：
//   - label：下拉里选中的显示名。
//
// 返回：ThemeLight、ThemeDark 或 ThemeSystem。
func ThemeChoiceOfLabel(label string) string {
	switch label {
	case ThemeLightLabel:
		return ThemeLight
	case ThemeDarkLabel:
		return ThemeDark
	default:
		return ThemeSystem
	}
}

// ThemeSetting 返回应落盘的取值：「跟随系统」存空串（默认值，不写盘），其余原样保存。
//
// 参数：
//   - choice：已归一的外观取值。
//
// 返回：light / dark / 空串。
func ThemeSetting(choice string) string {
	if choice == ThemeLight || choice == ThemeDark {
		return choice
	}
	return ""
}
