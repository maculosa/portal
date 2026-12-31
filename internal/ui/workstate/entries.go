// 文件：internal/ui/workstate/entries.go
// 功能：工作台列表的纯派生函数：今日三段列表、收件箱（待整理 / 已归档）、
//       笔记列表、下一条选中项、搜索过滤与年龄 / 逾期提示。
//       全部是纯函数（输入切片、输出新切片），不读写存储、不依赖界面。
// 作者：Portal
// 日期：2026-12-28

package workstate

import (
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"cc.banmao.portal/portal/internal/domain"
)

// 今日页的三个分段标识（同时用作段头行的 Key 后缀）。
const (
	SectionToday   = "today"   // 今天到期
	SectionOverdue = "overdue" // 已过期
	SectionSomeday = "someday" // 以后再说（未排期）
)

// 段头行的固定 Key：列表用 Key 而不是下标跟随条目，行增删不会让焦点错位。
const (
	KeyHeadToday   = "h:today"
	KeyHeadOverdue = "h:overdue"
	KeyHeadSomeday = "h:someday"
)

// TodayEntry 是今日页列表里的一行：段头（Header 为真）或一条工作项。
type TodayEntry struct {
	Header  bool            // 是否为分组头行（不可勾选、不可选中）
	Key     string          // 行标识：段头用固定 Key，工作项用条目 ID
	Section string          // 所属分段：SectionToday / SectionOverdue / SectionSomeday
	Title   string          // 段头标题（「今日」/「已过期」/「以后再说」）
	Count   int             // 段头计数
	Item    domain.WorkItem // 工作项行对应的条目
	Hint    string          // 行右侧提示：「逾期 N 天」/「记于 12-26」，空表示不显示
	Days    int             // 逾期 / 搁置天数（段头按钮与提示共用）
}

// TodayEntries 生成今日页的三段列表：今日 / 已过期 / 以后再说。
//
// 排序规则：今日段按 createdAt 升序、已完成的排在段末；已过期段按 dueOn 升序再
// createdAt 升序；以后再说段按 createdAt 降序（最新的冲动排前）。
// 计数为 0 的分段不渲染段头（不出现「已过期 0」）。
//
// 参数：
//   - items：全部工作项；
//   - date：要查看的日期（可能是前后的某一天）；
//   - today：真实今天，用于算逾期天数。
//
// 返回：按「今日 → 已过期 → 以后再说」排列的行序列。
func TodayEntries(items []domain.WorkItem, date, today string) []TodayEntry {
	var openToday, doneToday, overdue, someday []domain.WorkItem
	for _, it := range items {
		switch it.Status {
		case domain.ItemOpen:
			switch {
			case it.DueOn == date && date != "":
				openToday = append(openToday, it)
			case it.DueOn != "" && DateCmp(it.DueOn, date) < 0:
				overdue = append(overdue, it)
			case it.DueOn == "":
				someday = append(someday, it)
			}
		case domain.ItemDone:
			if date != "" && it.DueOn == date {
				doneToday = append(doneToday, it)
			}
		}
	}
	sortByCreatedAsc(openToday)
	sortByCreatedAsc(doneToday)
	sort.SliceStable(overdue, func(i, j int) bool {
		if overdue[i].DueOn != overdue[j].DueOn {
			return DateCmp(overdue[i].DueOn, overdue[j].DueOn) < 0
		}
		return lessByCreated(overdue[i], overdue[j])
	})
	sort.SliceStable(someday, func(i, j int) bool {
		return lessByCreated(someday[j], someday[i]) // 降序：新的排前
	})

	var out []TodayEntry
	if n := len(openToday) + len(doneToday); n > 0 {
		out = append(out, TodayEntry{Header: true, Key: KeyHeadToday, Section: SectionToday,
			Title: "今日", Count: n})
		for _, it := range append(openToday, doneToday...) {
			out = append(out, TodayEntry{Key: it.ID, Section: SectionToday, Item: it})
		}
	}
	if n := len(overdue); n > 0 {
		out = append(out, TodayEntry{Header: true, Key: KeyHeadOverdue, Section: SectionOverdue,
			Title: "已过期", Count: n})
		for _, it := range overdue {
			days := DaysBetween(it.DueOn, today)
			out = append(out, TodayEntry{Key: it.ID, Section: SectionOverdue, Item: it,
				Hint: "逾期 " + strconv.Itoa(max(days, 1)) + " 天", Days: days})
		}
	}
	if n := len(someday); n > 0 {
		out = append(out, TodayEntry{Header: true, Key: KeyHeadSomeday, Section: SectionSomeday,
			Title: "以后再说", Count: n})
		for _, it := range someday {
			out = append(out, TodayEntry{Key: it.ID, Section: SectionSomeday, Item: it,
				Hint: "记于 " + MonthDay(DateOf(it.CreatedAt))})
		}
	}
	return out
}

