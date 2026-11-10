// 文件：controller.go
// 功能：快捷键的会话状态：录制中的动作与生效键位缓存（自定义改动后重算）。
// 作者：Portal
// 日期：2026-11-10

package shortcut

import "github.com/egoist/mygo/ui"

// Binding 是一个生效键位。
type Binding struct {
	Mods ui.Modifiers // 修饰键
	Key  ui.Key       // 主键
}

// Host 是控制器依赖的宿主能力。由 ui/shell 的 App 实现，
// 控制器只通过这组能力访问应用，不直接持有 App。
type Host interface {
	// ShortcutDefaults 返回全部动作的默认键位（动作 ID → 键位）。
	ShortcutDefaults() map[string]Binding
	// ParseShortcut 解析持久化文本；无法解析时 ok 为 false。
	ParseShortcut(text string) (Binding, bool)
	// ShortcutOf 返回动作的自定义键位文本；空表示沿用默认。
	ShortcutOf(id string) string
	// SetShortcut 写入动作的自定义键位文本（空表示清除自定义）。
	SetShortcut(id, value string)
}

// Controller 持有录制状态与生效键位缓存。
type Controller struct {
	host   Host               // 宿主能力
	record string             // 正在录制的动作 ID；空表示没有在录制
	cache  map[string]Binding // 生效键位缓存；nil 表示需要重算
}

// NewController 创建控制器。
//
// 参数：
//   - host：宿主能力实现，通常为 *App。
//
// 返回：初始化完成的控制器。
func NewController(host Host) *Controller {
	return &Controller{host: host}
}

// Keymap 返回生效键位表：注册表默认值叠加自定义项（无法解析的自定义项回落默认）。
// 结果缓存在控制器上（自定义改动后由 Invalidate 失效），避免每帧重算。
//
// 返回：动作 ID → 生效键位。
func (c *Controller) Keymap() map[string]Binding {
	if c.cache != nil {
		return c.cache
	}
	defaults := c.host.ShortcutDefaults()
	m := make(map[string]Binding, len(defaults))
	for id, def := range defaults {
		b := def
		if s := c.host.ShortcutOf(id); s != "" {
			if custom, ok := c.host.ParseShortcut(s); ok {
				b = custom
			}
		}
		m[id] = b
	}
	c.cache = m
	return m
}

// Binding 返回某动作当前生效的键位；未知动作返回 false。
//
// 参数：
//   - id：动作 ID。
//
// 返回：
//   - 生效键位；
//   - 动作是否存在。
func (c *Controller) Binding(id string) (Binding, bool) {
	b, ok := c.Keymap()[id]
	return b, ok
}

// Invalidate 丢弃生效键位缓存，让下一次 Keymap 重算（自定义改动后调用）。
func (c *Controller) Invalidate() {
	c.cache = nil
}

// Recording 返回正在录制的动作 ID；空表示没有在录制。
//
// 返回：动作 ID 或空串。
func (c *Controller) Recording() string {
	return c.record
}

// StartRecord 进入录制态：此后应用快捷键一律被抑制，按键交给录制处理。
//
// 参数：
//   - id：要录制的动作 ID。
func (c *Controller) StartRecord(id string) {
	c.record = id
}

// StopRecord 结束录制。
func (c *Controller) StopRecord() {
	c.record = ""
}

// Reset 清空录制态与键位缓存（从云端恢复后调用，键位可能已被替换）。
func (c *Controller) Reset() {
	c.record = ""
	c.cache = nil
}
