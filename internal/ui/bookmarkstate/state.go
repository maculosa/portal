// 文件：state.go
// 功能：书签模块的会话状态与控制器（只存在内存，不落盘也不读取存储）。
//       包含列表筛选（视图 / 分类 / 搜索）、编辑草稿、隐藏视图的电脑密码门禁状态机、
//       分享弹层、海报预览缓存与首页每日推荐的生成标记。
// 作者：Portal
// 日期：2026-12-31

// Package bookmarkstate 管理书签模块的易失状态与交互状态机。
package bookmarkstate

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
)

// 隐藏视图的电脑密码门禁状态。
const (
	GateIdle     = 0 // 未验证：显示密码输入框
	GateChecking = 1 // 正在校验（后台执行 systemauth.Verify）
	GateOpen     = 2 // 已验证：展示隐藏书签，直到重新上锁 / 超时 / 退出
)

// gateIdleTimeout 是隐藏视图验证通过后的自动上锁时长：避免离开电脑时暴露。
const gateIdleTimeout = 5 * time.Minute

// Controller 持有书签模块的全部会话状态。
type Controller struct {
	List      ListState      // 列表筛选与选中项
	Editor    EditorState    // 新建 / 编辑弹层草稿
	Gate      GateState      // 隐藏视图的电脑密码门禁
	Share     ShareState     // 限时分享弹层
	Poster    PosterState    // 海报预览弹层
	Special   SpecialState   // 临时提示与最近操作
	Recommend RecommendState // 首页每日推荐的生成状态
}

// ListState 是书签列表的筛选与选中状态。
type ListState struct {
	View       string   // 视图：domain.BookmarkView*；空按 all
	Category   string   // 选中的分类；空表示不按分类筛选
	Query      string   // 搜索词（标题 / 地址 / 摘要 / 分类）
	Frequent   bool     // 是否只看常用
	Favorite   bool     // 是否只看收藏
	Selected   string   // 当前选中的书签 ID（行高亮）
	Categories []string // 侧栏分类缓存（按存储顺序）
}

// EditorState 是新建 / 编辑书签弹层的草稿，以及网址自动识别的会话状态。
type EditorState struct {
	Open        bool   // 弹层是否打开
	ID          string // 正在编辑的书签 ID；空表示新建
	URL         string // 地址草稿
	Title       string // 标题草稿
	Summary     string // 摘要草稿
	Category    string // 分类草稿（下拉选中值）
	NewCategory string // 「新建分类」输入框草稿
	Frequent    bool   // 常用开关
	Favorite    bool   // 收藏开关
	Hidden      bool   // 隐藏开关：变为隐藏需通过电脑密码验证并保存密文
	Err         string // 校验错误提示

	// 自动识别（抓取网页标题 / 摘要 + 大模型分类）：
	Enriching  bool      // 是否正在后台识别
	EnrichSeq  int       // 识别请求序号：丢弃过期的后台结果
	EnrichNote string    // 识别结果 / 失败提示（抓取失败、未生成 AI 分类、建议分类来源等）
	EnrichWarn bool      // EnrichNote 是否为降级 / 失败提示（界面用警示色）
	EnrichEdit time.Time // 地址最近一次被手动修改的时间（防抖起点）
	EnrichAuto bool      // 地址在防抖期内还有待自动触发的识别
}

// MarkURLChanged 记录地址被手动修改：作废进行中的识别（序号归零，迟到的旧结果
// 会因序号不匹配被丢弃）、清空上次提示，并进入防抖等待（停止输入满延迟后再自动识别）。
//
// 参数：
//   - now：当前时间，作为防抖起点。
func (e *EditorState) MarkURLChanged(now time.Time) {
	e.EnrichEdit = now
	e.EnrichAuto = true
	e.EnrichSeq = 0
	e.Enriching = false
	e.EnrichNote = ""
	e.EnrichWarn = false
}

// EnrichDue 报告自动识别是否已到防抖时长。
//
// 参数：
//   - now：当前时间；
//   - delay：防抖时长。
//
// 返回：地址有未触发的修改且已静置满 delay 时为 true。
func (e *EditorState) EnrichDue(now time.Time, delay time.Duration) bool {
	if !e.EnrichAuto || e.EnrichEdit.IsZero() {
		return false
	}
	return now.Sub(e.EnrichEdit) >= delay
}

// BeginEnrich 开始一次新的识别请求：记录本次请求序号（由调用方用全局递增的序号），
// 清空上次提示。序号非零且与回调时 EditorState.EnrichSeq 相等才应用结果。
//
// 参数：
//   - seq：本次请求的序号（大于 0）。
func (e *EditorState) BeginEnrich(seq int) {
	e.EnrichAuto = false
	e.EnrichSeq = seq
	e.Enriching = true
	e.EnrichNote = ""
	e.EnrichWarn = false
}

// CancelEnrich 作废进行中的识别与待触发的自动识别（地址无效或清空时调用）。
func (e *EditorState) CancelEnrich() {
	e.EnrichAuto = false
	e.EnrichSeq = 0
	e.Enriching = false
}

