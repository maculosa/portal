package platform

import "strings"

// BlockKind 是块的类型。
type BlockKind uint8

// 块类型。
const (
	BlockParagraph BlockKind = iota // 段落
	BlockHeading                    // 标题
	BlockListItem                   // 列表项（一项一块，便于按行懒渲染）
	BlockQuote                      // 引用
	BlockCode                       // 围栏代码块
	BlockRule                       // 分隔线
	BlockTable                      // 表格（表头 + 数据行）
)

// InlineKind 是行内片段的类型。
type InlineKind uint8

// 行内片段类型。
const (
	InlineText     InlineKind = iota // 普通文本
	InlineCode                       // 行内代码
	InlineEmphasis                   // 斜体
	InlineStrong                     // 粗体
	InlineLink                       // 链接，URL 仅 http/https/mailto
)

// Inline 是行内的一个片段。
type Inline struct {
	// Kind 是片段类型。
	Kind InlineKind
	// Text 是文本；链接为链接文字，图片为替代文字。
	Text string
	// URL 是链接地址，仅 InlineLink 使用。
	URL string
}

// TableCell 是表格里的一个单元格：一段行内片段（至少含一个片段，空单元格是空文本）。
type TableCell []Inline

// Block 是解析出的一个块。
type Block struct {
	// Kind 是块类型。
	Kind BlockKind
	// Level 是标题层级 1-6，仅 BlockHeading 使用。
	Level int
	// Inlines 是段落、标题、列表项与引用的行内片段。
	Inlines []Inline
	// Text 是代码块原文（含内部空行与制表符），仅 BlockCode 使用。
	Text string
	// Marker 是列表项的渲染标记：无序为 "•"，有序为原文序号如 "3."。
	Marker string
	// Header 是表格的表头各列（每列一格），仅 BlockTable 使用。
	Header []TableCell
	// Rows 是表格的数据行（行 × 列），仅 BlockTable 使用；列数已按表头对齐。
	Rows [][]TableCell
}

// ParseMarkdown 把 Markdown 文本解析为块列表。
// 解析是有意的简化子集（见设计文档）：标题、段落、列表、引用、围栏代码块、分隔线与表格，
// 行内支持粗体、斜体、行内代码与链接；HTML、任务列表、嵌套强调都按文本处理。
// 空输入返回 nil。
func ParseMarkdown(src string) []Block {
	lines := strings.Split(normalizeNewlines(src), "\n")
	var out []Block
	for i := 0; i < len(lines); {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		switch {
		case trimmed == "":
			i++
		case isFence(trimmed):
			block, next := parseCode(lines, i)
			out, i = append(out, block), next
		case isRule(trimmed):
			out, i = append(out, Block{Kind: BlockRule}), i+1
		case isTableStart(lines, i):
			block, next := parseTable(lines, i)
			out, i = append(out, block), next
		case isHeading(trimmed):
			level, text := parseHeading(trimmed)
			out, i = append(out, Block{Kind: BlockHeading, Level: level, Inlines: parseInlines(text)}), i+1
		case isQuote(trimmed):
			block, next := parseQuote(lines, i)
			out, i = append(out, block), next
		case isListItem(line):
			block, next := parseListItem(lines, i)
			out, i = append(out, block), next
		default:
			block, next := parseParagraph(lines, i)
			out, i = append(out, block), next
		}
	}
	return out
}

// normalizeNewlines 统一换行为 \n（不展开制表符，代码块内容保持原样）。
func normalizeNewlines(src string) string {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	return strings.ReplaceAll(src, "\r", "\n")
}

// isFence 报告行是否是代码围栏（``` 或 ~~~）。
func isFence(trimmed string) bool {
	if len(trimmed) < 3 {
		return false
	}
	c := trimmed[0]
	if c != '`' && c != '~' {
		return false
	}
	for i := 0; i < len(trimmed) && trimmed[i] == c; i++ {
		if i >= 2 {
			return true
		}
	}
	return false
}

