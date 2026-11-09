package platform

import (
	"strings"
	"testing"
)

// inlineDump 把行内片段还原成带标记的文本（如 **粗** 与 *斜*），便于断言。
func inlineDump(in []Inline) string {
	var b strings.Builder
	for _, s := range in {
		switch s.Kind {
		case InlineText:
			b.WriteString(s.Text)
		case InlineCode:
			b.WriteString("`" + s.Text + "`")
		case InlineEmphasis:
			b.WriteString("*" + s.Text + "*")
		case InlineStrong:
			b.WriteString("**" + s.Text + "**")
		case InlineLink:
			b.WriteString("[" + s.Text + "](" + s.URL + ")")
		}
	}
	return b.String()
}

// TestMarkdownHeadings 验证标题层级与「# 后必须有空格」。
func TestMarkdownHeadings(t *testing.T) {
	blocks := ParseMarkdown("# 一级\n## 二级\n###### 六级\n#没有空格\n####### 七级都不算")
	if len(blocks) != 4 {
		t.Fatalf("应解析出 4 个块，得到 %+v", blocks)
	}
	wantLevels := []int{1, 2, 6}
	for i, want := range wantLevels {
		if blocks[i].Kind != BlockHeading || blocks[i].Level != want {
			t.Errorf("第 %d 块应为 %d 级标题，得到 %+v", i, want, blocks[i])
		}
	}
	last := blocks[3]
	if last.Kind != BlockParagraph {
		t.Fatalf("无空格与 7 个 # 应按段落：%+v", last)
	}
	if got := inlineDump(last.Inlines); got != "#没有空格 ####### 七级都不算" {
		t.Errorf("段落文本为 %q", got)
	}
}

// TestMarkdownParagraphs 验证连续行合并为一段、空行分段。
func TestMarkdownParagraphs(t *testing.T) {
	blocks := ParseMarkdown("第一行\n第二行\n\n\n新段落\n- 列表项")
	if len(blocks) != 3 {
		t.Fatalf("应解析出 3 个块，得到 %+v", blocks)
	}
	if got := inlineDump(blocks[0].Inlines); got != "第一行 第二行" {
		t.Errorf("段落应合并连续行，得到 %q", got)
	}
	if got := inlineDump(blocks[1].Inlines); got != "新段落" {
		t.Errorf("空行应分段，得到 %q", got)
	}
	if blocks[2].Kind != BlockListItem || blocks[2].Marker != "•" {
		t.Errorf("列表应独立成块：%+v", blocks[2])
	}
}

// TestMarkdownLists 验证无序/有序列表、缩进续行、嵌套平铺与任务列表文本。
func TestMarkdownLists(t *testing.T) {
	blocks := ParseMarkdown("- 苹果\n* 香蕉\n+ 梨\n1. 第一\n12) 第十二\n- 续行首项\n    接上\n  - 嵌套项\n- [ ] 待办")
	wantMarkers := []string{"•", "•", "•", "1.", "12)", "•", "•", "•"}
	if len(blocks) != len(wantMarkers) {
		t.Fatalf("应解析出 %d 个列表项，得到 %+v", len(wantMarkers), blocks)
	}
	for i, want := range wantMarkers {
		if blocks[i].Kind != BlockListItem || blocks[i].Marker != want {
			t.Errorf("第 %d 项标记应为 %q，得到 %+v", i, want, blocks[i])
		}
	}
	if got := inlineDump(blocks[5].Inlines); got != "续行首项 接上" {
		t.Errorf("缩进续行应并入同一项，得到 %q", got)
	}
	if got := inlineDump(blocks[6].Inlines); got != "嵌套项" {
		t.Errorf("嵌套列表应平铺为同级项，得到 %q", got)
	}
	if got := inlineDump(blocks[7].Inlines); got != "[ ] 待办" {
		t.Errorf("任务列表按普通列表项文本，得到 %q", got)
	}
}