// sortByCreatedAsc 按创建时间升序排列，时间相同用 ID 兜底保证顺序稳定。
//
// 参数：
//   - items：待排序切片（原地排序）。
func sortByCreatedAsc(items []domain.WorkItem) {
	sort.SliceStable(items, func(i, j int) bool { return lessByCreated(items[i], items[j]) })
}

// lessByCreated 定义创建时间升序的比较，时间相同用 ID 兜底。
func lessByCreated(a, b domain.WorkItem) bool {
	if !a.CreatedAt.Equal(b.CreatedAt) {
		return a.CreatedAt.Before(b.CreatedAt)
	}
	return a.ID < b.ID
}

// InboxItems 返回收件箱列表：待整理按创建时间升序（最老的最上面），
// 已归档按归档时间降序（最近归档的在前）。
//
// 参数：
//   - items：全部工作项；
//   - archived：true 取已归档段，false 取待整理段。
//
// 返回：过滤排序后的工作项切片（新切片，可安全修改顺序）。
func InboxItems(items []domain.WorkItem, archived bool) []domain.WorkItem {
	var out []domain.WorkItem
	for _, it := range items {
		if archived && it.Status == domain.ItemArchived {
			out = append(out, it)
		} else if !archived && it.Status == domain.ItemInbox {
			out = append(out, it)
		}
	}
	if archived {
		sort.SliceStable(out, func(i, j int) bool {
			if !out[i].ArchivedAt.Equal(out[j].ArchivedAt) {
				return out[i].ArchivedAt.After(out[j].ArchivedAt)
			}
			return out[i].ID < out[j].ID
		})
		return out
	}
	sortByCreatedAsc(out)
	return out
}

// FilterItems 按查询词过滤工作项：忽略大小写匹配标题与备注。
//
// 参数：
//   - items：待过滤的工作项；
//   - query：查询词，空串表示不过滤。
//
// 返回：命中的工作项（保持输入顺序）。
func FilterItems(items []domain.WorkItem, query string) []domain.WorkItem {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return items
	}
	out := make([]domain.WorkItem, 0, len(items))
	for _, it := range items {
		if strings.Contains(strings.ToLower(it.Title), q) ||
			strings.Contains(strings.ToLower(it.Body), q) {
			out = append(out, it)
		}
	}
	return out
}

// NextInboxID 返回处理掉当前条目后应该选中的下一条：优先取列表里的下一条，
// 已是最后一条时退回上一条，列表空了返回空串。
//
// 参数：
//   - items：当前待整理列表（顺序即列表顺序）；
//   - current：即将离开收件箱的条目 ID。
//
// 返回：下一条的 ID；没有可选条目时返回空串。
func NextInboxID(items []domain.WorkItem, current string) string {
	idx := -1
	for i, it := range items {
		if it.ID == current {
			idx = i
			break
		}
	}
	if idx < 0 {
		if len(items) > 0 {
			return items[0].ID
		}
		return ""
	}
	if idx+1 < len(items) {
		if items[idx+1].ID != current {
			return items[idx+1].ID
		}
	}
	if idx-1 >= 0 {
		return items[idx-1].ID
	}
	if idx+1 < len(items) {
		return items[idx+1].ID
	}
	return ""
}

// NoteTitle 返回笔记列表与编辑器标题栏用的显示名：标题为空时回落到正文首个可读行
// （剥掉 Markdown 结构记号、跳过围栏与表格分隔行），正文也为空时给出占位名。
//
// 参数：
//   - n：笔记。
//
// 返回：非空的显示标题。
func NoteTitle(n domain.Note) string {
	if t := strings.TrimSpace(n.Title); t != "" {
		return firstLine(t)
	}
	if line := firstMarkdownLine(n.Body); line != "" {
		if r := []rune(line); len(r) > 40 {
			return string(r[:40])
		}
		return line
	}
	return "未命名笔记"
}

