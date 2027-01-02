// 文件：internal/domain/bookmark.go
// 功能：书签管理的数据模型与纯规则函数（书签、分类、限时分享、每日推荐）。
//       本文件零 IO、零 UI，只做内存结构、归一化与有效期判断，供 storage 与界面共用。
// 作者：Portal
// 日期：2026-12-31

package domain

import (
	"errors"
	"net/url"
	"strings"
	"time"
)

// 书签视图标识：侧栏的四个固定视图与「全部」。
// 「分类」不是固定视图，按 Category 字段单独筛选。
const (
	BookmarkViewAll      = "all"      // 全部（不含隐藏）
	BookmarkViewFrequent = "frequent" // 常用
	BookmarkViewFavorite = "favorite" // 收藏
	BookmarkViewHidden   = "hidden"   // 隐藏（需电脑密码）
)

// 每日推荐的来源标识：大模型生成或本地规则降级。
const (
	RecommendSourceLLM     = "llm"     // 大模型生成
	RecommendSourceOffline = "offline" // 本地规则（离线推荐）
)

// 每日推荐缓存保留的最大天数：超出的旧记录在写入时裁掉。
const MaxDailyRecommends = 30

// 书签文本上限（rune 计数）。
const (
	MaxBookmarkTitle   = 120 // 书签标题上限
	MaxBookmarkSummary = 300 // 书签摘要上限
	MaxBookmarkURL     = 2048
	MaxCategoryName    = 32 // 分类名上限
)

// 书签相关的错误值，界面据此给出可读文案。
var (
	// ErrBookmarkURLEmpty 表示书签 URL 为空。
	ErrBookmarkURLEmpty = errors.New("domain: bookmark url is empty")
	// ErrBookmarkURLScheme 表示书签 URL 不是 http/https 链接或缺少主机名。
	ErrBookmarkURLScheme = errors.New("domain: bookmark url must be http or https")
	// ErrBookmarkNotFound 表示找不到指定书签。
	ErrBookmarkNotFound = errors.New("domain: bookmark not found")
	// ErrBookmarkDuplicate 表示同一 URL 的书签已存在。
	ErrBookmarkDuplicate = errors.New("domain: duplicate bookmark url")
	// ErrShareInvalid 表示分享链接不存在或已失效。
	ErrShareInvalid = errors.New("domain: share link invalid")
	// ErrShareExpired 表示分享链接已过期。
	ErrShareExpired = errors.New("domain: share link expired")
	// ErrShareExhausted 表示分享链接的访问次数已用完。
	ErrShareExhausted = errors.New("domain: share link visits exhausted")
)

// BookmarkData 是书签模块的根容器，挂在 Document.Bookmarks 下，全部字段可空。
type BookmarkData struct {
	// Categories 是用户维护的分类名清单（保持添加顺序）。
	Categories []string `json:"categories,omitempty"`
	// Bookmarks 是全部书签（含隐藏书签的元数据）；隐藏书签的 URL/标题/摘要/分类
	// 只存在密码库密文里，落盘时被清空，见 storage/bookmark.go。
	Bookmarks []Bookmark `json:"bookmarks,omitempty"`
	// Shares 是限时分享记录：一条书签可以有多个分享 token，按创建先后追加。
	Shares []BookmarkShare `json:"shares,omitempty"`
	// Recommends 是每日推荐的历史缓存（最近 MaxDailyRecommends 天）。
	Recommends []DailyRecommend `json:"recommends,omitempty"`
}

// Bookmark 是一条书签。隐藏书签的敏感字段（URL / Title / Summary / Category）
// 在解锁后的内存里有值，落盘前会被清空，真实内容以密文存于密码库。
type Bookmark struct {
	// ID 是稳定标识（NewID 生成），密码库引用名 bookmark:<id> 与它绑定。
	ID string `json:"id"`
	// URL 是归一化后的 http/https 地址；隐藏书签落盘时为空。
	URL string `json:"url,omitempty"`
	// Title 是显示名；为空时界面回落到域名。
	Title string `json:"title,omitempty"`
	// Summary 是一句话说明，可为空。
	Summary string `json:"summary,omitempty"`
	// Category 是所属分类名；空串表示未分类。
	Category string `json:"category,omitempty"`
	// Frequent 标记为常用。
	Frequent bool `json:"frequent,omitempty"`
	// Favorite 标记为收藏。
	Favorite bool `json:"favorite,omitempty"`
	// Hidden 标记为隐藏（需电脑密码解锁查看）。
	Hidden bool `json:"hidden,omitempty"`
	// CreatedAt 是创建时间；UpdatedAt 是最近修改时间；VisitedAt 是最近打开时间。
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt,omitzero"`
	VisitedAt time.Time `json:"visitedAt,omitzero"`
	// VisitCount 是累计打开次数，供常用排序与推荐参考。
	VisitCount int `json:"visitCount,omitempty"`
}

