// 文件：enrich.go
// 功能：书签信息识别与分类建议的业务编排：抓取网页元数据得到标题与摘要，
//
//	调用大模型在现有分类中挑选或给出新分类；大模型未配置 / 失败时
//	按域名与关键词用本地规则匹配现有分类，匹配不到则不给分类建议。
//	本包不触碰界面，可在后台协程中安全调用。
//
// 作者：Portal
// 日期：2026-12-31
package bookmark

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/platform/llm"
	"cc.banmao.portal/portal/internal/platform/webmeta"
)

// 分类建议的来源标识。
const (
	CategorySourceLLM  = "llm"  // 大模型生成
	CategorySourceRule = "rule" // 本地规则匹配
)

// EnrichInput 是识别书签信息与生成分类建议的输入。
type EnrichInput struct {
	URL        string   // 书签地址（已归一化或可归一化的 http/https）
	Title      string   // 当前标题（可空，供大模型参考）
	Summary    string   // 当前摘要（可空，供大模型参考）
	Categories []string // 现有分类清单（供大模型挑选或本地规则匹配）
}

// EnrichResult 是识别结果：标题与摘要来自网页元数据，分类来自大模型或本地规则。
// 所有字段都可能为空；失败原因以可读短句给出，由界面决定如何展示。
type EnrichResult struct {
	Title          string // 网页标题
	Summary        string // 网页摘要
	Category       string // 分类建议；空表示没有建议
	CategorySource string // CategorySourceLLM / CategorySourceRule；无建议时为空
	FetchOK        bool   // 是否成功抓到并解析了网页
	FetchNote      string // 抓取失败时的可读原因
	LLMNote        string // 大模型未给出分类时的可读原因（未配置 / 调用失败）
}

// Enricher 是书签信息识别器；fetcher 或 llmClient 为 nil 时对应能力降级。
type Enricher struct {
	fetcher   *webmeta.Fetcher
	llmClient *llm.Client
}

// NewEnricher 构造书签信息识别器。
//
// 参数：
//   - fetcher：网页元数据抓取器；nil 时跳过抓取（标题与摘要保持为空）；
//   - llmClient：OpenAI 兼容客户端；nil 或未配置时分类走本地规则。
//
// 返回：*Enricher。
func NewEnricher(fetcher *webmeta.Fetcher, llmClient *llm.Client) *Enricher {
	return &Enricher{fetcher: fetcher, llmClient: llmClient}
}

// Enrich 抓取网页并生成分类建议：任何一步失败都不返回错误，而是把原因写进结果。
//
// 参数：
//   - ctx：上下文（取消或超时会立即中止抓取与模型调用）；
//   - in：地址、当前标题摘要与现有分类的快照。
//
// 返回：识别结果（字段可能为空，调用方按需回填）。
func (e *Enricher) Enrich(ctx context.Context, in EnrichInput) EnrichResult {
	var res EnrichResult
	normURL, err := domain.NormalizeBookmarkURL(in.URL)
	if err != nil {
		res.FetchNote = "地址无效"
		return res
	}
	in.URL = normURL
	// 1. 抓取网页元数据：得到标题与摘要。
	if e.fetcher != nil {
		meta, ferr := e.fetcher.Fetch(ctx, in.URL)
		if ferr != nil {
			res.FetchNote = fetchErrText(ferr)
		} else {
			res.FetchOK = true
			res.Title = clipRunes(meta.Title, domain.MaxBookmarkTitle)
			res.Summary = clipRunes(meta.Description, domain.MaxBookmarkSummary)
		}
	}
	// 2. 分类建议：大模型优先，失败或未配置时降级到本地规则。
	title := firstNonEmpty(in.Title, res.Title)
	summary := firstNonEmpty(in.Summary, res.Summary)
	if e.llmClient != nil && e.llmClient.Configured() {
		if cat, ok := e.categorizeWithLLM(ctx, in.URL, title, summary, in.Categories); ok {
			res.Category = cat
			res.CategorySource = CategorySourceLLM
			return res
		}
		res.LLMNote = "大模型调用失败"
	} else {
		res.LLMNote = "未配置或未启用大模型"
	}
	if cat := localCategory(in.URL, title, summary, in.Categories); cat != "" {
		res.Category = cat
		res.CategorySource = CategorySourceRule
	}
	return res
}

