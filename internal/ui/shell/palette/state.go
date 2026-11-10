// 文件：state.go
// 功能：命令面板（⌘K）的会话状态、候选模型与纯排序逻辑，不依赖界面，便于单测。
//       规则：完全匹配 > 前缀匹配 > 包含匹配；同档按最近使用时间倒序；
//       结果按「动作 / 项目 / 服务器 / 账号」分组，每组最多保留固定条数。
// 作者：Portal
// 日期：2026-11-09

package palette

import (
	"cc.banmao.portal/portal/internal/domain"
	"sort"
	"strings"
	"time"
)

// 分组标题：命令面板的结果按这几组展示，常量顺序即展示顺序。
const (
	GroupAction  = "动作"  // 可执行的动作（新建、打开设置、切换模块、部署）
	GroupProject = "项目"  // 本地项目
	GroupServer  = "服务器" // 全局服务器库
	GroupAccount = "账号"  // 全局账号库
)

// groupOrder 是分组的展示顺序：动作在前，实体按日常使用的主次排列。
var groupOrder = []string{
	GroupAction, GroupProject, GroupServer, GroupAccount,
}

// Limit 是每组默认保留的条数；超出的条数只体现在「查看全部（N）」里。
const Limit = 5

// State 是命令面板的会话状态；关闭后输入与光标保留，下次打开时清空。
type State struct {
	Open   bool   // 面板是否打开
	Query  string // 输入框内容
	Cursor int    // 当前选中项在扁平结果里的下标
	Focus  bool   // 下一帧把焦点交给输入框
	Reveal bool   // 下一帧把选中项滚入可视区
}

// Candidate 是一条候选：动作或实体。
type Candidate struct {
	ID       string    // 稳定标识：动作 ID，或 "project:<id>" / "server:<id>" / "account:<id>" / "task:<项目ID>:<任务ID>"
	Category string    // 分组标题，取值见 Group* 常量
	Title    string    // 主文本（排序与展示都以它为准）
	Detail   string    // 次要说明；主文本不命中时按包含匹配兜底
	Body     string    // 内容正文（备注、标签、命令等）；标题与说明都不命中时按包含匹配兜底
	UsedAt   time.Time // 最近使用时间：同档时新的排在前面
}

// Hit 是一条命中结果。
type Hit struct {
	Candidate Candidate // 命中的候选
	Score     int       // 匹配档位：越小越靠前（0 完全、1 前缀、2 包含、3 仅说明命中、4 仅正文命中）
	Snippet   string    // 正文命中时的片段；其他档位为空
}

// 匹配档位：数值越小越靠前。
const (
	ScoreExact    = 0 // 标题完全匹配
	ScorePrefix   = 1 // 标题前缀匹配
	ScoreContains = 2 // 标题包含
	ScoreDetail   = 3 // 仅在说明里命中
	ScoreBody     = 4 // 仅在内容正文里命中
)

// snippetRadius 是正文命中片段在命中词前后各保留的字符数（按 rune 计）。
const snippetRadius = 24

// Group 是一组结果。
type Group struct {
	Title string // 分组标题
	Hits  []Hit  // 组内结果（已按 Limit 截断）
	Total int    // 截断前的条数，用于「查看全部（N）」
}

