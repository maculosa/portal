// 文件：internal/ui/workstate/workstate_test.go
// 功能：工作台纯派生逻辑测试：今日三段顺序与已完成行位置、收件箱排序与
//       下一条选中、笔记列表排序、搜索过滤、回顾统计、连续回顾天数、日期工具。
// 作者：Portal
// 日期：2026-12-28

package workstate

import (
	"testing"
	"time"

	"cc.banmao.portal/portal/internal/domain"
)

// at 构造某个本地时间的 time.Time。
func at(y int, m time.Month, d, hh, mm int) time.Time {
	return time.Date(y, m, d, hh, mm, 0, 0, time.Local)
}

// item 构造一条工作项：状态、到期日与创建时间都由参数给出。
func item(id, title, status, dueOn string, created time.Time) domain.WorkItem {
	return domain.WorkItem{ID: id, Title: title, Status: status, DueOn: dueOn, CreatedAt: created}
}

func TestDateCmp(t *testing.T) {
	if got := DateCmp("2026-12-28", "2026-12-29"); got != -1 {
		t.Errorf("应小于：%d", got)
	}
	if got := DateCmp("2026-12-28", "2026-12-28"); got != 0 {
		t.Errorf("应相等：%d", got)
	}
	if got := DateCmp("2027-01-01", "2026-12-31"); got != 1 {
		t.Errorf("跨年应大于：%d", got)
	}
	if got := DateCmp("", "2026-12-28"); got != -1 {
		t.Errorf("空日期应排最早：%d", got)
	}
}

func TestDateHelpers(t *testing.T) {
	if got := ShiftDate("2026-12-28", 1); got != "2026-12-29" {
		t.Errorf("顺延一天：%q", got)
	}
	if got := ShiftDate("2026-12-31", 1); got != "2027-01-01" {
		t.Errorf("跨年顺延：%q", got)
	}
	if got := ShiftDate("bad", 1); got != "" {
		t.Errorf("非法日期应返回空串：%q", got)
	}
	if got := DaysBetween("2026-12-26", "2026-12-28"); got != 2 {
		t.Errorf("相差天数应为 2：%d", got)
	}
	if got := WeekdayCN("2026-12-28"); got == "" {
		t.Error("应给出星期名")
	}
	label := DateLabel("2026-12-28")
	if label == "" || label[0] == '0' {
		t.Errorf("中文日期标题不应以 0 开头：%q", label)
	}
	if got := MonthDay("2026-12-28"); got != "12-28" {
		t.Errorf("月日格式：%q", got)
	}
	from, to, ok := WeekRange("2026-12-28")
	if !ok || DateCmp(from, to) > 0 {
		t.Fatalf("本周区间不对：%q %q %v", from, to, ok)
	}
	if DaysBetween(from, to) != 6 {
		t.Errorf("本周应覆盖 7 天：%q – %q", from, to)
	}
	if DateCmp(from, "2026-12-28") > 0 || DateCmp(to, "2026-12-28") < 0 {
		t.Errorf("本周应包含基准日期：%q – %q", from, to)
	}
	mFrom, mTo, ok := MonthRange("2026-12-28")
	if !ok || mFrom != "2026-12-01" || mTo != "2026-12-28" {
		t.Errorf("本月区间不对：%q – %q", mFrom, mTo)
	}
	if got := DaysInRange("2026-12-28", "2026-12-30"); len(got) != 3 {
		t.Errorf("区间天数应为 3：%v", got)
	}
	if got := DaysInRange("2026-12-30", "2026-12-28"); got != nil {
		t.Errorf("倒置区间应返回 nil：%v", got)
	}
}

