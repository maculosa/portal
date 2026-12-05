// 文件：internal/ui/onboardstate/controller.go
// 功能：首次引导的步骤状态与窗口引用；通过不依赖 mygo 的小接口关闭和重绘窗口。
// 作者：Portal
// 日期：2026-12-05

package onboardstate

// Window 是引导控制器需要的窗口能力，由 shell 的真实窗口或测试替身实现。
type Window interface {
	// Close 关闭引导窗口；关闭后的持久化与主窗口协调由 shell 负责。
	Close()
	// Invalidate 请求重绘引导窗口。
	Invalidate()
}

// Controller 持有当前步骤与可选的引导窗口引用。
type Controller struct {
	step int    // 当前步骤（0 起始）
	win  Window // 已打开的引导窗口；nil 表示未打开
}

// NewController 创建从第一步开始的引导控制器。
//
// 返回：步骤为 0、尚未绑定窗口的控制器。
func NewController() *Controller { return &Controller{} }

// Step 返回当前步骤序号。
//
// 返回：当前步骤（0 起始）。
func (c *Controller) Step() int { return c.step }

// Reset 回到第一步；创建或重放引导窗口时调用。
func (c *Controller) Reset() { c.step = 0 }

// Bind 绑定当前引导窗口。
//
// 参数：
//   - win：窗口实现；窗口关闭后由 Unbind 解除引用。
func (c *Controller) Bind(win Window) { c.win = win }

// Unbind 解除窗口引用；窗口关闭回调中调用。
func (c *Controller) Unbind() { c.win = nil }

// Invalidate 请求重绘已打开的引导窗口；未绑定时忽略。
func (c *Controller) Invalidate() {
	if c.win != nil {
		c.win.Invalidate()
	}
}

// Next 前进一步；已在最后一步时保持不变。
//
// 返回：推进后的步骤；调用方可据此判断是否应完成引导。
func (c *Controller) Next() int {
	c.step = Next(c.step)
	return c.step
}

// Prev 回退一步；已在第一步时保持不变。
func (c *Controller) Prev() { c.step = Prev(c.step) }

// IsLast 报告当前是否处于最后一步。
//
// 返回：最后一步时为 true。
func (c *Controller) IsLast() bool { return IsLast(c.step) }

// Close 请求关闭已打开的引导窗口；未绑定时不执行任何操作。
func (c *Controller) Close() {
	if c.win != nil {
		c.win.Close()
	}
}
