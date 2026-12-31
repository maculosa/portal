// 文件：recommend.go
// 功能：书签的业务编排——首页「每日推荐」的生成（大模型优先、失败或无配置时本地规则降级），
//
//	以及海报卡片内容的组装。本包不触碰界面，可在后台协程中安全调用。
//
// 作者：Portal
// 日期：2026-12-31
package bookmark

import (
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"strings"
	"time"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/platform/llm"
	"cc.banmao.portal/portal/internal/platform/poster"
)

// 推荐相关的文案长度上限。
const (
	maxCopyRunes = 180
	maxNewRunes  = 120
)

// Input 是生成每日推荐所需的全部输入（只读快照，调用方在后台协程开始前采集）。
type Input struct {
	// Date 是推荐日期（YYYY-MM-DD）。
	Date string
	// Existing 是用户已添加的书签（应已剔除未解锁的隐藏占位）。
	Existing []domain.Bookmark
	// Categories 是现有分类清单，供大模型挑选新书签的归类。
	Categories []string
}

// Candidate 表示推荐结果里的一条书签。
type Candidate struct {
	Title   string // 标题
	URL     string // 归一化后的地址
	Summary string // 摘要
	Copy    string // 推荐文案
	ID      string // 已有书签的 ID（新书签为空）
}

// curated 是本地降级时可选的新书签站点清单，均为稳定的公开文档或工具站点。
type curated struct {
	Title   string
	URL     string
	Summary string
	Cat     string
}

// curatedSites 是离线推荐候选；按日期轮换挑选尚未添加且不在已添加列表中的一个。
var curatedSites = []curated{
	{"Go 标准库文档", "https://pkg.go.dev/std", "Go 标准库的官方文档入口，查包、看示例、读设计说明都很顺手。", "学习"},
	{"MDN Web Docs", "https://developer.mozilla.org/zh-CN/", "前端与 Web 平台最可靠的中文参考，HTML、CSS、JavaScript 一应俱全。", "学习"},
	{"GitHub Trending", "https://github.com/trending", "看看今天开源世界里最受关注的仓库，常常能发现值得收藏的小工具。", "工具"},
	{"Hacker News", "https://news.ycombinator.com/", "极客们的早报，技术、创业与工程实践的讨论浓度很高。", "阅读"},
	{"Notion 模板库", "https://www.notion.com/templates", "大量现成的笔记、项目与习惯模板，适合对照着搭建自己的工作流。", "工具"},
	{"Figma 社区", "https://www.figma.com/community", "免费的设计稿与组件库，界面灵感与规范参考都能找到。", "工具"},
	{"Google 字体", "https://fonts.google.com/", "可免费商用的开源字体集合，做海报与界面选字时很实用。", "工具"},
	{"Excalidraw", "https://excalidraw.com/", "开箱即用的手绘风白板，画架构草图和流程图毫不费力。", "工具"},
	{"Can I Use", "https://caniuse.com/", "查询浏览器特性兼容性的老牌站点，做技术选型前先查一查。", "工具"},
	{"Photopea", "https://www.photopea.com/", "浏览器里的在线图片编辑器，应急改图、抠图都有现成工具。", "工具"},
}

// Recommender 是每日推荐的生成器；llmClient 为 nil 或未配置时使用本地规则降级。
type Recommender struct {
	llmClient *llm.Client
	now       func() time.Time
}

// NewRecommender 构造推荐生成器。
//
// 参数：
//   - llmClient：OpenAI 兼容客户端；nil 表示没有可用的大模型配置（离线模式）。
//
// 返回：*Recommender。
func NewRecommender(llmClient *llm.Client) *Recommender {
	return &Recommender{llmClient: llmClient, now: time.Now}
}

// Generate 生成某天的推荐：优先调用大模型，网络失败/未配置/解析不合法时自动降级为离线规则。
//
// 参数：
//   - ctx：上下文（取消或超时会立即落到离线降级，不会让界面卡住）；
//   - in：已添加书签与分类的快照。
//
// 返回：
//   - 推荐记录（已填好 Date、Source、GeneratedAt；不会返回错误）。
func (r *Recommender) Generate(ctx context.Context, in Input) domain.DailyRecommend {
	date := strings.TrimSpace(in.Date)
	if date == "" {
		date = r.clock().Format("2006-01-02")
	}
	in.Date = date
	if r.llmClient != nil && r.llmClient.Configured() {
		if rec, ok := r.generateWithLLM(ctx, in); ok {
			rec.Date = date
			rec.Source = domain.RecommendSourceLLM
			rec.GeneratedAt = r.clock()
			return rec
		}
	}
	rec := r.Offline(in)
	rec.Date = date
	rec.Source = domain.RecommendSourceOffline
	rec.GeneratedAt = r.clock()
	return rec
}