func TestTodayEntriesSectionsAndOrder(t *testing.T) {
	today := "2026-12-28"
	items := []domain.WorkItem{
		item("a", "今天第一条", domain.ItemOpen, today, at(2026, 12, 27, 9, 0)),
		item("b", "今天第二条", domain.ItemOpen, today, at(2026, 12, 27, 10, 0)),
		{ID: "c", Title: "已完成的一条", Status: domain.ItemDone, DueOn: today,
			CreatedAt: at(2026, 12, 27, 8, 0), CompletedAt: at(2026, 12, 28, 9, 0)},
		item("d", "过期的", domain.ItemOpen, "2026-12-26", at(2026, 12, 20, 9, 0)),
		item("e", "以后再说新的", domain.ItemOpen, "", at(2026, 12, 27, 20, 0)),
		item("f", "以后再说旧的", domain.ItemOpen, "", at(2026, 12, 25, 9, 0)),
		item("g", "收件箱里的", domain.ItemInbox, "", at(2026, 12, 28, 8, 0)),
		item("h", "归档的", domain.ItemArchived, "", at(2026, 12, 1, 8, 0)),
	}
	entries := TodayEntries(items, today, today)
	var order []string
	for _, e := range entries {
		if e.Header {
			order = append(order, "H:"+e.Title)
		} else {
			order = append(order, e.Item.ID)
		}
	}
	want := []string{"H:今日", "a", "b", "c", "H:已过期", "d", "H:以后再说", "e", "f"}
	if len(order) != len(want) {
		t.Fatalf("行数不符：%v", order)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("第 %d 行应为 %q，得到 %q（全部：%v）", i, want[i], order[i], order)
		}
	}
	// 段头计数与提示。
	for _, e := range entries {
		if e.Header && e.Section == SectionToday && e.Count != 3 {
			t.Errorf("今日段计数应为 3（含已完成），得到 %d", e.Count)
		}
		if !e.Header && e.Item.ID == "d" && e.Hint != "逾期 2 天" {
			t.Errorf("已过期提示不对：%q", e.Hint)
		}
		if !e.Header && e.Item.ID == "e" && e.Hint != "记于 12-27" {
			t.Errorf("以后再说提示不对：%q", e.Hint)
		}
		if !e.Header && (e.Item.ID == "g" || e.Item.ID == "h") {
			t.Errorf("收件箱与归档条目不应出现在今日页：%s", e.Item.ID)
		}
	}
}

func TestTodayEntriesEmptySectionsOmitted(t *testing.T) {
	today := "2026-12-28"
	entries := TodayEntries([]domain.WorkItem{
		item("a", "只有一条今天", domain.ItemOpen, today, at(2026, 12, 28, 8, 0)),
	}, today, today)
	if len(entries) != 2 {
		t.Fatalf("只应有段头 + 一行：%+v", entries)
	}
	for _, e := range entries {
		if e.Header && e.Title != "今日" {
			t.Errorf("计数为 0 的分段不应渲染段头：%+v", e)
		}
	}
}

func TestTodayEntriesOtherDate(t *testing.T) {
	// 查看过去的某一天：只有 dueOn 等于那一天才知道归属；过期判断用今天的日期。
	yesterday := "2026-12-27"
	entries := TodayEntries([]domain.WorkItem{
		item("a", "昨天的", domain.ItemOpen, yesterday, at(2026, 12, 26, 8, 0)),
		item("b", "更早的", domain.ItemOpen, "2026-12-25", at(2026, 12, 20, 8, 0)),
	}, yesterday, "2026-12-28")
	if len(entries) == 0 {
		t.Fatal("应渲染段头与条目")
	}
	var seenA, seenB bool
	for _, e := range entries {
		if e.Header {
			continue
		}
		if e.Item.ID == "a" {
			seenA = true
		}
		if e.Item.ID == "b" {
			seenB = true
			if e.Hint != "逾期 3 天" {
				t.Errorf("逾期天数应按真实今天算：%q", e.Hint)
			}
		}
	}
	if !seenA || !seenB {
		t.Errorf("两条都应出现：a=%v b=%v", seenA, seenB)
	}
}

