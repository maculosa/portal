// 文件：ui/shell/schedule.go
// 功能：任务定时运行——按固定间隔或每天固定时刻自动启动任务（应用运行期间生效）。
// 作者：Portal
// 日期：2026-11-07

package shell

import (
	"strconv"
	"strings"
	"time"

	"portal/internal/storage"
)

// scheduleCheckInterval 是定时任务的检查间隔：20 秒足够精确到分钟，开销可忽略。
const scheduleCheckInterval = 20 * time.Second

// taskScheduler 是定时运行的会话状态。
type taskScheduler struct {
	stop chan struct{}        // 检查循环的停止信号；nil 表示未启动
	last map[string]time.Time // 任务键（项目 ID/任务 ID）→ 上次自动运行时间
}

// StartTaskScheduler 启动定时任务的检查循环（应用启动时调用一次）。
// 已在运行时重复调用是空操作；未配置定时计划的任务每次检查都会跳过。
func (a *App) StartTaskScheduler() { a.startTaskSchedulerLoop() }

// startTaskSchedulerLoop 见 StartTaskScheduler。
func (a *App) startTaskSchedulerLoop() {
	if a.sched.stop != nil {
		return
	}
	stop := make(chan struct{})
	a.sched.stop = stop
	go func() {
		ticker := time.NewTicker(scheduleCheckInterval)
		defer ticker.Stop()
		a.checkScheduledTasks() // 启动时先登记基准，不会立刻运行
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				a.checkScheduledTasks()
			}
		}
	}()
}

// stopTaskSchedulerLoop 停止检查循环（退出前调用）；未启动时是空操作。
func (a *App) stopTaskSchedulerLoop() {
	if a.sched.stop == nil {
		return
	}
	close(a.sched.stop)
	a.sched.stop = nil
}

// checkScheduledTasks 在主线程上检查并启动到期的任务。
func (a *App) checkScheduledTasks() {
	a.postMain(func() { a.runDueTasks(time.Now()) })
}

// runDueTasks 遍历所有项目的任务，启动到期的定时任务，返回本次启动的数量。
// 已在运行的任务只推进基准、不重复启动；一次检查里同一任务最多启动一次。
//
// 参数：
//   - now：本次检查的时间（测试可注入固定时间）。
//
// 返回本次实际启动的任务数。
func (a *App) runDueTasks(now time.Time) int {
	if a.sched.last == nil {
		a.sched.last = map[string]time.Time{}
	}
	fired := 0
	for _, p := range a.store.Projects() {
		for _, task := range p.Tasks {
			key := p.ID + "/" + task.ID
			due, next := taskScheduleDue(task, a.sched.last[key], now)
			a.sched.last[key] = next
			if !due {
				continue
			}
			if a.taskStateOf(p.ID).runFor(task.ID).status == statusRunning {
				continue
			}
			a.startTask(p.ID, task.ID)
			fired++
		}
	}
	return fired
}

// taskScheduleDue 判断任务在 now 是否该由定时器启动，并返回更新后的运行基准。
// last 为零表示首次检查：只把 now 记为基准、不立即运行，
// 避免应用启动瞬间把所有定时任务一起拉起来。
//
// 参数：
//   - task：任务定义（读取 ScheduleMode / ScheduleEvery / ScheduleDailyAt）；
//   - last：该任务上次自动运行的时间；零值表示还没登记过；
//   - now：当前时间。
//
// 返回：
//   - 第一个值：是否应该启动；
//   - 第二个值：写回的新基准时间。
func taskScheduleDue(task storage.Task, last, now time.Time) (bool, time.Time) {
	switch task.ScheduleMode {
	case storage.ScheduleInterval:
		if task.ScheduleEvery <= 0 {
			return false, last
		}
		if last.IsZero() {
			return false, now
		}
		if now.Sub(last) >= time.Duration(task.ScheduleEvery)*time.Minute {
			return true, now
		}
		return false, last
	case storage.ScheduleDaily:
		hour, minute, ok := parseDailyAt(task.ScheduleDailyAt)
		if !ok {
			return false, last
		}
		target := time.Date(now.Year(), now.Month(), now.Day(), hour, minute, 0, 0, now.Location())
		if last.IsZero() {
			return false, now
		}
		if now.Before(target) || !last.Before(target) {
			return false, last
		}
		return true, now
	default:
		return false, last
	}
}

