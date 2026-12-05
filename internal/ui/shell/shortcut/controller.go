// 文件：controller.go
// 功能：快捷键的会话状态、生效键位缓存、录制/重置规则与设置行数据。
// 作者：Portal
// 日期：2026-11-10

package shortcut

import "github.com/egoist/mygo/ui"

// Binding 是一个生效键位。
type Binding struct {
	Mods ui.Modifiers // 修饰键
	Key  ui.Key       // 主键
}

// Host 是控制器依赖的持久化能力，由 ui/shell 的 App 实现。
type Host interface {
	// ShortcutOf 返回动作的自定义键位文本；空表示沿用默认。
	ShortcutOf(id string) string
	// SetShortcut 写入动作的自定义键位文本（空表示清除自定义）。
	SetShortcut(id, value string)
}

// SettingsRow 是设置页使用的一条快捷键只读快照。
type SettingsRow struct {
	ID          string // 动作 ID
	Label       string // 动作名称
	Description string // 功能说明
	Keys        string // 当前键位的显示文本
	Custom      bool   // 是否有自定义项
	Recording   bool   // 是否正在录制
}

// SettingsGroup 是设置页的一个快捷键分组。
type SettingsGroup struct {
	Title string        // 分组名称
	Rows  []SettingsRow // 组内动作
}

// CaptureResult 描述一次录制输入的处理结果。
type CaptureResult struct {
	Handled bool   // 是否消费了输入事件
	Message string // 需要显示的设置提示；空表示不提示
	Error   bool   // Message 是否为错误提示
}

// Controller 持有录制状态与生效键位缓存。
type Controller struct {
	host   Host               // 持久化能力
	record string             // 正在录制的动作 ID；空表示没有在录制
	cache  map[string]Binding // 生效键位缓存；nil 表示需要重算
}

// NewController 创建控制器。
//
// 参数：
//   - host：键位持久化实现，通常为 *App。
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
	m := make(map[string]Binding, len(Actions()))
	for _, act := range Actions() {
		b := Binding{Mods: act.Mods, Key: act.Key}
		if s := c.host.ShortcutOf(act.ID); s != "" {
			if mods, key, ok := ParseBinding(s); ok {
				b = Binding{Mods: mods & AcceptableMods, Key: key}
			}
		}
		m[act.ID] = b
	}
	c.cache = m
	return m
}

// Binding 返回某动作当前生效的键位；未知动作返回 false。
//
// 参数：
//   - id：动作 ID。
//
// 返回：生效键位；动作是否存在。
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

// Record 校验并保存一次录制结果；与默认键位一致时清除自定义项。
//
// 参数：
//   - id：动作 ID；
//   - mods：输入修饰键；
//   - key：输入主键。
//
// 返回：动作定义；why 非空表示校验失败且未写入。
func (c *Controller) Record(id string, mods ui.Modifiers, key ui.Key) (act Action, why string) {
	mods, why = ValidateRecord(id, mods, key, c.Keymap())
	if why != "" {
		return Action{}, why
	}
	act, _ = ActionOf(id)
	if mods == act.Mods && key == act.Key {
		c.host.SetShortcut(id, "")
	} else {
		c.host.SetShortcut(id, FormatBinding(mods, key))
	}
	c.Invalidate()
	return act, ""
}

// Capture 处理录制中的一次按键：Esc 取消，其余按键尝试保存。
//
// 参数：
//   - ev：输入事件；只处理 InputKeyDown。
//
// 返回：是否消费事件，以及需要由 shell 显示的提示。
func (c *Controller) Capture(ev ui.InputEvent) CaptureResult {
	if c.record == "" || ev.Kind != ui.InputKeyDown {
		return CaptureResult{}
	}
	id := c.record
	if ev.Key == ui.KeyEscape && ev.Mods&AcceptableMods == 0 {
		c.StopRecord()
		return CaptureResult{Handled: true, Message: "已取消录制"}
	}
	act, why := c.Record(id, ev.Mods, ev.Key)
	if why != "" {
		return CaptureResult{Handled: true, Message: why, Error: true}
	}
	b, _ := c.Binding(id)
	c.StopRecord()
	return CaptureResult{
		Handled: true,
		Message: "「" + act.Label + "」已改为 " + BindingLabel(b.Mods, b.Key),
	}
}

// ResetAction 把单个动作恢复默认键位；默认键位与同组其它动作冲突时拒绝。
//
// 参数：
//   - id：动作 ID。
//
// 返回：成功或失败提示；unknown 表示动作不存在且不应提示。
func (c *Controller) ResetAction(id string) (message string, failure string, unknown bool) {
	act, ok := ActionOf(id)
	if !ok {
		return "", "", true
	}
	for _, other := range Actions() {
		if other.ID == id || other.Group != act.Group {
			continue
		}
		b := c.Keymap()[other.ID]
		if b.Mods == act.Mods && b.Key == act.Key {
			return "", "与「" + other.Label + "」冲突，请先修改它再恢复默认", false
		}
	}
	c.host.SetShortcut(id, "")
	c.Invalidate()
	return "「" + act.Label + "」已恢复默认：" + BindingLabel(act.Mods, act.Key), "", false
}

// HasCustom 判断是否存在任何自定义键位。
//
// 返回：至少一个动作有非空持久化文本时为 true。
func (c *Controller) HasCustom() bool {
	for _, act := range Actions() {
		if c.host.ShortcutOf(act.ID) != "" {
			return true
		}
	}
	return false
}

// ResetAll 清空全部自定义键位并使缓存失效。
func (c *Controller) ResetAll() {
	for _, act := range Actions() {
		c.host.SetShortcut(act.ID, "")
	}
	c.Invalidate()
}

// SettingsGroups 按固定分组生成设置页快照。
//
// 返回：包含空分组在内的全部快捷键分组。
func (c *Controller) SettingsGroups() []SettingsGroup {
	order := GroupOrder()
	groups := make([]SettingsGroup, 0, len(order))
	byGroup := make(map[string]int, len(order))
	for _, group := range order {
		byGroup[group] = len(groups)
		groups = append(groups, SettingsGroup{Title: group})
	}
	for _, act := range Actions() {
		i, ok := byGroup[act.Group]
		if !ok {
			continue
		}
		b, _ := c.Binding(act.ID)
		groups[i].Rows = append(groups[i].Rows, SettingsRow{
			ID:          act.ID,
			Label:       act.Label,
			Description: act.Description,
			Keys:        BindingLabel(b.Mods, b.Key),
			Custom:      c.host.ShortcutOf(act.ID) != "",
			Recording:   c.record == act.ID,
		})
	}
	return groups
}