func TestInboxItemsOrder(t *testing.T) {
	items := []domain.WorkItem{
		item("old", "最早的", domain.ItemInbox, "", at(2026, 12, 20, 9, 0)),
		item("new", "最新的", domain.ItemInbox, "", at(2026, 12, 27, 9, 0)),
		{ID: "ar1", Title: "先归档的", Status: domain.ItemArchived, ArchivedAt: at(2026, 12, 26, 9, 0)},
		{ID: "ar2", Title: "后归档的", Status: domain.ItemArchived, ArchivedAt: at(2026, 12, 28, 9, 0)},
		item("open", "待做", domain.ItemOpen, "2026-12-28", at(2026, 12, 21, 9, 0)),
	}
	open := InboxItems(items, false)
	if len(open) != 2 || open[0].ID != "old" || open[1].ID != "new" {
		t.Errorf("待整理应按创建时间升序：%+v", ids(open))
	}
	archived := InboxItems(items, true)
	if len(archived) != 2 || archived[0].ID != "ar2" || archived[1].ID != "ar1" {
		t.Errorf("已归档应按归档时间降序：%+v", ids(archived))
	}
}

func ids(items []domain.WorkItem) []string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, it.ID)
	}
	return out
}

func TestNextInboxID(t *testing.T) {
	items := []domain.WorkItem{
		{ID: "a"}, {ID: "b"}, {ID: "c"},
	}
	if got := NextInboxID(items, "a"); got != "b" {
		t.Errorf("处理掉第一条应选第二条：%q", got)
	}
	if got := NextInboxID(items, "b"); got != "c" {
		t.Errorf("中间应选下一条：%q", got)
	}
	if got := NextInboxID(items, "c"); got != "b" {
		t.Errorf("最后一条应退回上一条：%q", got)
	}
	if got := NextInboxID(items[:1], "a"); got != "" {
		t.Errorf("只剩自己时应返回空串：%q", got)
	}
	if got := NextInboxID(nil, "a"); got != "" {
		t.Errorf("空列表应返回空串：%q", got)
	}
	if got := NextInboxID(items, "不存在的"); got != "a" {
		t.Errorf("未知当前项时应退回第一条：%q", got)
	}
}

func TestFilterItems(t *testing.T) {
	items := []domain.WorkItem{
		{ID: "a", Title: "给张三回电话"},
		{ID: "b", Title: "看日志", Body: "ReDeploy 失败"},
	}
	if got := FilterItems(items, ""); len(got) != 2 {
		t.Errorf("空查询应不过滤：%v", ids(got))
	}
	if got := FilterItems(items, "回电话"); len(got) != 1 || got[0].ID != "a" {
		t.Errorf("按标题过滤：%v", ids(got))
	}
	if got := FilterItems(items, "redeploy"); len(got) != 1 || got[0].ID != "b" {
		t.Errorf("按正文忽略大小写过滤：%v", ids(got))
	}
}

func TestFilterItemsNilSafe(t *testing.T) {
	if got := FilterItems(nil, "任意"); len(got) != 0 {
		t.Errorf("空输入应返回空：%v", got)
	}
	if got := FilterItems([]domain.WorkItem{{ID: "a"}}, " "); len(got) != 1 {
		t.Errorf("空白查询应视为不过滤：%v", ids(got))
	}
}

func TestNoteEntriesAndTitle(t *testing.T) {
	notes := []domain.Note{
		{ID: "old", Title: "旧的", Body: "正文", UpdatedAt: at(2026, 12, 20, 9, 0)},
		{ID: "new", Title: "新的", Body: "正文", UpdatedAt: at(2026, 12, 28, 9, 0)},
		{ID: "zero", Title: "", Body: "没有标题的笔记\n第二行"},
	}
	list := NoteEntries(notes, "")
	if len(list) != 3 || list[0].ID != "new" || list[1].ID != "old" || list[2].ID != "zero" {
		t.Errorf("应按 updatedAt 降序、零值排最后：%v", noteIDs(list))
	}
	if got := NoteEntries(notes, "正文"); len(got) != 2 {
		t.Errorf("按正文过滤：%v", noteIDs(got))
	}
	if got := NoteTitle(notes[2]); got != "没有标题的笔记" {
		t.Errorf("标题为空应回落到正文首行：%q", got)
	}
	if got := NoteTitle(domain.Note{}); got != "未命名笔记" {
		t.Errorf("空笔记应有占位名：%q", got)
	}
	long := domain.Note{Body: "一二三四五六七八九十十一十二"}
	if got := []rune(NoteTitle(long)); len(got) > 40 {
		t.Errorf("正文回落标题应截到 40 rune：%d", len(got))
	}
}