// categorizeSystemPrompt 是大模型分类的提示词：只输出 JSON，分类名简短。
const categorizeSystemPrompt = `你是浏览器书签分类助手。用户会给出一个书签的地址、标题、摘要（可能有缺失）以及他现有的分类清单。
请从现有分类中选择最合适的一个；如果现有分类都不合适，可以给一个简短的新分类名（不超过 8 个汉字）。
只输出 JSON 对象，不要 Markdown 代码块或任何多余文字，格式：
{"category":"分类名"}`

// categorizeWithLLM 调用大模型生成分类建议；任何失败或结果不合法都返回 ok=false。
func (e *Enricher) categorizeWithLLM(ctx context.Context, rawURL, title, summary string, categories []string) (string, bool) {
	payload, err := json.Marshal(map[string]any{
		"url":        rawURL,
		"title":      title,
		"summary":    summary,
		"categories": categories,
	})
	if err != nil {
		return "", false
	}
	msgs := []llm.Message{
		{Role: "system", Content: categorizeSystemPrompt},
		{Role: "user", Content: string(payload)},
	}
	content, err := e.llmClient.Complete(ctx, msgs, 0.2, 120)
	if err != nil {
		return "", false
	}
	raw, ok := parseCategoryResult(content)
	if !ok {
		return "", false
	}
	cat := normalizeSuggestedCategory(raw, categories)
	if cat == "" {
		return "", false
	}
	return cat, true
}

// parseCategoryResult 从回复文本中提取分类名：容忍代码块包裹、前后多余文字与 JSON / 纯文本两种形式。
func parseCategoryResult(content string) (string, bool) {
	text := strings.TrimSpace(content)
	text = strings.TrimPrefix(text, "```json")
	text = strings.TrimPrefix(text, "```JSON")
	text = strings.TrimPrefix(text, "```")
	text = strings.TrimSuffix(text, "```")
	text = strings.TrimSpace(text)
	if text == "" {
		return "", false
	}
	if start, end := strings.Index(text, "{"), strings.LastIndex(text, "}"); start >= 0 && end > start {
		var parsed struct {
			Category string `json:"category"`
		}
		if err := json.Unmarshal([]byte(text[start:end+1]), &parsed); err == nil {
			if c := strings.TrimSpace(parsed.Category); c != "" {
				return c, true
			}
		}
		return "", false
	}
	// 非 JSON：若整段是一行短文本，当作模型直接给出的分类名。
	line := strings.TrimSpace(strings.SplitN(text, "\n", 2)[0])
	line = strings.Trim(line, "\"'“”「」『』【】[]()（） ")
	if line == "" || len([]rune(line)) > domain.MaxCategoryName {
		return "", false
	}
	return line, true
}

// normalizeSuggestedCategory 归一化模型给出的分类名：去掉「未分类」之类的占位，
// 与现有分类忽略大小写 / 空白匹配时沿用现有写法，否则按上限截断。
func normalizeSuggestedCategory(raw string, categories []string) string {
	name := domain.NormalizeCategoryName(strings.Trim(raw, "\"'“”「」『』【】[]()（） "))
	switch name {
	case "", "未分类", "无", "没有", "其他分类":
		return ""
	}
	for _, existing := range categories {
		if strings.EqualFold(strings.TrimSpace(existing), name) {
			return domain.NormalizeCategoryName(existing)
		}
	}
	return name
}

// categoryRule 是本地规则的一条分类关键词表。
type categoryRule struct {
	category string   // 对应的默认分类名
	keywords []string // 命中的域名 / 关键词（小写）
}