// clock 返回当前时间；测试可注入固定时间。
func (r *Recommender) clock() time.Time {
	if r.now != nil {
		return r.now()
	}
	return time.Now()
}

// systemPrompt 是大模型的系统提示词：约束输出为 JSON，且新书签必须是 http/https 真实站点。
const systemPrompt = `你是浏览器书签助手。用户会给出他已有的书签（JSON）和今天的日期。
请推荐：
1. 一个“已添加”的书签：从用户已有书签中挑选一个今天最值得重读的；
2. 一个“未添加”的新书签：一个真实存在的、非用户已有书签的优质中文或英文网站。
并为两条各写一句不超过 40 字的中文推荐文案。
只输出 JSON 对象，不要 Markdown 代码块或任何多余文字，格式：
{"added":{"id":"已有书签的 id","title":"标题","url":"链接","copy":"推荐文案"},
 "new":{"title":"标题","url":"https://...","summary":"一句话摘要","category":"分类名","copy":"推荐文案"}}`

// generateWithLLM 调用大模型并解析结果；任何一步失败都返回 ok=false 以触发离线降级。
func (r *Recommender) generateWithLLM(ctx context.Context, in Input) (domain.DailyRecommend, bool) {
	msgs := buildMessages(in)
	content, err := r.llmClient.Complete(ctx, msgs, 0.5, 600)
	if err != nil {
		return domain.DailyRecommend{}, false
	}
	parsed, ok := parseLLMResult(content)
	if !ok {
		return domain.DailyRecommend{}, false
	}
	existing := activeBookmarks(in.Existing)
	// 已添加：按 id 或 url 匹配已有书签，匹配不到时用第一条已有书签兜底。
	addedPick, hasAdded := matchExisting(parsed.Added, existing)
	if !hasAdded && len(existing) > 0 {
		fallback := pickOfflineAdded(existing, in.Date)
		addedPick, hasAdded = fallback, true
	}
	// 新书签：归一化地址，必须是 http/https，且不能与已有书签重复。
	newURL, err := domain.NormalizeBookmarkURL(parsed.New.URL)
	if err != nil || !isWebURL(newURL) || existsKey(existing, newURL) {
		// 大模型给的新书签不可用时，只降级新书签这一半，保留已添加与文案。
		offlineNew := pickOfflineNew(existing, in.Date)
		parsed.New.Title = offlineNew.Title
		parsed.New.URL = offlineNew.URL
		parsed.New.Summary = offlineNew.Summary
		parsed.New.Category = offlineNew.Cat
		newURL = offlineNew.URL
	}
	rec := domain.DailyRecommend{
		NewTitle:   firstNonEmpty(trimText(parsed.New.Title, maxNewRunes), hostOf(newURL)),
		NewURL:     newURL,
		NewSummary: trimText(parsed.New.Summary, maxCopyRunes),
		CopyNew:    trimText(firstNonEmpty(parsed.New.Copy, offlineCopyNew(parsed.New.Title, in.Date)), maxCopyRunes),
	}
	if hasAdded {
		rec.AddedID = addedPick.ID
		rec.AddedTitle = addedPick.Title
		rec.AddedURL = addedPick.URL
		rec.AddedSummary = addedPick.Summary
		rec.CopyAdded = trimText(firstNonEmpty(parsed.Added.Copy, offlineCopyAdded(addedPick.Title, in.Date)), maxCopyRunes)
	}
	return rec, true
}

// buildMessages 构造发给大模型的对话消息：系统约束 + 用户书签快照。
func buildMessages(in Input) []llm.Message {
	type item struct {
		ID       string `json:"id"`
		Title    string `json:"title"`
		URL      string `json:"url"`
		Summary  string `json:"summary,omitempty"`
		Category string `json:"category,omitempty"`
	}
	existing := activeBookmarks(in.Existing)
	items := make([]item, 0, len(existing))
	for _, b := range existing {
		items = append(items, item{
			ID:       b.ID,
			Title:    b.DisplayTitle(),
			URL:      b.URL,
			Summary:  b.Summary,
			Category: b.Category,
		})
	}
	payload := map[string]any{
		"date":       in.Date,
		"categories": in.Categories,
		"existing":   items,
	}
	data, _ := json.Marshal(payload)
	return []llm.Message{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: string(data)},
	}
}