// parseDailyAt 解析 "HH:MM" 形式的每日运行时刻。
//
// 参数：
//   - at：待解析文本，如 "09:30"。
//
// 返回：
//   - hour：小时（0–23）；
//   - minute：分钟（0–59）；
//   - ok：解析是否成功。
func parseDailyAt(at string) (hour, minute int, ok bool) {
	t, err := time.ParseInLocation("15:04", at, time.Local)
	if err != nil {
		return 0, 0, false
	}
	return t.Hour(), t.Minute(), true
}

// scheduleSummary 返回任务定时计划的一句话说明；不定时返回空串。
// 参数：
//   - task：任务定义。
//
// 返回：如「每 30 分钟」「每天 09:30」，不定时时为空串。
func scheduleSummary(task storage.Task) string {
	switch task.ScheduleMode {
	case storage.ScheduleInterval:
		if task.ScheduleEvery <= 0 {
			return ""
		}
		if task.ScheduleEvery%60 == 0 {
			return "每 " + strconv.Itoa(task.ScheduleEvery/60) + " 小时"
		}
		return "每 " + strconv.Itoa(task.ScheduleEvery) + " 分钟"
	case storage.ScheduleDaily:
		if _, _, ok := parseDailyAt(task.ScheduleDailyAt); !ok {
			return ""
		}
		return "每天 " + task.ScheduleDailyAt
	default:
		return ""
	}
}

// taskScheduleOptions 是编辑表单里「定时运行」下拉的选项，顺序与 scheduleModeLabel 的映射一致。
var taskScheduleOptions = []string{"不定时", "每隔一段时间", "每天固定时间"}

// scheduleModeLabel 把存储里的模式值转成下拉显示文本。
//
// 参数：
//   - mode：Task.ScheduleMode 的取值。
//
// 返回：下拉显示文本；未知值按「不定时」处理。
func scheduleModeLabel(mode string) string {
	switch mode {
	case storage.ScheduleInterval:
		return taskScheduleOptions[1]
	case storage.ScheduleDaily:
		return taskScheduleOptions[2]
	default:
		return taskScheduleOptions[0]
	}
}

// scheduleModeValue 把下拉显示文本转成存储里的模式值。
//
// 参数：
//   - label：下拉显示文本。
//
// 返回：storage.ScheduleInterval / storage.ScheduleDaily，或空串表示不定时。
func scheduleModeValue(label string) string {
	switch label {
	case taskScheduleOptions[1]:
		return storage.ScheduleInterval
	case taskScheduleOptions[2]:
		return storage.ScheduleDaily
	default:
		return ""
	}
}

// normalizeTaskSchedule 校验并规范化编辑草稿里的定时计划。
// 校验失败会提示用户并返回 false，此时调用方应放弃保存。
//
// 参数：
//   - draft：任务草稿（会被就地修正，清掉与当前模式无关的字段）；
//   - everyDraft：间隔分钟输入框的原始文本。
//
// 返回：计划合法时返回 true。
func (a *App) normalizeTaskSchedule(draft *storage.Task, everyDraft string) bool {
	draft.ScheduleDailyAt = strings.TrimSpace(draft.ScheduleDailyAt)
	switch draft.ScheduleMode {
	case storage.ScheduleInterval:
		minutes, err := strconv.Atoi(strings.TrimSpace(everyDraft))
		if err != nil || minutes < 1 || minutes > 7*24*60 {
			a.notifyError("定时间隔需为 1–10080 分钟")
			return false
		}
		draft.ScheduleEvery, draft.ScheduleDailyAt = minutes, ""
		return true
	case storage.ScheduleDaily:
		if _, _, ok := parseDailyAt(draft.ScheduleDailyAt); !ok {
			a.notifyError("每天运行时间需为 HH:MM，例如 09:30")
			return false
		}
		draft.ScheduleEvery = 0
		return true
	default:
		draft.ScheduleMode = ""
		draft.ScheduleEvery, draft.ScheduleDailyAt = 0, ""
		return true
	}
}