// fenceChar 返回围栏所用的字符，非围栏返回 0。
func fenceChar(trimmed string) byte {
	if isFence(trimmed) {
		return trimmed[0]
	}
	return 0
}

// parseCode 收集围栏代码块的内容；未闭合时一直到文本末尾。
// 返回块与下一行的下标。
func parseCode(lines []string, start int) (Block, int) {
	c := fenceChar(strings.TrimSpace(lines[start]))
	var body []string
	i := start + 1
	for ; i < len(lines); i++ {
		if fenceChar(strings.TrimSpace(lines[i])) == c {
			i++
			break
		}
		body = append(body, lines[i])
	}
	return Block{Kind: BlockCode, Text: strings.Join(body, "\n")}, i
}

// isRule 报告行是否是分隔线（三个及以上的 - * _，且整行只有这一种字符与空白）。
func isRule(trimmed string) bool {
	if len(trimmed) < 3 {
		return false
	}
	c := trimmed[0]
	if c != '-' && c != '*' && c != '_' {
		return false
	}
	n := 0
	for i := 0; i < len(trimmed); i++ {
		switch trimmed[i] {
		case c:
			n++
		case ' ', '\t':
		default:
			return false
		}
	}
	return n >= 3
}

// isTableRow 报告行是否像一个表格行（含 |），用于收集连续的数据行。
func isTableRow(line string) bool {
	return strings.Contains(strings.TrimSpace(line), "|")
}

// isTableDelimiter 报告行是否是表格的分隔行：只由 -、:、| 与空白组成，
// 至少含一个 - 与一个 |（纯 --- 是分隔线，不算）。
func isTableDelimiter(trimmed string) bool {
	if !strings.Contains(trimmed, "|") {
		return false
	}
	dashes := 0
	for i := 0; i < len(trimmed); i++ {
		switch trimmed[i] {
		case '-':
			dashes++
		case '|', ':', ' ', '\t':
		default:
			return false
		}
	}
	return dashes > 0
}

// isTableStart 报告从 i 行起是否是一张表格：本行含 | 且下一行是分隔行。
func isTableStart(lines []string, i int) bool {
	if i+1 >= len(lines) || !isTableRow(lines[i]) {
		return false
	}
	return isTableDelimiter(strings.TrimSpace(lines[i+1]))
}

// parseTable 解析一张表格：表头行、分隔行与随后的数据行；
// 数据行的列数按表头对齐（多余丢弃、缺失补空）。返回块与下一行的下标。
func parseTable(lines []string, start int) (Block, int) {
	header := splitTableRow(lines[start])
	i := start + 2 // 表头与分隔行各占一行
	var rows [][]TableCell
	for ; i < len(lines); i++ {
		if !isTableRow(lines[i]) {
			break
		}
		row := splitTableRow(lines[i])
		for len(row) < len(header) {
			row = append(row, TableCell{Inline{Kind: InlineText}})
		}
		if len(row) > len(header) {
			row = row[:len(header)]
		}
		rows = append(rows, row)
	}
	return Block{Kind: BlockTable, Header: header, Rows: rows}, i
}

// splitTableRow 按 | 切分表格行并解析每格的行内片段；首尾的 | 只作边界，不产生空单元格。
func splitTableRow(line string) []TableCell {
	trimmed := strings.TrimSpace(line)
	trimmed = strings.TrimPrefix(trimmed, "|")
	trimmed = strings.TrimSuffix(trimmed, "|")
	parts := strings.Split(trimmed, "|")
	out := make([]TableCell, 0, len(parts))
	for _, part := range parts {
		cell := TableCell(parseInlines(strings.TrimSpace(part)))
		if len(cell) == 0 {
			cell = TableCell{Inline{Kind: InlineText}} // 空单元格：空文本，保证至少一个片段
		}
		out = append(out, cell)
	}
	return out
}

// isHeading 报告行是否是标题（# 后必须有空格）。
func isHeading(trimmed string) bool {
	level, _ := parseHeading(trimmed)
	return level > 0
}