// firstLine 取文本的第一段非空行。
func firstLine(s string) string {
	for _, line := range strings.Split(s, "\n") {
		if t := strings.TrimSpace(line); t != "" {
			return t
		}
	}
	return ""
}

// firstMarkdownLine 取 Markdown 正文的首个可读行：跳过围栏、表格分隔行与纯装饰行，
// 剥掉引用、标题、列表与任务复选框等结构记号；整篇只有结构记号时返回空串。
func firstMarkdownLine(body string) string {
	inFence := false
	for _, raw := range strings.Split(body, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if isFenceLine(line) {
			inFence = !inFence
			continue
		}
		if inFence || isRuleLine(line) || isTableDivider(line) {
			continue
		}
		if text := stripMarkdownMarks(line); hasReadable(text) {
			return text
		}
	}
	return ""
}

// hasReadable 报告一段文字里是否至少有一个字母、数字或汉字（排除只剩标点的装饰行）。
func hasReadable(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

// isFenceLine 报告一行是否是代码围栏（``` 或 ~~~ 开头）。
func isFenceLine(line string) bool {
	if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
		return true
	}
	// 允许列表里的缩进围栏（如 "- ```go"）；去掉列表标记后再看。
	return strings.HasPrefix(stripListMark(stripQuoteMark(line)), "```") ||
		strings.HasPrefix(stripListMark(stripQuoteMark(line)), "~~~")
}

// isRuleLine 报告一行是否是水平分隔线（---、***、___ 重复 3 次以上，允许空格）。
func isRuleLine(line string) bool {
	s := strings.TrimSpace(line)
	if len(s) < 3 {
		return false
	}
	var mark byte
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case ' ', '\t':
			continue
		case '-', '*', '_':
			if mark == 0 {
				mark = s[i]
			} else if s[i] != mark {
				return false
			}
		default:
			return false
		}
	}
	return mark != 0
}

// isTableDivider 报告一行是否是 Markdown 表格的分隔行（|---|---| 或 |:---:|）。
func isTableDivider(line string) bool {
	if !strings.Contains(line, "-") || !strings.Contains(line, "|") {
		return false
	}
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '|', '-', ':', ' ', '\t':
		default:
			return false
		}
	}
	return true
}

// stripMarkdownMarks 剥掉行首的引用、标题、列表、任务复选框与强调记号，返回剩余文本。
func stripMarkdownMarks(line string) string {
	s := strings.TrimSpace(line)
	for changed := true; changed; {
		changed = false
		quote := stripQuoteMark(s)
		if quote != s {
			s, changed = quote, true
		}
		list := stripListMark(s)
		if list != s {
			s, changed = list, true
		}
	}
	// 剥掉标题、强调与表格竖线的剩余记号。
	if s = stripHeadingMarks(s); s != "" {
		s = stripEmphasisMarks(s)
		s = stripTablePipes(s)
	}
	return strings.TrimSpace(s)
}

// stripTablePipes 把表格行的竖线换成空格并压掉多余空白（「| a | b |」→「a b」）。
func stripTablePipes(s string) string {
	if !strings.Contains(s, "|") {
		return s
	}
	return strings.Join(strings.Fields(strings.ReplaceAll(s, "|", " ")), " ")
}

// stripQuoteMark 剥掉行首一层或多层引用记号（>）。
func stripQuoteMark(line string) string {
	s := strings.TrimSpace(line)
	for strings.HasPrefix(s, ">") {
		s = strings.TrimSpace(stripSpaces(s[1:]))
	}
	return s
}

// stripSpaces 去掉开头空白。
func stripSpaces(s string) string { return strings.TrimLeft(s, " \t") }