// localCategoryRules 是离线分类规则：只在现有分类里挑选，不自动新建分类。
var localCategoryRules = []categoryRule{
	{"学习", []string{"learn", "study", "course", "tutorial", "wiki", "docs", "doc.", "/doc", "mdn", "go.dev", "pkg.go.dev", "developer.mozilla", "stackoverflow", "github.com", "gitlab", "leetcode", "教程", "文档", "学习", "课程", "百科"}},
	{"工具", []string{"tool", "convert", "editor", "generator", "calculator", "figma", "notion", "excalidraw", "canva", "photopea", "caniuse", "fonts.google", "工具", "在线", "转换", "生成", "计算"}},
	{"阅读", []string{"blog", "news", "medium", "zhihu", "jianshu", "rss", "read", "article", "substack", "hackernews", "news.ycombinator", "阅读", "博客", "新闻", "资讯", "专栏", "文章"}},
	{"工作", []string{"jira", "trello", "slack", "feishu", "dingtalk", "lark", "calendar", "mail", "notion.so", "工作", "项目", "协作", "会议", "邮箱", "日程"}},
}

// localCategory 用本地规则在现有分类里匹配：先在地址 / 标题 / 摘要里找现有分类名，
// 再按默认关键词表映射到同名现有分类；都匹配不到返回空串。
//
// 参数：
//   - rawURL：书签地址；
//   - title：标题（当前草稿或网页标题）；
//   - summary：摘要；
//   - categories：现有分类清单。
//
// 返回：命中的现有分类名（已归一化）；未命中返回空串。
func localCategory(rawURL, title, summary string, categories []string) string {
	if len(categories) == 0 {
		return ""
	}
	hay := strings.ToLower(strings.Join([]string{rawURL, title, summary}, " "))
	if strings.TrimSpace(hay) == "" {
		return ""
	}
	// 现有分类名直接出现在文本里时优先采用。
	for _, c := range categories {
		name := strings.TrimSpace(c)
		if name == "" {
			continue
		}
		if strings.Contains(hay, strings.ToLower(name)) {
			return domain.NormalizeCategoryName(name)
		}
	}
	// 再用默认关键词表映射到同名分类。
	for _, rule := range localCategoryRules {
		existing, ok := findCategory(categories, rule.category)
		if !ok {
			continue
		}
		for _, kw := range rule.keywords {
			if strings.Contains(hay, kw) {
				return existing
			}
		}
	}
	return ""
}

// findCategory 在现有分类里查找与 name 忽略大小写相等的项，返回其原始写法。
func findCategory(categories []string, name string) (string, bool) {
	for _, c := range categories {
		if strings.EqualFold(strings.TrimSpace(c), name) {
			if norm := domain.NormalizeCategoryName(c); norm != "" {
				return norm, true
			}
		}
	}
	return "", false
}

// fetchErrText 把抓取错误映射成界面可读的短原因。
func fetchErrText(err error) string {
	switch {
	case errors.Is(err, webmeta.ErrInvalidURL):
		return "地址无效"
	case errors.Is(err, webmeta.ErrTimeout):
		return "请求超时"
	case errors.Is(err, webmeta.ErrNotHTML):
		return "不是网页"
	case errors.Is(err, webmeta.ErrStatus):
		if code := webmeta.HTTPStatus(err); code != 0 {
			return "网页返回 " + itoa(code)
		}
		return "网页返回错误状态"
	default:
		return "无法连接网站"
	}
}

// itoa 把非负整数转成十进制字符串（避免仅为拼接状态码引入 strconv）。
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// clipRunes 按字符数截断文本并去除首尾空白；超长时直接截断（不加省略号，便于直接作为书签字段）。
func clipRunes(s string, max int) string {
	s = strings.TrimSpace(s)
	if max <= 0 {
		return s
	}
	out, _ := domain.TruncateRunes(s, max)
	return strings.TrimSpace(out)
}
