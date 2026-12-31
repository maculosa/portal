// 文件：internal/ui/workstate/stats.go
// 功能：回顾页的纯派生统计：区间摘要（完成 / 捕捉 / 新笔记 / 收件箱剩余）、
//       每日明细（柱形图与按天清单共用）与连续回顾天数。
//       全部从真实数据算出，不落盘、不缓存、不依赖界面。
// 作者：Portal
// 日期：2026-12-28

package workstate

import (
	"sort"

	"cc.banmao.portal/portal/internal/domain"
)

// Day 是回顾页的一天：柱形图的一根柱与按天清单的一组。
type Day struct {
	Date    string            // YYYY-MM-DD
	Weekday string            // 单字星期名（周一 → 周日）；本周视图用
	Label   string            // 柱下标签：本周是「一」…「日」或「今天」，本月是「12-01」这类
	Done    int               // 当天完成数
	Today   bool              // 是否为今天
	Items   []domain.WorkItem // 当天完成的工作项（按完成时间升序）
}

// Summary 是回顾页区间统计的结果。
type Summary struct {
	From      string // 区间起始日期
	To        string // 区间结束日期
	Done      int    // 区间内完成的工作项数
	Captured  int    // 区间内捕捉的工作项数
	Notes     int    // 区间内新建 / 更新的笔记数
	InboxLeft int    // 当前收件箱待整理条数（不随区间变化）
	Days      []Day  // 区间内每一天（正序）
}

// Empty 报告区间内是否没有任何记录（完成 / 捕捉 / 新笔记都为 0）：空态据此显示。
//
// 返回：三项全为 0 时返回 true。
func (s Summary) Empty() bool { return s.Done == 0 && s.Captured == 0 && s.Notes == 0 }

// MaxDone 返回区间内单日完成数的最大值（柱形图归一化用）。
//
// 返回：最大完成数；全为 0 时返回 0（调用方据此不画柱）。
func (s Summary) MaxDone() int {
	maxV := 0
	for _, d := range s.Days {
		if d.Done > maxV {
			maxV = d.Done
		}
	}
	return maxV
}

// Stats 计算区间 [from, to] 的回顾统计。
//
// 参数：
//   - items：全部工作项；
//   - notes：全部笔记；
//   - from、to：区间起止日期（YYYY-MM-DD，含两端）；
//   - today：今天，用于标记柱形图上的「今天」；
//   - monthly：true 表示本月视图（柱下标签用月日而非单字星期）。
//
// 返回：区间摘要；区间非法时返回零值 Summary。
func Stats(items []domain.WorkItem, notes []domain.Note, from, to, today string, monthly bool) Summary {
	days := DaysInRange(from, to)
	if len(days) == 0 {
		return Summary{}
	}
	sum := Summary{From: from, To: to}
	byDate := make(map[string]*Day, len(days))
	for _, d := range days {
		label := WeekdayCN(d)
		if d == today {
			label = "今天"
		}
		if monthly {
			label = MonthDay(d)
			if d == today {
				label = "今天"
			}
		}
		sum.Days = append(sum.Days, Day{Date: d, Weekday: "周" + WeekdayCN(d), Label: label, Today: d == today})
	}
	for i := range sum.Days {
		byDate[sum.Days[i].Date] = &sum.Days[i]
	}

	for _, it := range items {
		if !it.CreatedAt.IsZero() {
			if _, ok := byDate[DateOf(it.CreatedAt)]; ok {
				sum.Captured++
			}
		}
		if it.Status == domain.ItemDone && !it.CompletedAt.IsZero() {
			if d, ok := byDate[DateOf(it.CompletedAt)]; ok {
				d.Done++
				d.Items = append(d.Items, it)
				sum.Done++
			}
		}
		if it.Status == domain.ItemInbox {
			sum.InboxLeft++
		}
	}
	for _, d := range sum.Days {
		sort.SliceStable(d.Items, func(i, j int) bool {
			if !d.Items[i].CompletedAt.Equal(d.Items[j].CompletedAt) {
				return d.Items[i].CompletedAt.Before(d.Items[j].CompletedAt)
			}
			return d.Items[i].ID < d.Items[j].ID
		})
	}
	for _, n := range notes {
		stamp := n.UpdatedAt
		if stamp.IsZero() {
			stamp = n.CreatedAt
		}
		if stamp.IsZero() {
			continue
		}
		if _, ok := byDate[DateOf(stamp)]; ok {
			sum.Notes++
		}
	}
	return sum
}

// ReviewStreak 返回连续回顾天数：从今天（今天没回顾则从昨天）往前数连续几天有回顾。
//
// 参数：
//   - reviews：全部回顾记录；
//   - today：今天日期字符串。
//
// 返回：连续天数；没有回顾时返回 0。
func ReviewStreak(reviews []domain.Review, today string) int {
	if today == "" {
		return 0
	}
	done := make(map[string]bool, len(reviews))
	for _, r := range reviews {
		if r.Date != "" {
			done[r.Date] = true
		}
	}
	day := today
	if !done[day] {
		day = ShiftDate(today, -1)
	}
	streak := 0
	for done[day] {
		streak++
		day = ShiftDate(day, -1)
		if day == "" {
			break
		}
	}
	return streak
}

// ReviewFor 返回某天的回顾记录。
//
// 参数：
//   - reviews：全部回顾记录；
//   - date：目标日期。
//
// 返回：当天的记录；没有时返回零值与 false。
func ReviewFor(reviews []domain.Review, date string) (domain.Review, bool) {
	for _, r := range reviews {
		if r.Date == date {
			return r, true
		}
	}
	return domain.Review{}, false
}