// BookmarkSecret 是隐藏书签保存进密码库的敏感字段集合（JSON 序列化后作为密文值）。
type BookmarkSecret struct {
	URL      string `json:"url"`
	Title    string `json:"title,omitempty"`
	Summary  string `json:"summary,omitempty"`
	Category string `json:"category,omitempty"`
}

// Sensitive 取出书签的敏感字段集合。
//
// 返回：可写入密码库的敏感字段快照。
func (b Bookmark) Sensitive() BookmarkSecret {
	return BookmarkSecret{URL: b.URL, Title: b.Title, Summary: b.Summary, Category: b.Category}
}

// ApplySecret 把敏感字段写回书签。
//
// 参数：
//   - sec：从密码库读出的敏感字段。
func (b *Bookmark) ApplySecret(sec BookmarkSecret) {
	b.URL = sec.URL
	b.Title = sec.Title
	b.Summary = sec.Summary
	b.Category = sec.Category
}

// ClearSecret 清空书签的敏感字段（隐藏或重新上锁时调用，磁盘不留明文）。
func (b *Bookmark) ClearSecret() {
	b.URL = ""
	b.Title = ""
	b.Summary = ""
	b.Category = ""
}

// DisplayTitle 返回界面显示用的标题：优先 Title，其次域名，兜底「未命名书签」。
//
// 返回：可显示的标题文本。
func (b Bookmark) DisplayTitle() string {
	if t := strings.TrimSpace(b.Title); t != "" {
		return t
	}
	if host := BookmarkHost(b.URL); host != "" {
		return host
	}
	return "未命名书签"
}

// DisplayHost 返回书签地址的主机名；解析失败时返回空串。
//
// 返回：主机名（不含端口以外的路径）。
func (b Bookmark) DisplayHost() string {
	return BookmarkHost(b.URL)
}

// BookmarkHost 从 URL 里取主机名；解析失败或为空时返回空串。
//
// 参数：
//   - rawURL：书签地址。
//
// 返回：主机名。
func BookmarkHost(rawURL string) string {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return ""
	}
	return u.Hostname()
}

// BookmarkShare 是一条限时分享记录。
type BookmarkShare struct {
	// Token 是分享链接里的随机令牌（crypto/rand 生成，URL 安全字符）。
	Token string `json:"token"`
	// BookmarkID 指向被分享的书签。
	BookmarkID string `json:"bookmarkId"`
	// ExpiresAt 是失效时间（零值表示不过期，界面上仍会给默认有效期）。
	ExpiresAt time.Time `json:"expiresAt,omitzero"`
	// MaxVisits 是最大访问次数；0 表示不限次数。
	MaxVisits int `json:"maxVisits,omitempty"`
	// Visits 是已访问次数。
	Visits int `json:"visits,omitempty"`
	// Revoked 为真表示已提前失效。
	Revoked bool `json:"revoked,omitempty"`
	// CreatedAt 是创建时间。
	CreatedAt time.Time `json:"createdAt"`
}

// Expired 报告分享在 now 时刻是否已过期。
//
// 参数：
//   - now：当前时间。
//
// 返回：超过 ExpiresAt 时为 true。
func (sh BookmarkShare) Expired(now time.Time) bool {
	return !sh.ExpiresAt.IsZero() && !now.Before(sh.ExpiresAt)
}

// Exhausted 报告分享的访问次数是否已用完。
//
// 返回：MaxVisits > 0 且 Visits 已达上限时为 true。
func (sh BookmarkShare) Exhausted() bool {
	return sh.MaxVisits > 0 && sh.Visits >= sh.MaxVisits
}

// Active 报告分享在 now 时刻是否仍可访问。
//
// 参数：
//   - now：当前时间。
//
// 返回：未撤销、未过期、未超次数时为 true。
func (sh BookmarkShare) Active(now time.Time) bool {
	return !sh.Revoked && !sh.Expired(now) && !sh.Exhausted()
}