// TestMarkdownQuote 验证引用合并连续行并在内部解析行内样式。
func TestMarkdownQuote(t *testing.T) {
	blocks := ParseMarkdown("> 引用一\n> 引用**二**\n\n> 另一段引用")
	if len(blocks) != 2 {
		t.Fatalf("应解析出 2 个引用块，得到 %+v", blocks)
	}
	if blocks[0].Kind != BlockQuote || blocks[1].Kind != BlockQuote {
		t.Fatalf("块类型异常：%+v", blocks)
	}
	if got := inlineDump(blocks[0].Inlines); got != "引用一 引用**二**" {
		t.Errorf("连续引用行应合并，得到 %q", got)
	}
}

// TestMarkdownCode 验证围栏代码块：内容原样（含制表符与空行）、未闭合到末尾、~~~ 围栏。
func TestMarkdownCode(t *testing.T) {
	src := "```go\nfunc main() {}\n```\n\n~~~\n原样\t保留\n\n空行也在\n~~~\n\n```\n未闭合"
	blocks := ParseMarkdown(src)
	if len(blocks) != 3 {
		t.Fatalf("应解析出 3 个代码块，得到 %+v", blocks)
	}
	for _, b := range blocks {
		if b.Kind != BlockCode {
			t.Fatalf("块类型应为代码块：%+v", b)
		}
	}
	if blocks[0].Text != "func main() {}" {
		t.Errorf("首个代码块为 %q", blocks[0].Text)
	}
	if blocks[1].Text != "原样\t保留\n\n空行也在" {
		t.Errorf("代码块内容应原样保留（含制表符与空行），得到 %q", blocks[1].Text)
	}
	if blocks[2].Text != "未闭合" {
		t.Errorf("未闭合围栏应直到末尾，得到 %q", blocks[2].Text)
	}
}

// TestMarkdownRules 验证分隔线。
func TestMarkdownRules(t *testing.T) {
	blocks := ParseMarkdown("---\n\n***\n\n___\n\n- - -\n\n--")
	var rules int
	for _, b := range blocks {
		if b.Kind == BlockRule {
			rules++
		}
	}
	if rules != 4 {
		t.Fatalf("应有 4 条分隔线（-- 不算），得到 %+v", blocks)
	}
	if last := blocks[len(blocks)-1]; last.Kind != BlockParagraph || inlineDump(last.Inlines) != "--" {
		t.Errorf("两个 - 应保持为段落文本：%+v", last)
	}
}

// TestMarkdownInlines 验证行内样式与降级规则。
func TestMarkdownInlines(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{"粗体", "**粗**", "**粗**"},
		{"斜体星号", "*斜*", "*斜*"},
		{"斜体下划线", "_斜_", "*斜*"},
		{"snake_case 不误伤", "some_snake_case_name 与 _强调_", "some_snake_case_name 与 *强调*"},
		{"行内代码", "`a * b`", "`a * b`"},
		{"链接", "见 [文档](https://example.com/x)", "见 [文档](https://example.com/x)"},
		{"mailto 链接", "[写信](mailto:a@b.com)", "[写信](mailto:a@b.com)"},
		{"非允许协议按文本", "[x](ftp://a/b)", "x"},
		{"图片按替代文字", "![图示](https://a/b.png)", "图示"},
		{"未闭合的标记按文本", "未闭合 **粗 与 `代码", "未闭合 **粗 与 `代码"},
		{"混合", "**粗** 与 *斜* 与 `码` 与 [链](https://a.b)", "**粗** 与 *斜* 与 `码` 与 [链](https://a.b)"},
	}
	for _, tc := range cases {
		blocks := ParseMarkdown(tc.src)
		if len(blocks) != 1 {
			t.Fatalf("%s：应解析出 1 个块，得到 %+v", tc.name, blocks)
		}
		if got := inlineDump(blocks[0].Inlines); got != tc.want {
			t.Errorf("%s：得到 %q，期望 %q", tc.name, got, tc.want)
		}
	}
}