// llmResult 是解析大模型 JSON 回复的中间结构。
type llmResult struct {
	Added struct {
		ID    string `json:"id"`
		Title string `json:"title"`
		URL   string `json:"url"`
		Copy  string `json:"copy"`
	} `json:"added"`
	New struct {
		Title    string `json:"title"`
		URL      string `json:"url"`
		Summary  string `json:"summary"`
		Category string `json:"category"`
		Copy     string `json:"copy"`
	} `json:"new"`
}

// parseLLMResult 从回复文本中提取 JSON 对象并解析；容忍代码块包裹与前后多余文字。
func parseLLMResult(content string) (llmResult, bool) {
	text := strings.TrimSpace(content)
	text = strings.TrimPrefix(text, "```json")
	text = strings.TrimPrefix(text, "```JSON")
	text = strings.TrimPrefix(text, "```")
	text = strings.TrimSuffix(text, "```")
	text = strings.TrimSpace(text)
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		return llmResult{}, false
	}
	var parsed llmResult
	if err := json.Unmarshal([]byte(text[start:end+1]), &parsed); err != nil {
		return llmResult{}, false
	}
	return parsed, true
}

// matchExisting 在已有书签中查找大模型选中的那条：先按 ID，再按归一化 URL，最后按标题。
func matchExisting(added struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	URL   string `json:"url"`
	Copy  string `json:"copy"`
}, existing []domain.Bookmark) (domain.Bookmark, bool) {
	if added.ID != "" {
		for _, b := range existing {
			if b.ID == added.ID {
				return b, true
			}
		}
	}
	if added.URL != "" {
		key := domain.BookmarkKey(added.URL)
		for _, b := range existing {
			if domain.BookmarkKey(b.URL) == key {
				return b, true
			}
		}
	}
	title := strings.TrimSpace(added.Title)
	if title != "" {
		for _, b := range existing {
			if b.DisplayTitle() == title {
				return b, true
			}
		}
	}
	return domain.Bookmark{}, false
}

// Offline 使用本地规则生成推荐：不联网、对同一天稳定可复现。
//
// 参数：
//   - in：已添加书签与日期快照。
//
// 返回：推荐记录（Source 由调用方填写）。
func (r *Recommender) Offline(in Input) domain.DailyRecommend {
	date := in.Date
	if date == "" {
		date = r.clock().Format("2006-01-02")
	}
	existing := activeBookmarks(in.Existing)
	rec := domain.DailyRecommend{Date: date}
	if len(existing) > 0 {
		picked := pickOfflineAdded(existing, date)
		rec.AddedID = picked.ID
		rec.AddedTitle = picked.DisplayTitle()
		rec.AddedURL = picked.URL
		rec.AddedSummary = picked.Summary
		rec.CopyAdded = offlineCopyAdded(rec.AddedTitle, date)
	}
	newPick := pickOfflineNew(existing, date)
	rec.NewTitle = newPick.Title
	rec.NewURL = newPick.URL
	rec.NewSummary = newPick.Summary
	rec.CopyNew = offlineCopyNew(newPick.Title, date)
	return rec
}

// activeBookmarks 过滤掉未解锁的隐藏占位（URL 为空）并复制为新切片，避免并发读写底层数组。
func activeBookmarks(list []domain.Bookmark) []domain.Bookmark {
	out := make([]domain.Bookmark, 0, len(list))
	for _, b := range list {
		if b.URL == "" {
			continue
		}
		out = append(out, b)
	}
	return out
}

// pickOfflineAdded 按日期与书签键的哈希挑一条已添加书签；同一天结果稳定。
func pickOfflineAdded(existing []domain.Bookmark, date string) domain.Bookmark {
	if len(existing) == 1 {
		return existing[0]
	}
	// 优先从收藏/常用里挑；都没有时从全部里挑。
	var pool []domain.Bookmark
	for _, b := range existing {
		if b.Favorite || b.Frequent {
			pool = append(pool, b)
		}
	}
	if len(pool) == 0 {
		pool = existing
	}
	// 按书签键排序保证输入顺序不影响结果，再按日期哈希取模。
	seed := hashString(date)
	best := pool[0]
	bestScore := scoreBookmark(best, seed)
	for i := 1; i < len(pool); i++ {
		sc := scoreBookmark(pool[i], seed)
		if sc > bestScore {
			best, bestScore = pool[i], sc
		}
	}
	return best
}

// scoreBookmark 给书签算一个与日期相关的稳定分数（0~9999）。
func scoreBookmark(b domain.Bookmark, seed uint64) int {
	h := hashString(b.ID)
	// 混入 seed，保证不同日期排序不同。
	h ^= seed * 1099511628211
	h ^= h >> 33
	return int(h % 10000)
}