// DailyRecommend 是某一天的书签推荐：一个已添加书签 + 一个未添加的新书签，各配推荐文案。
type DailyRecommend struct {
	// Date 是推荐日期（YYYY-MM-DD），也是缓存的主键。
	Date string `json:"date"`
	// AddedID 是推荐的自有书签 ID；书签被删除后可能悬空。
	AddedID      string `json:"addedId,omitempty"`
	AddedTitle   string `json:"addedTitle,omitempty"`
	AddedURL     string `json:"addedUrl,omitempty"`
	AddedSummary string `json:"addedSummary,omitempty"`
	// NewTitle / NewURL / NewSummary 是推荐的新书签（尚未添加）。
	NewTitle   string `json:"newTitle,omitempty"`
	NewURL     string `json:"newUrl,omitempty"`
	NewSummary string `json:"newSummary,omitempty"`
	// CopyAdded / CopyNew 是两条推荐文案。
	CopyAdded string `json:"copyAdded,omitempty"`
	CopyNew   string `json:"copyNew,omitempty"`
	// Source 是来源：RecommendSourceLLM 或 RecommendSourceOffline。
	Source string `json:"source,omitempty"`
	// GeneratedAt 是生成时间。
	GeneratedAt time.Time `json:"generatedAt,omitzero"`
}

// DefaultBookmarkCategories 返回首次使用时的默认分类清单。
//
// 返回：默认分类名（新切片，调用方可自由修改）。
func DefaultBookmarkCategories() []string {
	return []string{"工作", "学习", "工具", "阅读"}
}

// NormalizeBookmarkURL 归一化书签地址：去首尾空白、补全协议、校验 http/https。
//
// 参数：
//   - raw：用户输入或外部给出的地址。
//
// 返回：
//   - 归一化后的地址（scheme 与 host 小写）；
//   - 为空返回 ErrBookmarkURLEmpty；协议非法或缺少主机名返回 ErrBookmarkURLScheme。
func NormalizeBookmarkURL(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", ErrBookmarkURLEmpty
	}
	if !strings.Contains(s, "://") {
		if strings.HasPrefix(s, "//") {
			s = "https:" + s
		} else {
			s = "https://" + s
		}
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", ErrBookmarkURLScheme
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", ErrBookmarkURLScheme
	}
	if u.Host == "" || u.Hostname() == "" {
		return "", ErrBookmarkURLScheme
	}
	u.Scheme = scheme
	u.Host = strings.ToLower(u.Host)
	out := u.String()
	if r := []rune(out); len(r) > MaxBookmarkURL {
		out = string(r[:MaxBookmarkURL])
	}
	return out, nil
}

// BookmarkKey 返回用于判重的地址键：归一化后去掉 fragment 与末尾斜杠，整体小写。
//
// 参数：
//   - raw：书签地址。
//
// 返回：判重键；地址非法时返回去掉首尾空白的原串小写。
func BookmarkKey(raw string) string {
	norm, err := NormalizeBookmarkURL(raw)
	if err != nil {
		return strings.ToLower(strings.TrimSpace(raw))
	}
	u, err := url.Parse(norm)
	if err != nil {
		return strings.ToLower(norm)
	}
	u.Fragment = ""
	u.Host = strings.ToLower(u.Host)
	return strings.TrimRight(strings.ToLower(u.String()), "/")
}

// NormalizeBookmark 归一化一条书签：裁剪文本、按上限截断并补齐默认值。
// 隐藏书签的敏感字段为空时不报错（未解锁的占位记录会原样保留）。
//
// 参数：
//   - b：待归一化的书签（就地修改）；
//   - now：当前时间，用于补齐时间戳。
func NormalizeBookmark(b *Bookmark, now time.Time) {
	b.URL = strings.TrimSpace(b.URL)
	b.Title, _ = TruncateRunes(strings.TrimSpace(b.Title), MaxBookmarkTitle)
	b.Summary, _ = TruncateRunes(strings.TrimSpace(b.Summary), MaxBookmarkSummary)
	b.Category, _ = TruncateRunes(strings.TrimSpace(b.Category), MaxCategoryName)
	if b.URL != "" {
		if norm, err := NormalizeBookmarkURL(b.URL); err == nil {
			b.URL = norm
		}
		if strings.TrimSpace(b.Title) == "" {
			b.Title = BookmarkHost(b.URL)
		}
	}
	if b.CreatedAt.IsZero() {
		b.CreatedAt = now
	}
}

// NormalizeCategoryName 归一化分类名：去首尾空白并按上限截断。
//
// 参数：
//   - name：原始分类名。
//
// 返回：归一化后的分类名（可能为空串，表示未分类）。
func NormalizeCategoryName(name string) string {
	out, _ := TruncateRunes(strings.TrimSpace(name), MaxCategoryName)
	return out
}