// parseHeading 解析标题，返回层级与文字；不是标题时 level 为 0。
func parseHeading(trimmed string) (int, string) {
	n := 0
	for n < len(trimmed) && trimmed[n] == '#' {
		n++
	}
	if n == 0 || n > 6 {
		return 0, ""
	}
	rest := trimmed[n:]
	if rest == "" || (rest[0] != ' ' && rest[0] != '\t') {
		return 0, "" // 「#标题」这种没有空格的写法按段落
	}
	return n, strings.TrimSpace(rest)
}

// isQuote 报告行是否是引用。
func isQuote(trimmed string) bool {
	return strings.HasPrefix(trimmed, ">")
}

// parseQuote 合并连续的引用行为一个块，内部按行内解析。
func parseQuote(lines []string, start int) (Block, int) {
	var parts []string
	i := start
	for ; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if !isQuote(trimmed) {
			break
		}
		parts = append(parts, strings.TrimSpace(strings.TrimPrefix(trimmed, ">")))
	}
	return Block{Kind: BlockQuote, Inlines: parseInlines(strings.Join(parts, " "))}, i
}

// listMarker 解析行首的列表标记，返回标记文案与是否命中。
// 无序支持 - * +；有序支持 1. 与 1)（保留原文序号，不重新编号）。
func listMarker(line string) (string, bool) {
	trimmed := strings.TrimLeft(line, " \t") // 缩进的嵌套列表平铺为同级项
	if trimmed == "" {
		return "", false
	}
	if c := trimmed[0]; c == '-' || c == '*' || c == '+' {
		if len(trimmed) == 1 || trimmed[1] == ' ' || trimmed[1] == '\t' {
			return "•", true
		}
		return "", false
	}
	n := 0
	for n < len(trimmed) && trimmed[n] >= '0' && trimmed[n] <= '9' {
		n++
	}
	if n == 0 || n >= len(trimmed) {
		return "", false
	}
	if c := trimmed[n]; c != '.' && c != ')' {
		return "", false
	}
	if rest := trimmed[n+1:]; rest != "" && rest[0] != ' ' && rest[0] != '\t' {
		return "", false
	}
	return trimmed[:n+1], true
}

// isListItem 报告行是否是列表项。
func isListItem(line string) bool {
	_, ok := listMarker(line)
	return ok
}

// isBlockStart 报告第 i 行是否开启一个新块（用于结束段落与列表项的续行收集）。
func isBlockStart(lines []string, i int) bool {
	trimmed := strings.TrimSpace(lines[i])
	return trimmed == "" || isFence(trimmed) || isRule(trimmed) || isHeading(trimmed) ||
		isQuote(trimmed) || isListItem(lines[i]) || isTableStart(lines, i)
}

// parseListItem 解析一个列表项：缩进的续行并入同一项，嵌套列表平铺为同级项。
func parseListItem(lines []string, start int) (Block, int) {
	marker, _ := listMarker(lines[start])
	text := strings.TrimSpace(strings.TrimLeft(lines[start], " \t"))
	text = strings.TrimSpace(text[len(markerToken(text)):]) // 去掉行首标记本身
	i := start + 1
	for ; i < len(lines); i++ {
		line := lines[i]
		if isBlockStart(lines, i) || !isIndented(line) {
			break // 空行、新块或未缩进的行都结束本项
		}
		text += " " + strings.TrimSpace(line)
	}
	return Block{Kind: BlockListItem, Marker: marker, Inlines: parseInlines(text)}, i
}

// markerToken 返回行首列表标记的原文长度（不含后续空格），用于切掉标记。
func markerToken(text string) string {
	if marker, ok := listMarker(text); ok && marker == "•" {
		return text[:1]
	}
	n := 0
	for n < len(text) && ((text[n] >= '0' && text[n] <= '9') || text[n] == '.' || text[n] == ')') {
		n++
	}
	return text[:n]
}