func noteIDs(notes []domain.Note) []string {
	out := make([]string, 0, len(notes))
	for _, n := range notes {
		out = append(out, n.ID)
	}
	return out
}

func TestStatsWeek(t *testing.T) {
	today := "2026-12-30" // 周三：本周区间 12-28（周一）→ 2027-01-03（周日）
	items := []domain.WorkItem{
		{ID: "a", Title: "今天完成的", Status: domain.ItemDone, DueOn: today,
			CreatedAt: at(2026, 12, 28, 9, 0), CompletedAt: at(2026, 12, 30, 9, 12)},
		{ID: "b", Title: "今天完成的第二条", Status: domain.ItemDone, DueOn: today,
			CreatedAt: at(2026, 12, 28, 10, 0), CompletedAt: at(2026, 12, 30, 11, 40)},
		{ID: "c", Title: "昨天完成的", Status: domain.ItemDone, DueOn: "2026-12-29",
			CreatedAt: at(2026, 12, 27, 9, 0), CompletedAt: at(2026, 12, 29, 15, 0)},
		{ID: "d", Title: "收件箱里的", Status: domain.ItemInbox, CreatedAt: at(2026, 12, 30, 8, 0)},
		{ID: "e", Title: "上周完成的", Status: domain.ItemDone, DueOn: "2026-12-20",
			CreatedAt: at(2026, 12, 19, 9, 0), CompletedAt: at(2026, 12, 20, 9, 0)},
	}
	notes := []domain.Note{
		{ID: "n1", Title: "本周笔记", CreatedAt: at(2026, 12, 27, 9, 0), UpdatedAt: at(2026, 12, 30, 9, 0)},
		{ID: "n2", Title: "上周笔记", CreatedAt: at(2026, 12, 18, 9, 0), UpdatedAt: at(2026, 12, 18, 9, 0)},
	}
	from, to, _ := WeekRange(today)
	sum := Stats(items, notes, from, to, today, false)
	if sum.Done != 3 {
		t.Errorf("本周完成数应为 3，得到 %d", sum.Done)
	}
	if sum.Captured != 3 {
		t.Errorf("本周捕捉数应为 3（a/b/d 的 createdAt 在区间内），得到 %d", sum.Captured)
	}
	if sum.Notes != 1 {
		t.Errorf("本周新笔记应为 1，得到 %d", sum.Notes)
	}
	if sum.InboxLeft != 1 {
		t.Errorf("收件箱剩余应为 1，得到 %d", sum.InboxLeft)
	}
	if len(sum.Days) != 7 {
		t.Fatalf("本周应有 7 天，得到 %d", len(sum.Days))
	}
	var todayDay *Day
	for i := range sum.Days {
		if sum.Days[i].Today {
			todayDay = &sum.Days[i]
		}
	}
	if todayDay == nil {
		t.Fatal("应标出今天")
	}
	if todayDay.Done != 2 || len(todayDay.Items) != 2 {
		t.Errorf("今天应完成 2 条：%+v", todayDay)
	}
	if todayDay.Label != "今天" {
		t.Errorf("今天的柱下标签应写「今天」：%q", todayDay.Label)
	}
	if todayDay.Items[0].ID != "a" || todayDay.Items[1].ID != "b" {
		t.Errorf("当天清单应按完成时间升序：%v", ids(todayDay.Items))
	}
	if sum.MaxDone() != 2 {
		t.Errorf("单日最大完成数应为 2，得到 %d", sum.MaxDone())
	}
	if sum.Empty() {
		t.Error("有记录时不应是空态")
	}
}

