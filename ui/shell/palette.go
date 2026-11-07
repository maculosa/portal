// 文件：palette.go
// 功能：命令面板（⌘K）的候选模型与纯排序逻辑，不依赖界面，便于单测。
//       规则：完全匹配 > 前缀匹配 > 包含匹配；同档按最近使用时间倒序；
//       结果按「动作 / 项目 / 服务器 / 账号」分组，每组最多保留固定条数。
// 作者：Portal
// 日期：2026-11-06

package shell

import (
	"sort"
	"strings"
	"time"
)

// 分组标题：命令面板的结果按这几组展示，常量顺序即展示顺序。
const (
	paletteGroupAction  = "动作"  // 可执行的动作（新建、打开设置、切换模块、部署）
	paletteGroupProject = "项目"  // 本地项目
	paletteGroupServer  = "服务器" // 全局服务器库
	paletteGroupAccount = "账号"  // 全局账号库
)

// paletteGroupOrder 是分组的展示顺序：动作在前，实体按日常使用的主次排列。
var paletteGroupOrder = []string{
	paletteGroupAction, paletteGroupProject, paletteGroupServer, paletteGroupAccount,
}

// paletteLimit 是每组默认保留的条数；超出的条数只体现在「查看全部（N）」里。
const paletteLimit = 5

// paletteCandidate 是一条候选：动作或实体。
type paletteCandidate struct {
	ID       string    // 稳定标识：动作 ID，或 "project:<id>" / "server:<id>" / "account:<id>" / "task:<项目ID>:<任务ID>"
	Category string    // 分组标题，取值见 paletteGroup* 常量
	Title    string    // 主文本（排序与展示都以它为准）
	Detail   string    // 次要说明；主文本不命中时按包含匹配兜底
	Body     string    // 内容正文（备注、标签、命令等）；标题与说明都不命中时按包含匹配兜底
	UsedAt   time.Time // 最近使用时间：同档时新的排在前面
}

// paletteHit 是一条命中结果。
type paletteHit struct {
	Candidate paletteCandidate // 命中的候选
	Score     int              // 匹配档位：越小越靠前（0 完全、1 前缀、2 包含、3 仅说明命中、4 仅正文命中）
	Snippet   string           // 正文命中时的片段；其他档位为空
}

// 匹配档位：数值越小越靠前。
const (
	paletteScoreExact    = 0 // 标题完全匹配
	paletteScorePrefix   = 1 // 标题前缀匹配
	paletteScoreContains = 2 // 标题包含
	paletteScoreDetail   = 3 // 仅在说明里命中
	paletteScoreBody     = 4 // 仅在内容正文里命中
)

// paletteSnippetRadius 是正文命中片段在命中词前后各保留的字符数（按 rune 计）。
const paletteSnippetRadius = 24

// paletteGroup 是一组结果。
type paletteGroup struct {
	Title string       // 分组标题
	Hits  []paletteHit // 组内结果（已按 limit 截断）
	Total int          // 截断前的条数，用于「查看全部（N）」
}