// NormalizeText 把文本归一成匹配用的小写形式：去首尾空白并转小写。
// 中文不受 ToLower 影响，大小写规则只对拉丁字母生效。
//
// 参数：
//   - s：原始文本。
//
// 返回：归一后的文本。
func NormalizeText(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

// MatchScore 计算一条候选相对查询词的匹配档位。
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
func MatchScore(query, title, detail, body string) (int, bool) {
	if query == "" {
		return ScoreExact, true
	}
	t := NormalizeText(title)
	switch {
	case t == query:
		return ScoreExact, true
	case strings.HasPrefix(t, query):
		return ScorePrefix, true
	case strings.Contains(t, query):
		return ScoreContains, true
	case strings.Contains(NormalizeText(detail), query):
		return ScoreDetail, true
	case strings.Contains(NormalizeText(body), query):
		return ScoreBody, true
	}
	return 0, false
}

// Snippet 从正文里截出命中词附近的一小段，供结果行展示。
// 换行与连续空白压成单个空格，两端按需补省略号。
//
// 参数：
//   - body：候选正文。
//   - query：已归一化的查询词；空串或未命中时返回空串。
//
// 返回：命中片段；未命中返回空串。
func Snippet(body, query string) string {
	if query == "" {
		return ""
	}
	runes := []rune(body)
	lower := []rune(NormalizeText(body))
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
	start := max(0, index-snippetRadius)
	end := min(len(runes), index+len(q)+snippetRadius)
	snippet := strings.Join(strings.Fields(string(runes[start:end])), " ")
	if start > 0 {
		snippet = "…" + snippet
	}
	if end < len(runes) {
		snippet += "…"
	}
	return snippet
}

// hitLess 定义命中结果的排序：先按匹配档位，再按最近使用时间倒序，
// 最后按标题与标识保证同分同时间的结果顺序稳定（避免每帧抖动）。
//
// 参数：
//   - a、b：两条命中结果。
//
// 返回：a 是否应排在 b 前面。
func hitLess(a, b Hit) bool {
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

// Rank 过滤、排序并按分组输出候选。
//
// 参数：
//   - query：用户输入；空串表示不过滤，按最近使用时间倒序（相当于「最近使用」）。
//   - candidates：全部候选。
//   - limit：每组最多返回的条数；≤0 表示不截断。
//
// 返回：非空分组，顺序同 groupOrder，未知分组按名称排在最后。
func Rank(query string, candidates []Candidate, limit int) []Group {
	q := NormalizeText(query)
	var hits []Hit
	for _, cand := range candidates {
		score, ok := MatchScore(q, cand.Title, cand.Detail, cand.Body)
		if !ok {
			continue
		}
		hit := Hit{Candidate: cand, Score: score}
		if score == ScoreBody {
			hit.Snippet = Snippet(cand.Body, q)
		}
		hits = append(hits, hit)
	}
	sort.SliceStable(hits, func(i, j int) bool { return hitLess(hits[i], hits[j]) })

	byCategory := map[string][]Hit{}
	for _, hit := range hits {
		byCategory[hit.Candidate.Category] = append(byCategory[hit.Candidate.Category], hit)
	}

	var groups []Group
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
		groups = append(groups, Group{Title: title, Hits: groupHits, Total: total})
	}
	for _, title := range groupOrder {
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

// Flatten 把分组结果摊平成一条序列，供键盘上下移动使用。
//
// 参数：
//   - groups：Rank 的输出。
//
// 返回：按展示顺序排列的命中结果。
func Flatten(groups []Group) []Hit {
	var out []Hit
	for _, group := range groups {
		out = append(out, group.Hits...)
	}
	return out
}

// ProjectBody 汇总项目里可被内容搜索命中的文本：描述、标签与备注。
//
// 参数：
//   - p：项目。
//
// 返回：以换行连接的正文；全部为空时返回空串。
func ProjectBody(p domain.Project) string {
	return strings.TrimSpace(strings.Join([]string{
		p.Description, strings.Join(p.Tags, " "), p.Notes,
	}, "\n"))
}

// TaskBody 汇总任务里可被内容搜索命中的文本：工作目录与环境变量。
// 命令本身放在 Detail 里，档位更高，这里不重复。
//
// 参数：
//   - task：任务。
//
// 返回：以空格连接的正文；全部为空时返回空串。
func TaskBody(task domain.Task) string {
	return strings.TrimSpace(strings.Join([]string{task.Dir, strings.Join(task.Env, " ")}, " "))
}

// ServerBody 汇总服务器里可被内容搜索命中的文本：登录信息、备注、
// 资产字段与面板名称。
//
// 参数：
//   - srv：服务器。
//
// 返回：以换行连接的正文；全部为空时返回空串。
func ServerBody(srv domain.Server) string {
	panels := make([]string, 0, len(srv.Panels))
	for _, panel := range srv.Panels {
		panels = append(panels, panel.Label, panel.URL, panel.Account)
	}
	return strings.TrimSpace(strings.Join([]string{
		srv.User, srv.Dir, srv.Notes, srv.Vendor, srv.Region, srv.Company,
		strings.Join(srv.Tags, " "), strings.Join(panels, " "),
	}, "\n"))
}

// AccountBody 汇总账号里可被内容搜索命中的文本：凭据的登录账号与备注。
//
// 参数：
//   - acc：账号。
//
// 返回：以换行连接的正文；全部为空时返回空串。
func AccountBody(acc domain.Account) string {
	var lines []string
	for _, cred := range acc.Credentials {
		if cred.Account != "" {
			lines = append(lines, cred.Account)
		}
		if cred.Notes != "" {
			lines = append(lines, cred.Notes)
		}
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

// ServerDetail 返回服务器结果行右侧的说明：登录目标，有归属公司时一并带上。
//
// 参数：
//   - srv：服务器。
//
// 返回：说明文本；两者都为空时返回空串。
func ServerDetail(srv domain.Server) string {
	var parts []string
	if srv.Host != "" {
		parts = append(parts, srv.Host)
	}
	if srv.Company != "" {
		parts = append(parts, srv.Company)
	}
	return strings.Join(parts, " · ")
}

// 无结果时的创建入口标识：不走 Rank，只在「没有命中」时渲染。
const (
	createProject = "create:project" // 新建项目（选本地文件夹）
	createTask    = "create:task"    // 新建任务（用输入内容作任务名）
)

// CreateHits 在无结果时构造创建入口：任务（有当前项目时）与项目。
//
// 参数：
//   - query：输入内容，用作任务名与项目入口的提示；
//   - hasProject：当前是否在项目页（决定是否提供「新建任务」）。
//
// 返回：可被 ↑↓ 选中的创建入口，顺序固定。
func CreateHits(query string, hasProject bool) []Hit {
	var hits []Hit
	if hasProject && query != "" {
		hits = append(hits, Hit{Candidate: Candidate{
			ID: createTask, Category: GroupAction,
			Title: "新建任务：「" + query + "」", Detail: "把输入内容作为任务名",
		}})
	}
	hits = append(hits, Hit{Candidate: Candidate{
		ID: createProject, Category: GroupAction, Title: "新建项目…",
		Detail: "选择本地文件夹加入清单",
	}})
	return hits
}