func TestStatsEmptyAndMonthly(t *testing.T) {
	today := "2026-12-28"
	sum := Stats(nil, nil, "2026-12-28", "2026-12-28", today, false)
	if !sum.Empty() || sum.MaxDone() != 0 {
		t.Errorf("没有数据时应为空态且最大值为 0：%+v", sum)
	}
	if len(sum.Days) != 1 || sum.Days[0].Done != 0 {
		t.Errorf("仍应给出当天那一格（值为 0）：%+v", sum.Days)
	}

	items := []domain.WorkItem{
		{ID: "a", Title: "月初完成的", Status: domain.ItemDone, DueOn: "2026-12-02",
			CreatedAt: at(2026, 12, 1, 9, 0), CompletedAt: at(2026, 12, 2, 9, 0)},
	}
	from, to, _ := MonthRange(today)
	month := Stats(items, nil, from, to, today, true)
	if len(month.Days) != DaysBetween(from, to)+1 {
		t.Errorf("本月视图应覆盖 1 日到今天：%d", len(month.Days))
	}
	if month.Days[0].Label != "12-01" {
		t.Errorf("本月视图柱下标签应为月日：%q", month.Days[0].Label)
	}
	if month.Days[len(month.Days)-1].Label != "今天" {
		t.Errorf("最后一天应为今天：%q", month.Days[len(month.Days)-1].Label)
	}
	if month.Done != 1 {
		t.Errorf("本月完成数应为 1，得到 %d", month.Done)
	}
	if got := Stats(items, nil, "bad", "bad", today, false); len(got.Days) != 0 {
		t.Errorf("非法区间应返回零值：%+v", got)
	}
}

func TestReviewStreak(t *testing.T) {
	today := "2026-12-28"
	reviews := []domain.Review{
		{Date: "2026-12-28"}, {Date: "2026-12-27"}, {Date: "2026-12-26"}, {Date: "2026-12-24"},
	}
	if got := ReviewStreak(reviews, today); got != 3 {
		t.Errorf("连续 3 天（26–28）：%d", got)
	}
	// 今天还没回顾时，从昨天往前数。
	if got := ReviewStreak(reviews[:0], today); got != 0 {
		t.Errorf("没有记录应为 0：%d", got)
	}
	yesterdayOnly := []domain.Review{{Date: "2026-12-27"}, {Date: "2026-12-26"}}
	if got := ReviewStreak(yesterdayOnly, today); got != 2 {
		t.Errorf("今天没回顾时应从昨天数：%d", got)
	}
	if got := ReviewStreak(nil, today); got != 0 {
		t.Errorf("空记录应为 0：%d", got)
	}
	if got := ReviewStreak(reviews, ""); got != 0 {
		t.Errorf("今天为空应为 0：%d", got)
	}
}

func TestReviewFor(t *testing.T) {
	reviews := []domain.Review{{Date: "2026-12-28", Note: "还不错"}}
	if r, ok := ReviewFor(reviews, "2026-12-28"); !ok || r.Note != "还不错" {
		t.Errorf("应命中当天记录：%+v %v", r, ok)
	}
	if _, ok := ReviewFor(reviews, "2026-12-27"); ok {
		t.Error("没有记录时应返回 false")
	}
}

func TestAgedDaysAndArchivedWindow(t *testing.T) {
	today := "2026-12-28"
	if got := AgedDays(at(2026, 12, 20, 9, 0), today); got != 8 {
		t.Errorf("搁置天数应为 8：%d", got)
	}
	if got := AgedDays(time.Time{}, today); got != 0 {
		t.Errorf("零值时间应为 0：%d", got)
	}
	items := []domain.WorkItem{
		{ID: "a", Status: domain.ItemArchived, ArchivedAt: at(2026, 12, 28, 9, 0)},
		{ID: "b", Status: domain.ItemArchived, ArchivedAt: at(2026, 12, 22, 9, 0)},
		{ID: "c", Status: domain.ItemArchived, ArchivedAt: at(2026, 12, 1, 9, 0)},
		{ID: "d", Status: domain.ItemInbox},
	}
	if got := ArchivedInWindow(items, today, 7); got != 2 {
		t.Errorf("最近 7 天应归档 2 条：%d", got)
	}
}