// isIndented 报告行是否以空格或制表符开头。
func isIndented(line string) bool {
	return len(line) > 0 && (line[0] == ' ' || line[0] == '\t')
}

// parseParagraph 合并连续的非空行为一个段落。
func parseParagraph(lines []string, start int) (Block, int) {
	var parts []string
	i := start
	for ; i < len(lines); i++ {
		if i > start && isBlockStart(lines, i) {
			break
		}
		parts = append(parts, strings.TrimSpace(lines[i]))
	}
	return Block{Kind: BlockParagraph, Inlines: parseInlines(strings.Join(parts, " "))}, i
}

// parseInlines 解析行内片段：粗体、斜体、行内代码与链接。
// 不支持嵌套强调；未闭合的标记按普通文本；图片按替代文字呈现。
func parseInlines(text string) []Inline {
	var out []Inline
	var plain strings.Builder
	flush := func() {
		if plain.Len() > 0 {
			out = append(out, Inline{Kind: InlineText, Text: plain.String()})
			plain.Reset()
		}
	}
	add := func(kind InlineKind, s, url string) {
		flush()
		out = append(out, Inline{Kind: kind, Text: s, URL: url})
	}
	for i := 0; i < len(text); {
		switch {
		case text[i] == '`':
			if end := strings.IndexByte(text[i+1:], '`'); end > 0 {
				add(InlineCode, text[i+1:i+1+end], "")
				i += end + 2
				continue
			}
		case strings.HasPrefix(text[i:], "**"):
			if end := strings.Index(text[i+2:], "**"); end > 0 {
				add(InlineStrong, text[i+2:i+2+end], "")
				i += end + 4
				continue
			}
		case text[i] == '*':
			if end := strings.IndexByte(text[i+1:], '*'); end > 0 {
				add(InlineEmphasis, text[i+1:i+1+end], "")
				i += end + 2
				continue
			}
		case text[i] == '_':
			// 下划线只在词首才算强调，避免把 snake_case 拆坏
			if i+1 < len(text) && (i == 0 || !isWordByte(text[i-1])) {
				if end := strings.IndexByte(text[i+1:], '_'); end > 0 {
					add(InlineEmphasis, text[i+1:i+1+end], "")
					i += end + 2
					continue
				}
			}
		case text[i] == '!':
			if _, label, _, n, ok := parseLink(text[i+1:]); ok {
				add(InlineText, label, "") // 图片按替代文字呈现
				i += n + 1
				continue
			}
		case text[i] == '[':
			if _, label, url, n, ok := parseLink(text[i:]); ok {
				if isAllowedURL(url) {
					add(InlineLink, label, url)
				} else {
					add(InlineText, label, "") // 非 http/https/mailto 按普通文本
				}
				i += n
				continue
			}
		}
		plain.WriteByte(text[i])
		i++
	}
	flush()
	return out
}

// parseLink 解析 s 开头的 [文字](地址)，返回文字、地址与消费的字节数。
func parseLink(s string) (raw, label, url string, n int, ok bool) {
	if len(s) == 0 || s[0] != '[' {
		return "", "", "", 0, false
	}
	close := strings.IndexByte(s, ']')
	if close <= 0 || close+1 >= len(s) || s[close+1] != '(' {
		return "", "", "", 0, false
	}
	rest := s[close+2:]
	end := strings.IndexByte(rest, ')')
	if end < 0 {
		return "", "", "", 0, false
	}
	return s[:close+2+end+1], s[1:close], rest[:end], close + 2 + end + 1, true
}

// isAllowedURL 报告链接地址是否是受支持的协议（http/https/mailto）。
func isAllowedURL(url string) bool {
	lower := strings.ToLower(url)
	return strings.HasPrefix(lower, "http://") ||
		strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "mailto:")
}

// isWordByte 报告字节是否是词字符（字母、数字或下划线），用于下划线的词首判断。
func isWordByte(b byte) bool {
	return b == '_' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}