// hashString 返回字符串的 FNV-1a 64 位哈希。
func hashString(s string) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(s))
	return h.Sum64()
}

// pickOfflineNew 从内置清单里按日期轮换挑一个尚未添加的书签。
func pickOfflineNew(existing []domain.Bookmark, date string) curated {
	start := int(hashString(date) % uint64(len(curatedSites)))
	for i := 0; i < len(curatedSites); i++ {
		c := curatedSites[(start+i)%len(curatedSites)]
		if !existsKey(existing, c.URL) {
			return c
		}
	}
	// 全部已添加时仍返回日期对应的那一个（界面会提示已添加过）。
	return curatedSites[start]
}

// existsKey 判断地址是否已在书签列表中（按判重键比较，忽略协议与末尾斜杠差异）。
func existsKey(existing []domain.Bookmark, rawURL string) bool {
	key := domain.BookmarkKey(rawURL)
	for _, b := range existing {
		if domain.BookmarkKey(b.URL) == key {
			return true
		}
	}
	return false
}

// copyTemplatesAdded 是已添加书签的离线文案模板；%s 是标题，第二个 %s 是理由。
var copyTemplatesAdded = []string{
	"今天重温《%s》：%s",
	"值得再读一遍的《%s》：%s",
	"今日推荐《%s》，%s",
}

// copyReasonsAdded 是已添加书签的离线推荐理由。
var copyReasonsAdded = []string{
	"常看常新的好东西，适合每天花几分钟扫一眼。",
	"收藏夹里的老朋友，今天不妨再打开一次。",
	"知识需要反复回看，今天正好复习一下。",
}

// offlineCopyAdded 生成已添加书签的离线文案。
func offlineCopyAdded(title, date string) string {
	if title == "" {
		title = "这条书签"
	}
	h := hashString(date + "|added")
	tpl := copyTemplatesAdded[h%uint64(len(copyTemplatesAdded))]
	reason := copyReasonsAdded[(h/7)%uint64(len(copyReasonsAdded))]
	return fmt.Sprintf(tpl, title, reason)
}

// copyTemplatesNew 是新书签的离线文案模板。
var copyTemplatesNew = []string{
	"今天发现一个值得收藏的新站点：%s，%s",
	"新书签推荐：%s，%s",
	"给收藏夹添个新朋友——%s，%s",
}

// copyReasonsNew 是新书签的离线推荐理由。
var copyReasonsNew = []string{
	"抽空打开看看，也许正好派上用场。",
	"品质稳定的站点，值得放进书签栏。",
	"和你的收藏很搭，不妨先收藏再慢慢逛。",
}

// offlineCopyNew 生成新书签的离线文案。
func offlineCopyNew(title, date string) string {
	if title == "" {
		title = "新站点"
	}
	h := hashString(date + "|new")
	tpl := copyTemplatesNew[h%uint64(len(copyTemplatesNew))]
	reason := copyReasonsNew[(h/11)%uint64(len(copyReasonsNew))]
	return fmt.Sprintf(tpl, title, reason)
}

// isWebURL 判断归一化后的地址是否是 http/https。
func isWebURL(rawURL string) bool {
	lower := strings.ToLower(strings.TrimSpace(rawURL))
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
}

// hostOf 从地址中取出域名；解析失败返回空串。
func hostOf(rawURL string) string {
	norm, err := domain.NormalizeBookmarkURL(rawURL)
	if err != nil {
		return ""
	}
	return domain.BookmarkHost(norm)
}

// firstNonEmpty 返回第一个非空白的候选值。
func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// trimText 按字符数裁剪文本并去除首尾空白。
func trimText(s string, max int) string {
	s = strings.TrimSpace(s)
	if max <= 0 {
		return s
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}

// PosterCard 把书签与可选推荐文案组装为海报渲染输入。
//
// 参数：
//   - b：书签；
//   - copyText：推荐文案（空则不展示引文）；
//   - at：海报日期（零值用当前时间）。
//
// 返回：可直接交给 poster.Render 的卡片。
func PosterCard(b domain.Bookmark, copyText string, at time.Time) poster.Card {
	return poster.Card{
		Title:    b.DisplayTitle(),
		Host:     b.DisplayHost(),
		Summary:  b.Summary,
		Category: b.Category,
		Copy:     copyText,
		URL:      b.URL,
		Date:     at,
		Brand:    "Portal 书签",
	}
}
