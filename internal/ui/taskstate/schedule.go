// 文件：ui/taskstate/schedule.go
// 功能：任务定时运行——按固定间隔或每天固定时刻自动启动任务（应用运行期间生效）。
// 作者：Portal
// 日期：2026-11-09

package taskstate

import (
	"cc.banmao.portal/portal/internal/domain"
	"time"

	"cc.banmao.portal/portal/internal/ui/exec"
)

// scheduleCheckInterval 是定时任务的检查间隔：20 秒足够精确到分钟，开销可忽略。
const scheduleCheckInterval = 20 * time.Second

// scheduler 是定时运行的会话状态。
type scheduler struct {
	stop chan struct{}        // 检查循环的停止信号；nil 表示未启动
	last map[string]time.Time // 任务键（项目 ID/任务 ID）→ 上次自动运行时间
}

// StartScheduler 启动定时任务的检查循环（应用启动时调用一次）。
// 已在运行时重复调用是空操作；未配置定时计划的任务每次检查都会跳过。
func (c *Controller) StartScheduler() {
	if c.sched.stop != nil {
		return
	}
	stop := make(chan struct{})
	c.sched.stop = stop
	go func() {
		ticker := time.NewTicker(scheduleCheckInterval)
		defer ticker.Stop()
		c.checkScheduledTasks() // 启动时先登记基准，不会立刻运行
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				c.checkScheduledTasks()
			}
		}
	}()
}

// StopScheduler 停止检查循环（退出前调用）；未启动时是空操作。
func (c *Controller) StopScheduler() {
	if c.sched.stop == nil {
		return
	}
	close(c.sched.stop)
	c.sched.stop = nil
}

// checkScheduledTasks 在主线程上检查并启动到期的任务。
func (c *Controller) checkScheduledTasks() {
	c.host.PostMain(func() { c.RunDueTasks(time.Now()) })
}

// RunDueTasks 遍历所有项目的任务，启动到期的定时任务，返回本次启动的数量。
// 已在运行的任务只推进基准、不重复启动；一次检查里同一任务最多启动一次。
//
// 参数：
//   - now：本次检查的时间（测试可注入固定时间）。
//
// 返回本次实际启动的任务数。
func (c *Controller) RunDueTasks(now time.Time) int {
	if c.sched.last == nil {
		c.sched.last = map[string]time.Time{}
	}
	fired := 0
	for _, p := range c.host.Projects() {
		for _, task := range p.Tasks {
			key := p.ID + "/" + task.ID
			due, next := domain.ScheduleDue(task, c.sched.last[key], now)
			c.sched.last[key] = next
			if !due {
				continue
			}
			if c.StateOf(p.ID).RunFor(task.ID).Status == exec.StatusRunning {
				continue
			}
			c.Start(p.ID, task.ID)
			fired++
		}
	}
	return fired
}