// ActiveEnrich 报告 seq 是否是当前仍在等待结果的识别请求。
//
// 参数：
//   - seq：后台结果对应的请求序号。
//
// 返回：序号非零、与当前草稿匹配且弹层仍打开时为 true。
func (e *EditorState) ActiveEnrich(seq int) bool {
	return e.Open && seq != 0 && e.EnrichSeq == seq
}

// GateState 是隐藏视图的电脑密码门禁状态机。
type GateState struct {
	Status     int       // GateIdle / GateChecking / GateOpen
	Password   string    // 密码输入框草稿（只在内存，校验后清空）
	Err        string    // 校验失败提示
	UnlockedAt time.Time // 最近一次验证通过的时间
	PendingGo  bool      // 验证通过后是否要打开隐藏视图
}

// ShareState 是限时分享弹层与会话。
type ShareState struct {
	Open       bool   // 弹层是否打开
	BookmarkID string // 正在分享的书签 ID
	TTLMinutes int    // 有效期（分钟）；0 表示永久
	MaxVisits  int    // 访问次数上限；0 表示不限
	Token      string // 刚生成的分享令牌；空表示尚未生成
	Err        string // 错误提示
	Link       string // 主链接（本机或局域网）
}

// PosterState 是海报预览弹层的会话。
type PosterState struct {
	Open       bool       // 弹层是否打开
	BookmarkID string     // 对应的书签 ID
	CopyWith   string     // 引用的推荐文案（可空）
	Data       []byte     // PNG 字节（后台渲染结果）
	Bitmap     *ui.Bitmap // 解码后的位图缓存
	Rendering  bool       // 是否正在渲染
	Err        string     // 渲染失败提示
	Seq        int        // 渲染请求序号：丢弃过期的后台结果
}

// SpecialState 是模块内的一次性标志。
type SpecialState struct {
	NewCategory   bool   // 侧栏「新建分类」输入态
	CategoryDraft string // 新建分类输入草稿
}

// RecommendState 是首页每日推荐的会话状态。
type RecommendState struct {
	Generating bool   // 是否正在后台生成
	Seq        int    // 请求序号：丢弃过期结果
	Error      string // 最近一次生成的错误（离线降级时为空）
	Date       string // 正在生成 / 展示的日期
}

// NewController 创建书签模块控制器。
//
// 返回：零状态控制器（视图默认 all）。
func NewController() *Controller {
	return &Controller{List: ListState{View: domain.BookmarkViewAll}}
}

// Reset 清空全部会话状态（从云端恢复 / 切换用户数据后调用）。
func (c *Controller) Reset() {
	*c = Controller{List: ListState{View: domain.BookmarkViewAll}}
}

// EnsureView 把空的视图规范化为 all。
func (c *Controller) EnsureView() {
	if c.List.View == "" {
		c.List.View = domain.BookmarkViewAll
	}
}

// GateExpired 报告门禁是否已超过闲置自动上锁时长。
//
// 参数：
//   - now：当前时间。
//
// 返回：已验证且超过时长时为 true。
func (c *Controller) GateExpired(now time.Time) bool {
	if c.Gate.Status != GateOpen {
		return false
	}
	if c.Gate.UnlockedAt.IsZero() {
		return false
	}
	return now.Sub(c.Gate.UnlockedAt) > gateIdleTimeout
}

// LockGate 重新上锁隐藏视图：清空密码草稿与错误，状态回到未验证。
func (c *Controller) LockGate() {
	c.Gate = GateState{}
}

// Matches 判断在验证通过（或无需验证）的前提下，书签是否属于当前视图 / 分类 / 搜索。
//
// 参数：
//   - b：书签；
//   - hiddenOpen：隐藏视图门禁是否已通过；未通过时隐藏书签不参与任何筛选结果。
//
// 返回：是否应在列表中显示。
func (c *Controller) Matches(b domain.Bookmark, hiddenOpen bool) bool {
	view := c.List.View
	if view == "" {
		view = domain.BookmarkViewAll
	}
	if b.Hidden && !hiddenOpen {
		return false
	}
	switch view {
	case domain.BookmarkViewFrequent:
		if !b.Frequent {
			return false
		}
	case domain.BookmarkViewFavorite:
		if !b.Favorite {
			return false
		}
	case domain.BookmarkViewHidden:
		if !b.Hidden {
			return false
		}
	default:
		if b.Hidden {
			return false // 「全部」不混入隐藏书签
		}
	}
	if c.List.Category != "" && b.Category != c.List.Category {
		return false
	}
	q := strings.ToLower(strings.TrimSpace(c.List.Query))
	if q == "" {
		return true
	}
	hay := strings.ToLower(strings.Join([]string{b.Title, b.URL, b.Summary, b.Category, b.DisplayHost()}, " "))
	return strings.Contains(hay, q)
}

// ViewLabel 返回视图的显示名。
//
// 参数：
//   - view：视图常量。
//
// 返回：中文显示名。
func ViewLabel(view string) string {
	switch view {
	case domain.BookmarkViewFrequent:
		return "常用"
	case domain.BookmarkViewFavorite:
		return "收藏"
	case domain.BookmarkViewHidden:
		return "隐藏"
	default:
		return "全部"
	}
}
