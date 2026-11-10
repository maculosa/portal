// 文件：controller.go
// 功能：项目信息的后台探测：结果缓存、进行中标记与过期结果丢弃。
//       页面只读取 State，探测流程收敛在这里。
// 作者：Portal
// 日期：2026-11-10

package probe

import "cc.banmao.portal/portal/internal/platform/dock"

// Host 是控制器依赖的宿主能力。由 ui/shell 的 App 实现，
// 控制器只通过这组能力访问应用，不直接持有 App。
type Host interface {
	// AsyncRun 在后台执行 work，完成（或失败）后在主线程调用 apply。
	AsyncRun(work func() error, apply func(error))
	// Prober 返回项目探测句柄。
	Prober() dock.Prober
	// ProjectPath 返回项目在磁盘上的目录；项目不存在时 ok 为 false。
	ProjectPath(id string) (path string, ok bool)
}

// Controller 管理各项目最近一次的探测结果与进行中的探测。
type Controller struct {
	host    Host                 // 宿主能力
	probes  map[string]dock.Info // 项目 ID → 最近一次探测结果
	probing map[string]bool      // 项目 ID → 探测进行中
	seq     map[string]int       // 项目 ID → 探测代号，用于丢弃过期结果
}

// NewController 创建控制器。
//
// 参数：
//   - host：宿主能力实现，通常为 *App。
//
// 返回：初始化完成的控制器。
func NewController(host Host) *Controller {
	return &Controller{
		host:    host,
		probes:  map[string]dock.Info{},
		probing: map[string]bool{},
		seq:     map[string]int{},
	}
}

// State 返回项目最近一次的探测结果。
//
// 参数：
//   - id：项目 ID。
//
// 返回：
//   - info：最近一次探测结果，found 为 false 时无意义；
//   - found：是否已有结果；
//   - probing：是否正在探测。
func (c *Controller) State(id string) (info dock.Info, found, probing bool) {
	info, found = c.probes[id]
	return info, found, c.probing[id]
}

// Start 在后台探测项目信息，结果回主线程写状态后重绘。
// 同一项目重复触发时以最后一次为准，过期结果会被丢弃。
//
// 参数：
//   - id：项目 ID；项目不存在时直接返回。
func (c *Controller) Start(id string) {
	path, ok := c.host.ProjectPath(id)
	if !ok {
		return
	}
	c.seq[id]++
	seq := c.seq[id]
	c.probing[id] = true

	var info dock.Info
	c.host.AsyncRun(func() error {
		info = c.host.Prober().Probe(path)
		return nil
	}, func(error) {
		if c.seq[id] != seq {
			return // 已有更新的探测在跑，丢弃本次结果
		}
		c.probes[id] = info
		delete(c.probing, id)
	})
}

// Forget 释放项目的探测缓存与代号（项目被移除时调用）。
//
// 参数：
//   - id：项目 ID。
func (c *Controller) Forget(id string) {
	delete(c.probes, id)
	delete(c.probing, id)
	delete(c.seq, id)
}

// Reset 清空全部项目的探测缓存与代号（从云端恢复后调用）。
func (c *Controller) Reset() {
	c.probes = map[string]dock.Info{}
	c.probing = map[string]bool{}
	c.seq = map[string]int{}
}