// TestMarkdownEmpty 验证空输入与纯空白输入。
func TestMarkdownEmpty(t *testing.T) {
	for _, src := range []string{"", "   ", "\n\n", "\r\n\t \n"} {
		if blocks := ParseMarkdown(src); len(blocks) != 0 {
			t.Errorf("输入 %q 应解析出空列表，得到 %+v", src, blocks)
		}
	}
}

// cellDump 把一行单元格还原成以 " | " 连接的文本，便于断言。
func cellDump(cells []TableCell) string {
	parts := make([]string, 0, len(cells))
	for _, cell := range cells {
		parts = append(parts, inlineDump(cell))
	}
	return strings.Join(parts, " | ")
}

// TestMarkdownTableParses 验证表格解析：表头、对齐分隔行、数据行与单元格内的行内片段。
func TestMarkdownTableParses(t *testing.T) {
	blocks := ParseMarkdown("| 命令 | 说明 |\n|:--- | ---:|\n| `pnpm release` | 发布到 npm |\n| **粗体** | 带 *斜体* |")
	if len(blocks) != 1 || blocks[0].Kind != BlockTable {
		t.Fatalf("应解析出 1 张表格，得到 %+v", blocks)
	}
	tab := blocks[0]
	if got := cellDump(tab.Header); got != "命令 | 说明" {
		t.Errorf("表头为 %q", got)
	}
	if len(tab.Rows) != 2 {
		t.Fatalf("应有 2 行数据，得到 %d", len(tab.Rows))
	}
	if got := cellDump(tab.Rows[0]); got != "`pnpm release` | 发布到 npm" {
		t.Errorf("第一行为 %q", got)
	}
	if got := cellDump(tab.Rows[1]); got != "**粗体** | 带 *斜体*" {
		t.Errorf("第二行为 %q", got)
	}
}

// TestMarkdownTableColumnAlign 验证列数按表头对齐：缺失列补空、多余列丢弃。
func TestMarkdownTableColumnAlign(t *testing.T) {
	blocks := ParseMarkdown("| a | b | c |\n| --- | --- | --- |\n| 1 ||\n| 1 | 2 | 3 | 4 |")
	if len(blocks) != 1 || blocks[0].Kind != BlockTable {
		t.Fatalf("应解析出 1 张表格，得到 %+v", blocks)
	}
	tab := blocks[0]
	if len(tab.Rows) != 2 {
		t.Fatalf("应有 2 行数据，得到 %+v", tab.Rows)
	}
	if got := cellDump(tab.Rows[0]); got != "1 |  | " {
		t.Errorf("缺失列应补空：%q", got)
	}
	if got := cellDump(tab.Rows[1]); got != "1 | 2 | 3" {
		t.Errorf("多余列应丢弃：%q", got)
	}
}

// TestMarkdownTableNotTable 验证没有分隔行的竖线文本仍按段落处理。
func TestMarkdownTableNotTable(t *testing.T) {
	blocks := ParseMarkdown("a | b\nc | d")
	if len(blocks) != 1 || blocks[0].Kind != BlockParagraph {
		t.Fatalf("应按段落处理：%+v", blocks)
	}
	if got := inlineDump(blocks[0].Inlines); got != "a | b c | d" {
		t.Errorf("段落文本为 %q", got)
	}
}

// TestMarkdownTableEndsAtBlank 验证空行结束表格，后续内容按段落解析。
func TestMarkdownTableEndsAtBlank(t *testing.T) {
	blocks := ParseMarkdown("| a |\n| --- |\n| 1 |\n\n后续段落")
	if len(blocks) != 2 || blocks[0].Kind != BlockTable || blocks[1].Kind != BlockParagraph {
		t.Fatalf("空行应结束表格：%+v", blocks)
	}
	if got := cellDump(blocks[0].Rows[0]); got != "1" {
		t.Errorf("数据行为 %q", got)
	}
}