// normalizePaletteText 把文本归一成匹配用的小写形式：去首尾空白并转小写。
// 中文不受 ToLower 影响，大小写规则只对拉丁字母生效。
//
// 参数：
//   - s：原始文本。
//
// 返回：归一后的文本。
func normalizePaletteText(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

// paletteMatchScore 计算一条候选相对查询词的匹配档位。
//
// 参数：
//   - query：已归一化的查询词；空串表示不过滤。
//   - title：候选主文本。
//   - detail：候选次要说明。
//   - body：候选内容正文（备注、标签、命令等）。
//
// 返回：
//   - score：0 完全匹配、1 前缀匹配、2 包含匹配、3 仅在说明里命中、4 仅在正文里命中；
//   - ok：是否命中。
func paletteMatchScore(query, title, detail, body string) (int, bool) {
	if query == "" {
		return paletteScoreExact, true
	}
	t := normalizePaletteText(title)
	switch {
	case t == query:
		return paletteScoreExact, true
	case strings.HasPrefix(t, query):
		return paletteScorePrefix, true
	case strings.Contains(t, query):
		return paletteScoreContains, true
	case strings.Contains(normalizePaletteText(detail), query):
		return paletteScoreDetail, true
	case strings.Contains(normalizePaletteText(body), query):
		return paletteScoreBody, true
	}
	return 0, false
}

// paletteSnippet 从正文里截出命中词附近的一小段，供结果行展示。
// 换行与连续空白压成单个空格，两端按需补省略号。
//
// 参数：
//   - body：候选正文。
//   - query：已归一化的查询词；空串或未命中时返回空串。
//
// 返回：命中片段；未命中返回空串。
func paletteSnippet(body, query string) string {
	if query == "" {
		return ""
	}
	runes := []rune(body)
	lower := []rune(normalizePaletteText(body))
	q := []rune(query)
	if len(q) == 0 || len(q) > len(lower) {
		return ""
	}
	index := -1
	for i := 0; i+len(q) <= len(lower); i++ {
		if string(lower[i:i+len(q)]) == string(q) {
			index = i
			break
		}
	}
	if index < 0 {
		return ""
	}
	start := max(0, index-paletteSnippetRadius)
	end := min(len(runes), index+len(q)+paletteSnippetRadius)
	snippet := strings.Join(strings.Fields(string(runes[start:end])), " ")
	if start > 0 {
		snippet = "…" + snippet
	}
	if end < len(runes) {
		snippet += "…"
	}
	return snippet
}

// paletteLess 定义命中结果的排序：先按匹配档位，再按最近使用时间倒序，
// 最后按标题与标识保证同分同时间的结果顺序稳定（避免每帧抖动）。
//
// 参数：
//   - a、b：两条命中结果。
//
// 返回：a 是否应排在 b 前面。
func paletteLess(a, b paletteHit) bool {
	if a.Score != b.Score {
		return a.Score < b.Score
	}
	if !a.Candidate.UsedAt.Equal(b.Candidate.UsedAt) {
		return a.Candidate.UsedAt.After(b.Candidate.UsedAt)
	}
	if a.Candidate.Title != b.Candidate.Title {
		return a.Candidate.Title < b.Candidate.Title
	}
	return a.Candidate.ID < b.Candidate.ID
}

// rankPalette 过滤、排序并按分组输出候选。
//
// 参数：
//   - query：用户输入；空串表示不过滤，按最近使用时间倒序（相当于「最近使用」）。
//   - candidates：全部候选。
//   - limit：每组最多返回的条数；≤0 表示不截断。
//
// 返回：非空分组，顺序同 paletteGroupOrder，未知分组按名称排在最后。
func rankPalette(query string, candidates []paletteCandidate, limit int) []paletteGroup {
	q := normalizePaletteText(query)
	var hits []paletteHit
	for _, cand := range candidates {
		score, ok := paletteMatchScore(q, cand.Title, cand.Detail, cand.Body)
		if !ok {
			continue
		}
		hit := paletteHit{Candidate: cand, Score: score}
		if score == paletteScoreBody {
			hit.Snippet = paletteSnippet(cand.Body, q)
		}
		hits = append(hits, hit)
	}
	sort.SliceStable(hits, func(i, j int) bool { return paletteLess(hits[i], hits[j]) })

	byCategory := map[string][]paletteHit{}
	for _, hit := range hits {
		byCategory[hit.Candidate.Category] = append(byCategory[hit.Candidate.Category], hit)
	}

	var groups []paletteGroup
	seen := map[string]bool{}
	appendGroup := func(title string) {
		groupHits := byCategory[title]
		if len(groupHits) == 0 {
			return
		}
		seen[title] = true
		total := len(groupHits)
		if limit > 0 && len(groupHits) > limit {
			groupHits = groupHits[:limit]
		}
		groups = append(groups, paletteGroup{Title: title, Hits: groupHits, Total: total})
	}
	for _, title := range paletteGroupOrder {
		appendGroup(title)
	}
	// 未来新增的分组按名称排在最后，保证结果不会因为漏写顺序而消失。
	var extra []string
	for title := range byCategory {
		if !seen[title] {
			extra = append(extra, title)
		}
	}
	sort.Strings(extra)
	for _, title := range extra {
		appendGroup(title)
	}
	return groups
}

// paletteFlatten 把分组结果摊平成一条序列，供键盘上下移动使用。
//
// 参数：
//   - groups：rankPalette 的输出。
//
// 返回：按展示顺序排列的命中结果。
func paletteFlatten(groups []paletteGroup) []paletteHit {
	var out []paletteHit
	for _, group := range groups {
		out = append(out, group.Hits...)
	}
	return out
}