func TestControllerSyncInboxAndDraft(t *testing.T) {
	ctl := NewController()
	today := "2026-12-28"
	ctl.Ensure(today)
	if ctl.Today.Date != today {
		t.Fatalf("今日页默认看今天：%q", ctl.Today.Date)
	}
	items := []domain.WorkItem{
		{ID: "a", Title: "第一条", Status: domain.ItemInbox, CreatedAt: at(2026, 12, 20, 9, 0)},
		{ID: "b", Title: "第二条", Status: domain.ItemInbox, Body: "备注", ProjectID: "p1",
			CreatedAt: at(2026, 12, 27, 9, 0)},
	}
	visible := InboxItems(items, false)
	ctl.SyncInbox(visible, today)
	if ctl.Inbox.Selected != "a" {
		t.Fatalf("默认选中第一条（最老）：%q", ctl.Inbox.Selected)
	}
	if ctl.Inbox.Draft.Title != "第一条" || ctl.Inbox.DraftFor != "a" {
		t.Errorf("草稿应装载选中项：%+v %q", ctl.Inbox.Draft, ctl.Inbox.DraftFor)
	}
	if ctl.Inbox.Draft.DuePreset != DueToday {
		t.Errorf("没有 dueOn 的条目默认分段应为「今天」：%d", ctl.Inbox.Draft.DuePreset)
	}
	// 换选中项：草稿在同一帧重新装载。
	ctl.Inbox.Selected = "b"
	ctl.SyncInbox(visible, today)
	if ctl.Inbox.Draft.Title != "第二条" || ctl.Inbox.Draft.Body != "备注" || ctl.Inbox.Draft.ProjectID != "p1" {
		t.Errorf("换选中项应重新装载草稿：%+v", ctl.Inbox.Draft)
	}
	// 选中项被处理掉后自动改选下一条。
	ctl.SyncInbox(visible[1:], today)
	if ctl.Inbox.Selected != "b" {
		t.Errorf("仍在列表里应保持选中：%q", ctl.Inbox.Selected)
	}
	ctl.SyncInbox(nil, today)
	if ctl.Inbox.Selected != "" || ctl.Inbox.DraftFor != "" {
		t.Errorf("列表空了应清空选中与草稿：%q %q", ctl.Inbox.Selected, ctl.Inbox.DraftFor)
	}
}

func TestControllerInboxArchivedFilterKeepsSelectionReadOnly(t *testing.T) {
	ctl := NewController()
	ctl.Ensure("2026-12-28")
	ctl.Inbox.Filter = InboxFilterArchived
	archived := []domain.WorkItem{{ID: "x", Title: "归档的", Status: domain.ItemArchived}}
	ctl.SyncInbox(archived, "2026-12-28")
	if ctl.Inbox.Selected != "x" {
		t.Errorf("已归档段也应能选中：%q", ctl.Inbox.Selected)
	}
	if ctl.Inbox.DraftFor != "" {
		t.Errorf("已归档段只读，不应装载草稿：%q", ctl.Inbox.DraftFor)
	}
}

func TestControllerCheckedIDs(t *testing.T) {
	ctl := NewController()
	ctl.Ensure("2026-12-28")
	visible := []domain.WorkItem{{ID: "a"}, {ID: "b"}, {ID: "c"}}
	ctl.Inbox.Checked["c"] = true
	ctl.Inbox.Checked["a"] = true
	got := ctl.CheckedIDs(visible)
	if len(got) != 2 || got[0] != "a" || got[1] != "c" {
		t.Errorf("勾选应按列表顺序返回：%v", got)
	}
	ctl.ClearChecked()
	if len(ctl.CheckedIDs(visible)) != 0 {
		t.Error("清空后应没有勾选项")
	}
}

