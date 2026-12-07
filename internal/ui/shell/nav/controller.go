// 文件：controller.go
// 功能：侧栏与模块导航的会话状态：过滤词、分组折叠、粘性模块、模块路径记忆与 ⌘F 聚焦请求。
//       全部是会话级状态，不进入持久化设置。
// 作者：Portal
// 日期：2026-11-10

package nav

// Filters 是各模块侧栏的过滤词。
type Filters struct {
	Project string // 项目侧栏
	Server  string // 服务器侧栏
	Account string // 账号侧栏
}

// Controller 持有侧栏与导航的会话状态。
type Controller struct {
	Filters
	collapsed   map[string]bool   // 各模块侧栏分组的折叠状态（按「模块:分组名」记）
	module      string            // 粘性模块：路由不属于任何模块（如欢迎页）时沿用
	paths       map[string]string // 模块 → 上次停留的路由，供切换模块时回到原处
	searchFocus bool              // 下一帧把焦点交给侧栏过滤框（⌘F）
}

// NewController 创建控制器。
//
// 返回：初始化完成的控制器。
func NewController() *Controller {
	return &Controller{collapsed: map[string]bool{}, paths: map[string]string{}}
}

// Collapsed 返回指定模块分组是否处于折叠状态。
//
// 参数：
//   - title：分组键；项目模块直接使用标题，其他模块使用「模块:分组名」。
//
// 返回：是否折叠。
func (c *Controller) Collapsed(title string) bool {
	return c.collapsed[title]
}

// SetCollapsed 记录指定模块分组的折叠状态。
//
// 参数：
//   - title：分组键；项目模块直接使用标题，其他模块使用「模块:分组名」；
//   - collapsed：是否折叠。
func (c *Controller) SetCollapsed(title string, collapsed bool) {
	if collapsed {
		c.collapsed[title] = true
		return
	}
	delete(c.collapsed, title)
}

// Module 返回粘性模块：路由不属于任何模块时沿用它。
//
// 返回：模块标识；空表示还没有停留过任何模块。
func (c *Controller) Module() string {
	return c.module
}

// SetModule 记录当前模块。
//
// 参数：
//   - id：模块标识。
func (c *Controller) SetModule(id string) {
	c.module = id
}

// Path 返回模块上次停留的路由。
//
// 参数：
//   - id：模块标识。
//
// 返回：路由路径；空表示没有记忆。
func (c *Controller) Path(id string) string {
	return c.paths[id]
}

// RememberPath 记录模块当前停留的路由。
//
// 参数：
//   - id：模块标识；
//   - path：路由路径。
func (c *Controller) RememberPath(id, path string) {
	c.paths[id] = path
}

// Paths 返回全部模块的路径记忆（供诊断与测试读取）。
//
// 返回：模块 → 路由。
func (c *Controller) Paths() map[string]string {
	return c.paths
}

// RequestSearchFocus 请求下一帧把焦点交给当前模块侧栏的过滤框（⌘F）。
func (c *Controller) RequestSearchFocus() {
	c.searchFocus = true
}

// SearchFocusPending 返回是否有待消费的聚焦请求。
//
// 返回：是否有请求。
func (c *Controller) SearchFocusPending() bool {
	return c.searchFocus
}

// ClearSearchFocus 作废聚焦请求（请求只在一帧内有效）。
func (c *Controller) ClearSearchFocus() {
	c.searchFocus = false
}

// Reset 清空全部会话状态（从云端恢复后调用）。
func (c *Controller) Reset() {
	c.Filters = Filters{}
	c.collapsed = map[string]bool{}
	c.module = ""
	c.paths = map[string]string{}
	c.searchFocus = false
}
