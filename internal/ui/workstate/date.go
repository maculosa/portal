// 文件：internal/ui/workstate/date.go
// 功能：工作台的日期纯函数：本地日历日期的格式化、比较、位移与中文展示。
//       日期一律用 YYYY-MM-DD 字符串（本地日历上的哪一天），不使用 time.Time
//       做跨天比较，避免时区与时分秒带来的歧义。
// 作者：Portal
// 日期：2026-12-28

package workstate

import (
	"strconv"
	"time"
)

// dateLayout 是日历日期的存储格式（portal.json 里的 dueOn / date）。
const dateLayout = "2006-01-02"

// DateOf 把时间转成本地日历日期字符串。
//
// 参数：
//   - t：任意时间点。
//
// 返回：YYYY-MM-DD（本地时区）。
func DateOf(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Local().Format(dateLayout)
}

// TodayStr 返回当前的本地日历日期。
//
// 返回：YYYY-MM-DD。
func TodayStr() string { return time.Now().Local().Format(dateLayout) }

// ParseDate 解析 YYYY-MM-DD 为本地零点时间。
//
// 参数：
//   - date：日历日期字符串。
//
// 返回：解析出的时间；非法输入返回 false。
func ParseDate(date string) (time.Time, bool) {
	t, err := time.ParseInLocation(dateLayout, date, time.Local)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

// DateCmp 比较两个日历日期：先比长度再比字典序，非法输入按空串排在最早。
// 业务代码不要直接用 `<` 比较日期字符串，跨年与位数差异都由本函数兜住。
//
// 参数：
//   - a、b：待比较的日期字符串。
//
// 返回：a < b 返回 -1，相等返回 0，a > b 返回 1。
func DateCmp(a, b string) int {
	if len(a) != len(b) {
		if len(a) < len(b) {
			return -1
		}
		return 1
	}
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// ShiftDate 把日期前后移动若干天。
//
// 参数：
//   - date：起始日期（YYYY-MM-DD）；
//   - days：正数向后、负数向前。
//
// 返回：移动后的日期；起始日期非法时返回空串。
func ShiftDate(date string, days int) string {
	t, ok := ParseDate(date)
	if !ok {
		return ""
	}
	return t.AddDate(0, 0, days).Format(dateLayout)
}

// DaysBetween 返回两个日期之间相差的天数（to - from）。
//
// 参数：
//   - from、to：起止日期（YYYY-MM-DD）。
//
// 返回：相差天数；任一日期非法返回 0。
func DaysBetween(from, to string) int {
	a, ok1 := ParseDate(from)
	b, ok2 := ParseDate(to)
	if !ok1 || !ok2 {
		return 0
	}
	return int(b.Sub(a).Hours() / 24)
}

// weekdayNames 是周一到周日的单字显示名。
var weekdayNames = []string{"一", "二", "三", "四", "五", "六", "日"}

// WeekdayIndex 返回周几的索引：周一为 0、周日为 6。
//
// 参数：
//   - date：日期字符串。
//
// 返回：0–6；日期非法返回 0。
func WeekdayIndex(date string) int {
	t, ok := ParseDate(date)
	if !ok {
		return 0
	}
	return (int(t.Weekday()) + 6) % 7
}

// WeekdayCN 返回日期对应的单字星期名（「一」…「日」）。
//
// 参数：
//   - date：日期字符串。
//
// 返回：单字星期名。
func WeekdayCN(date string) string { return weekdayNames[WeekdayIndex(date)] }

// DateLabel 返回侧栏与页头用的中文日期标题，如「12月28日 周日」。
//
// 参数：
//   - date：日期字符串。
//
// 返回：中文日期标题；非法输入返回空串。
func DateLabel(date string) string {
	t, ok := ParseDate(date)
	if !ok {
		return ""
	}
	return strconv.Itoa(int(t.Month())) + "月" + strconv.Itoa(t.Day()) + "日 周" + WeekdayCN(date)
}

// RangeLabel 返回日期区间的中文标题，如「12月22日 – 12月28日」。
//
// 参数：
//   - from、to：区间起止日期。
//
// 返回：区间标题；非法输入返回空串。
func RangeLabel(from, to string) string {
	a, ok1 := ParseDate(from)
	b, ok2 := ParseDate(to)
	if !ok1 || !ok2 {
		return ""
	}
	left := strconv.Itoa(int(a.Month())) + "月" + strconv.Itoa(a.Day()) + "日"
	right := strconv.Itoa(int(b.Month())) + "月" + strconv.Itoa(b.Day()) + "日"
	return left + " – " + right
}

// MonthDay 返回紧凑的月日显示，如「12-28」。
//
// 参数：
//   - date：日期字符串。
//
// 返回：月日文本；非法输入返回空串。
func MonthDay(date string) string {
	t, ok := ParseDate(date)
	if !ok {
		return ""
	}
	return t.Format("01-02")
}

// ClockLabel 返回时间点的时分显示（「09:12」）。
//
// 参数：
//   - t：时间点；零值返回空串。
//
// 返回：时:分文本。
func ClockLabel(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Local().Format("15:04")
}

// WeekRange 返回包含指定日期的本周区间（周一 → 周日）。
//
// 参数：
//   - date：基准日期。
//
// 返回：
//   - from：周一；
//   - to：周日；
//   - ok：基准日期非法时为 false。
func WeekRange(date string) (from, to string, ok bool) {
	t, valid := ParseDate(date)
	if !valid {
		return "", "", false
	}
	start := t.AddDate(0, 0, -WeekdayIndex(date))
	return start.Format(dateLayout), start.AddDate(0, 0, 6).Format(dateLayout), true
}

// MonthRange 返回指定日期所在月份的区间（本月 1 日 → 该日期）。
//
// 参数：
//   - date：基准日期。
//
// 返回：from 本月 1 日；to 基准日期本身；ok 为 false 表示基准日期非法。
func MonthRange(date string) (from, to string, ok bool) {
	t, valid := ParseDate(date)
	if !valid {
		return "", "", false
	}
	first := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.Local)
	return first.Format(dateLayout), date, true
}

// DaysInRange 返回 [from, to] 区间内的每一天（正序）。
//
// 参数：
//   - from、to：区间起止；from 晚于 to 或非法时返回 nil。
func DaysInRange(from, to string) []string {
	if from == "" || to == "" || DateCmp(from, to) > 0 {
		return nil
	}
	if _, ok := ParseDate(from); !ok {
		return nil
	}
	if _, ok := ParseDate(to); !ok {
		return nil
	}
	var out []string
	for d := from; d != "" && DateCmp(d, to) <= 0; d = ShiftDate(d, 1) {
		out = append(out, d)
		if len(out) > 400 { // 防御：避免非法区间无限循环
			break
		}
	}
	return out
}
