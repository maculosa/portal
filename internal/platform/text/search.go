// 文件：search.go
// 功能：检索用的纯文本工具：归一化查询词与截取命中片段。
//       命令面板（⌘K）与文档正文索引共用同一套规则，避免上层各自复制一份。
// 作者：Portal
// 日期：2026-11-15

package text

import "strings"

// snippetRadius 是命中片段在命中词前后各保留的字符数（按 rune 计）。
const snippetRadius = 24

// NormalizeQuery 把查询词归一化为小写并去掉首尾空白，用于大小写不敏感的比较。
//
// 参数：
//   - s：原始查询词或待比较文本。
//
// 返回：小写且去掉首尾空白的结果。
func NormalizeQuery(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

// Snippet 从正文里截出命中词附近的一小段，供结果行展示。
// 换行与连续空白压成单个空格，两端按需补省略号。
//
// 参数：
//   - body：候选正文；
//   - query：已归一化的查询词，空串或未命中时返回空串。
//
// 返回：命中片段；未命中返回空串。
func Snippet(body, query string) string {
	if query == "" {
		return ""
	}
	runes := []rune(body)
	lower := []rune(NormalizeQuery(body))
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