func TestControllerSyncNotesAndDirty(t *testing.T) {
	ctl := NewController()
	ctl.Ensure("2026-12-28")
	notes := []domain.Note{
		{ID: "n1", Title: "第一篇", Body: "正文一"},
		{ID: "n2", Title: "第二篇", Body: "正文二"},
	}
	ctl.SyncNotes(notes)
	if ctl.Notes.Selected != "n1" || ctl.Notes.DraftFor != "n1" {
		t.Fatalf("默认选中第一篇并装载：%q %q", ctl.Notes.Selected, ctl.Notes.DraftFor)
	}
	if ctl.Notes.Title != "第一篇" || ctl.Notes.Body != "正文一" {
		t.Errorf("编辑器应装载正文：%+v", ctl.Notes)
	}
	// 编辑 → 脏；静默超过防抖时长才该保存。
	now := at(2026, 12, 28, 21, 40)
	ctl.Notes.Body = "改了一下"
	ctl.Edit(now)
	if !ctl.Notes.Dirty {
		t.Error("输入后应置脏")
	}
	if ctl.NoteDue(now.Add(300*time.Millisecond), 500*time.Millisecond) {
		t.Error("未静默满 500ms 不应保存")
	}
	if !ctl.NoteDue(now.Add(600*time.Millisecond), 500*time.Millisecond) {
		t.Error("静默满 500ms 应保存")
	}
	// 换选中项时重新装载（覆盖草稿）。
	ctl.Notes.Selected = "n2"
	ctl.SyncNotes(notes)
	if ctl.Notes.Title != "第二篇" || ctl.Notes.Dirty {
		t.Errorf("换选中项应重新装载并清脏：%+v", ctl.Notes)
	}
	// 新建笔记：清空草稿并保持未选中。
	ctl.NewNoteDraft()
	if ctl.Notes.Selected != "" || ctl.Notes.DraftFor != "" || ctl.Notes.Body != "" {
		t.Errorf("新建笔记应清空编辑器：%+v", ctl.Notes)
	}
	ctl.SyncNotes(notes)
	if ctl.Notes.DraftFor != "" {
		t.Errorf("新建态不应被自动装载覆盖：%q", ctl.Notes.DraftFor)
	}
}

func TestControllerReviewNoteSync(t *testing.T) {
	ctl := NewController()
	ctl.Ensure("2026-12-28")
	reviews := []domain.Review{{Date: "2026-12-28", Note: "今天不错"}}
	ctl.SyncReviewNote(reviews, "2026-12-28")
	if ctl.Review.Note != "今天不错" {
		t.Errorf("应回填当天小结：%q", ctl.Review.Note)
	}
	ctl.Review.Note = "改了"
	ctl.SyncReviewNote(reviews, "2026-12-28")
	if ctl.Review.Note != "改了" {
		t.Error("同一天的草稿不应被覆盖")
	}
	ctl.SyncReviewNote(nil, "2026-12-29")
	if ctl.Review.Note != "" {
		t.Errorf("换天且没有记录时应清空草稿：%q", ctl.Review.Note)
	}
}

func TestControllerCollapseAndDate(t *testing.T) {
	ctl := NewController()
	ctl.Ensure("2026-12-28")
	if ctl.Collapsed(SectionSomeday) {
		t.Error("默认应展开")
	}
	ctl.ToggleCollapsed(SectionSomeday)
	if !ctl.Collapsed(SectionSomeday) {
		t.Error("切换后应折叠")
	}
	ctl.SelectDate("2026-12-27")
	if ctl.Today.Date != "2026-12-27" {
		t.Errorf("应切到前一天：%q", ctl.Today.Date)
	}
	ctl.ResetDate("2026-12-28")
	if ctl.Today.Date != "2026-12-28" {
		t.Errorf("回到今天失败：%q", ctl.Today.Date)
	}
	if ctl.Collapsed("") {
		t.Error("未知分段应视为未折叠")
	}
}