// stripListMark 剥掉行首一层列表标记（-、*、+、1.、1)）与任务复选框（[ ] / [x]）。
func stripListMark(line string) string {
	s := line
	switch {
	case strings.HasPrefix(s, "- "), strings.HasPrefix(s, "* "), strings.HasPrefix(s, "+ "):
		s = strings.TrimSpace(s[2:])
	case strings.HasPrefix(s, "-"), strings.HasPrefix(s, "*"), strings.HasPrefix(s, "+"):
		if len(s) == 1 {
			return s
		}
		// 无序标记必须紧跟空白；否则可能是强调文本（*斜体*）或分隔线。
		if s[1] != ' ' && s[1] != '\t' {
			return line
		}
	}
	// 有序列表：数字后跟 . 或 ) 再接空白。
	if digits := leadingDigits(s); digits > 0 && digits < len(s) {
		if (s[digits] == '.' || s[digits] == ')') && (digits+1 >= len(s) || s[digits+1] == ' ') {
			s = strings.TrimSpace(s[digits+1:])
		}
	}
	// 任务列表复选框：[ ]、[x]、[X]。
	if len(s) >= 3 && s[0] == '[' && s[2] == ']' && (s[1] == ' ' || s[1] == 'x' || s[1] == 'X') {
		s = strings.TrimSpace(s[3:])
	}
	return s
}

// leadingDigits 返回行首连续数字的个数。
func leadingDigits(s string) int {
	n := 0
	for n < len(s) && s[n] >= '0' && s[n] <= '9' {
		n++
	}
	return n
}

// stripHeadingMarks 剥掉行首的 ATX 标题记号（#）与集合式的强调记号。
func stripHeadingMarks(line string) string {
	s := line
	if strings.HasPrefix(s, "#") {
		n := 0
		for n < len(s) && s[n] == '#' {
			n++
		}
		if n <= 6 {
			rest := s[n:]
			if rest == "" || rest[0] == ' ' || rest[0] == '\t' {
				s = strings.TrimSpace(rest)
			}
		}
	}
	return s
}

// stripEmphasisMarks 剥掉两端的 * / _ 强调记号（成对的先解，露出的正文不变）。
func stripEmphasisMarks(s string) string {
	for _, mark := range []string{"**", "__", "*", "_"} {
		if len(s) > 2*len(mark) && strings.HasPrefix(s, mark) && strings.HasSuffix(s, mark) {
			s = strings.TrimSpace(s[len(mark) : len(s)-len(mark)])
		}
	}
	for strings.HasPrefix(s, "**") || strings.HasPrefix(s, "__") {
		s = strings.TrimSpace(s[2:])
	}
	for strings.HasPrefix(s, "*") || strings.HasPrefix(s, "_") {
		s = strings.TrimSpace(s[1:])
	}
	return s
}

// NoteEntries 返回笔记列表：按 updatedAt 降序（零值排最后），可按查询词过滤。
//
// 参数：
//   - notes：全部笔记；
//   - query：查询词，匹配标题与正文，空串表示不过滤。
//
// 返回：排序过滤后的笔记切片（新切片）。
func NoteEntries(notes []domain.Note, query string) []domain.Note {
	q := strings.ToLower(strings.TrimSpace(query))
	out := make([]domain.Note, 0, len(notes))
	for _, n := range notes {
		if q != "" &&
			!strings.Contains(strings.ToLower(n.Title), q) &&
			!strings.Contains(strings.ToLower(n.Body), q) {
			continue
		}
		out = append(out, n)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		switch {
		case a.UpdatedAt.IsZero() && b.UpdatedAt.IsZero():
		case a.UpdatedAt.IsZero():
			return false
		case b.UpdatedAt.IsZero():
			return true
		case !a.UpdatedAt.Equal(b.UpdatedAt):
			return a.UpdatedAt.After(b.UpdatedAt)
		}
		return a.ID < b.ID
	})
	return out
}

// AgedDays 返回一条收件箱条目已被搁置的天数（按本地日历日计算）。
//
// 参数：
//   - createdAt：捕捉时间；
//   - today：今天的日期字符串。
//
// 返回：天数；无法计算返回 0。
func AgedDays(createdAt time.Time, today string) int {
	if createdAt.IsZero() {
		return 0
	}
	return DaysBetween(DateOf(createdAt), today)
}

// ArchivedInWindow 统计最近 days 天内被归档的条目数（收件箱空态文案用）。
//
// 参数：
//   - items：全部工作项；
//   - today：今天；
//   - days：窗口天数（含今天）。
//
// 返回：归档条数。
func ArchivedInWindow(items []domain.WorkItem, today string, days int) int {
	from := ShiftDate(today, -(days - 1))
	n := 0
	for _, it := range items {
		if it.Status != domain.ItemArchived || it.ArchivedAt.IsZero() {
			continue
		}
		d := DateOf(it.ArchivedAt)
		if DateCmp(d, from) >= 0 && DateCmp(d, today) <= 0 {
			n++
		}
	}
	return n
}