// LLMSettings 是大模型（OpenAI 兼容接口）的配置；API Key 不落盘，存密码库 llm:apikey。
type LLMSettings struct {
	// Enabled 为真时才调用大模型生成每日推荐；关闭或配置不全时用本地规则降级。
	Enabled bool `json:"enabled,omitempty"`
	// Provider 是厂商预设 ID（见 LLMProviders）；空串或 LLMProviderCustom 表示手动配置。
	Provider string `json:"provider,omitempty"`
	// Endpoint 是兼容 /chat/completions 的服务根地址，如 https://api.openai.com/v1。
	Endpoint string `json:"endpoint,omitempty"`
	// Model 是模型名，如 gpt-4o-mini。
	Model string `json:"model,omitempty"`
}

// Normalize 归一化大模型配置：各字段去首尾空白，地址另去掉末尾斜杠。
func (s LLMSettings) Normalize() LLMSettings {
	return LLMSettings{
		Enabled:  s.Enabled,
		Provider: strings.TrimSpace(s.Provider),
		Endpoint: strings.TrimRight(strings.TrimSpace(s.Endpoint), "/"),
		Model:    strings.TrimSpace(s.Model),
	}
}

// Configured 报告大模型配置是否填齐（是否启用与是否有 Key 由调用方另行判断）。
//
// 返回：Endpoint 与 Model 都非空时为 true。
func (s LLMSettings) Configured() bool {
	n := s.Normalize()
	return n.Enabled && n.Endpoint != "" && n.Model != ""
}

// BookmarkSettings 是书签与限时分享的默认配置。
type BookmarkSettings struct {
	// ShareTTLMinutes 是新建分享的默认有效期（分钟）；0 表示默认 60 分钟。
	ShareTTLMinutes int `json:"shareTtlMinutes,omitempty"`
	// ShareMaxVisits 是新建分享的默认访问次数上限；0 表示不限次数。
	ShareMaxVisits int `json:"shareMaxVisits,omitempty"`
	// SharePort 是本地分享服务的固定端口；0 表示自动挑选空闲端口。
	SharePort int `json:"sharePort,omitempty"`
	// Layout 是书签列表的展示方式：BookmarkLayoutList 为列显示，
	// 空串或未知值为默认的卡片视图（BookmarkLayoutCards）。
	Layout string `json:"layout,omitempty"`
}

// 默认的分享有效期与次数上限（分钟 / 0 表示不限）。
const (
	DefaultShareTTLMinutes = 60
	DefaultShareMaxVisits  = 0
)

// 书签列表的展示方式：列显示（紧凑单列行）与卡片视图（多列网格）。
// 空串表示默认的卡片视图，不写盘。
const (
	BookmarkLayoutCards = "cards" // 卡片视图（默认）
	BookmarkLayoutList  = "list"  // 列显示：紧凑单列行
)

// EffectiveLayout 返回生效的书签展示方式；空串与未知值都回落默认的卡片视图。
//
// 返回：BookmarkLayoutList 或 BookmarkLayoutCards。
func (s BookmarkSettings) EffectiveLayout() string {
	if s.Layout == BookmarkLayoutList {
		return BookmarkLayoutList
	}
	return BookmarkLayoutCards
}

// EffectiveShareTTL 返回生效的分享有效期（分钟）。
//
// 返回：配置值 ≤ 0 时用默认 60。
func (s BookmarkSettings) EffectiveShareTTL() int {
	if s.ShareTTLMinutes <= 0 {
		return DefaultShareTTLMinutes
	}
	return s.ShareTTLMinutes
}

// EffectiveShareMaxVisits 返回生效的分享次数上限；≤ 0 表示不限。
//
// 返回：配置值（负数按 0 处理）。
func (s BookmarkSettings) EffectiveShareMaxVisits() int {
	if s.ShareMaxVisits < 0 {
		return 0
	}
	return s.ShareMaxVisits
}

// FormatShareExpiry 把分享的失效时间格式化为界面文案（本地时区）。
//
// 参数：
//   - sh：分享记录。
//
// 返回：如「2026-12-31 18:00 过期」或「永久有效」。
func FormatShareExpiry(sh BookmarkShare) string {
	if sh.ExpiresAt.IsZero() {
		return "永久有效"
	}
	return sh.ExpiresAt.Local().Format("2006-01-02 15:04") + " 过期"
}