// TestNoteTitleStripsMarkdown 验证标题为空时回落正文首行会剥掉 Markdown 结构记号：
// 标题、引用、列表、任务复选框、有序列表、强调、表格分隔行与围栏。
func TestNoteTitleStripsMarkdown(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{"atx 标题", "# 部署清单", "部署清单"},
		{"带尾巴的标题", "### 部署清单 ###", "部署清单 ###"},
		{"引用", "> 引用里的话", "引用里的话"},
		{"无序列表", "- 先备份", "先备份"},
		{"星号列表", "* 先备份", "先备份"},
		{"加号列表", "+ 先备份", "先备份"},
		{"有序列表", "1. 第一步", "第一步"},
		{"任务未完成", "- [ ] 待办事项", "待办事项"},
		{"任务已完成", "- [x] 已完成的事", "已完成的事"},
		{"强调", "**重点**", "重点"},
		{"斜体", "*斜体*", "斜体"},
		{"围栏后取标题", "```go\nfunc main() {}\n```\n\n## 真标题", "真标题"},
		{"表格分隔行跳过", "| 列一 | 列二 |\n|---|---|\n| 值一 | 值二 |", "列一 列二"},
		{"水平线跳过", "---\n\n正文", "正文"},
		{"嵌套引用与列表", "> - 嵌套的一句话", "嵌套的一句话"},
		{"纯结构无文字", "# \n---\n```\n```", "未命名笔记"},
		{"空正文", "", "未命名笔记"},
		{"普通正文保持", "没有标题的笔记\n第二行", "没有标题的笔记"},
		{"标题优先", "正文", "正文"},
	}
	for _, c := range cases {
		got := NoteTitle(domain.Note{Title: "", Body: c.body})
		if c.name == "标题优先" {
			got = NoteTitle(domain.Note{Title: "  标题优先  ", Body: c.body})
			if got != "标题优先" {
				t.Errorf("%s：标题应优先：%q", c.name, got)
			}
			continue
		}
		if got != c.want {
			t.Errorf("%s：NoteTitle 得到 %q，期望 %q", c.name, got, c.want)
		}
	}
}

// TestControllerNoteModeState 验证笔记预览模式的状态规则：默认编辑、新建与清空后回编辑。
func TestControllerNoteModeState(t *testing.T) {
	ctl := NewController()
	ctl.Ensure("2026-12-28")
	if ctl.Notes.Mode != NoteModeEdit {
		t.Fatalf("默认应为编辑态：%d", ctl.Notes.Mode)
	}
	ctl.Notes.Mode = NoteModePreview
	ctl.Notes.ModeFocus = true
	ctl.Notes.Caret = 12
	ctl.Notes.PreviewAnchor = 3
	ctl.NewNoteDraft()
	if ctl.Notes.Mode != NoteModeEdit || ctl.Notes.ModeFocus {
		t.Errorf("新建笔记应回到编辑态并清焦点标志：%+v", ctl.Notes)
	}
	if ctl.Notes.Caret != 0 || ctl.Notes.PreviewAnchor != 0 {
		t.Errorf("新建笔记应清掉光标与预览定位：%+v", ctl.Notes)
	}
	// 正在编辑的笔记被删空（选中项与装载项都失效）时回到编辑态。
	ctl.Notes.Creating = false
	ctl.Notes.Mode = NoteModePreview
	ctl.Notes.ModeFocus = true
	ctl.Notes.Caret = 12
	ctl.Notes.PreviewAnchor = 3
	ctl.Notes.Selected = ""
	ctl.Notes.DraftFor = "gone"
	ctl.SyncNotes(nil)
	if ctl.Notes.Mode != NoteModeEdit || ctl.Notes.ModeFocus {
		t.Errorf("列表清空后应回到编辑态：mode=%d focus=%v", ctl.Notes.Mode, ctl.Notes.ModeFocus)
	}
	if ctl.Notes.Caret != 0 || ctl.Notes.PreviewAnchor != 0 {
		t.Errorf("列表清空后应清掉光标与预览定位：%+v", ctl.Notes)
	}
	// 模式跨笔记沿用：SyncNotes 只换装载内容、不重置 Mode，但清掉光标与预览定位。
	notes := []domain.Note{{ID: "n1", Title: "一"}, {ID: "n2", Title: "二"}}
	ctl.Notes.Selected = "n1"
	ctl.SyncNotes(notes)
	ctl.Notes.Mode = NoteModePreview
	ctl.Notes.Caret = 12
	ctl.Notes.PreviewAnchor = 3
	ctl.Notes.Selected = "n2"
	ctl.SyncNotes(notes)
	if ctl.Notes.Mode != NoteModePreview || ctl.Notes.DraftFor != "n2" {
		t.Errorf("切换笔记应沿用预览模式：%+v", ctl.Notes)
	}
	if ctl.Notes.Caret != 0 || ctl.Notes.PreviewAnchor != 0 {
		t.Errorf("切换笔记应清掉上一条的光标与预览定位：%+v", ctl.Notes)
	}
}
