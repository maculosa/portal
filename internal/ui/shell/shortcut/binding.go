// 文件：internal/ui/shell/shortcut/binding.go
// 功能：快捷键键表、持久化文本解析、界面显示和录制合法性校验。
// 作者：Portal
// 日期：2026-12-05

package shortcut

import (
	"runtime"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// keyName 是主键的持久化 token 与界面显示名。
type keyName struct {
	token string
	label string
}

var (
	// keyNames 是可作为主键的键表；表外的键（修饰键本身、未知键）不可录制。
	keyNames = map[ui.Key]keyName{}
	// keyByToken 是持久化文本里主键 token 的反查表。
	keyByToken = map[string]ui.Key{}
)

// 字母键、数字键、功能键：显式列出键常量，不依赖枚举算术。
var (
	letterKeys = []ui.Key{
		ui.KeyA, ui.KeyB, ui.KeyC, ui.KeyD, ui.KeyE, ui.KeyF, ui.KeyG, ui.KeyH, ui.KeyI, ui.KeyJ,
		ui.KeyK, ui.KeyL, ui.KeyM, ui.KeyN, ui.KeyO, ui.KeyP, ui.KeyQ, ui.KeyR, ui.KeyS, ui.KeyT,
		ui.KeyU, ui.KeyV, ui.KeyW, ui.KeyX, ui.KeyY, ui.KeyZ,
	}
	digitKeys = []ui.Key{ui.Key0, ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6, ui.Key7, ui.Key8, ui.Key9}
	fKeys     = []ui.Key{
		ui.KeyF1, ui.KeyF2, ui.KeyF3, ui.KeyF4, ui.KeyF5, ui.KeyF6,
		ui.KeyF7, ui.KeyF8, ui.KeyF9, ui.KeyF10, ui.KeyF11, ui.KeyF12,
	}
)

func init() {
	add := func(key ui.Key, token, label string) {
		keyNames[key] = keyName{token, label}
		keyByToken[token] = key
	}
	for i, key := range letterKeys {
		ch := string(rune('a' + i))
		add(key, ch, strings.ToUpper(ch))
	}
	for i, key := range digitKeys {
		add(key, strconv.Itoa(i), strconv.Itoa(i))
	}
	for i, key := range fKeys {
		add(key, "f"+strconv.Itoa(i+1), "F"+strconv.Itoa(i+1))
	}
	for _, p := range []struct {
		key          ui.Key
		token, label string
	}{
		{ui.KeyComma, "comma", ","},
		{ui.KeyPeriod, "period", "."},
		{ui.KeySlash, "slash", "/"},
		{ui.KeySemicolon, "semicolon", ";"},
		{ui.KeyQuote, "quote", "'"},
		{ui.KeyBracketLeft, "bracketleft", "["},
		{ui.KeyBracketRight, "bracketright", "]"},
		{ui.KeyBackslash, "backslash", "\\"},
		{ui.KeyBackquote, "backquote", "`"},
		{ui.KeyMinus, "minus", "-"},
		{ui.KeyEqual, "equal", "="},
		{ui.KeyEnter, "enter", "↩"},
		{ui.KeyEscape, "escape", "Esc"},
		{ui.KeySpace, "space", "空格"},
		{ui.KeyTab, "tab", "⇥"},
		{ui.KeyBackspace, "backspace", "⌫"},
		{ui.KeyDelete, "delete", "⌦"},
		{ui.KeyLeft, "left", "←"},
		{ui.KeyRight, "right", "→"},
		{ui.KeyUp, "up", "↑"},
		{ui.KeyDown, "down", "↓"},
		{ui.KeyHome, "home", "↖"},
		{ui.KeyEnd, "end", "↘"},
		{ui.KeyPageUp, "pageup", "⇞"},
		{ui.KeyPageDown, "pagedown", "⇟"},
	} {
		add(p.key, p.token, p.label)
	}
}

// modifierForm 描述修饰键的持久化文本与界面显示。
type modifierForm struct {
	bit   ui.Modifiers
	token string
	label string
}

// modifierForms 按固定顺序列出修饰键，避免同一键位写出两种文本。
// 非 macOS 上 ui.Cmd 与 ui.Ctrl 是同一个键，只保留 cmd 一项。
var modifierForms = buildModifierForms()

// buildModifierForms 按平台构造修饰键表。
func buildModifierForms() []modifierForm {
	forms := []modifierForm{
		{ui.Cmd, "cmd", ModifierLabel("⌘", "Ctrl+")},
		{ui.Alt, "alt", ModifierLabel("⌥", "Alt+")},
	}
	if ui.Cmd != ui.Ctrl {
		forms = append(forms, modifierForm{ui.Ctrl, "ctrl", ModifierLabel("⌃", "Ctrl+")})
	}
	return append(forms, modifierForm{ui.Shift, "shift", ModifierLabel("⇧", "Shift+")})
}

// ModifierLabel 按平台选择修饰键的界面写法。
//
// 参数：
//   - mac：macOS 显示文本；
//   - other：其他平台显示文本。
//
// 返回：当前平台应使用的文本。
func ModifierLabel(mac, other string) string {
	if runtime.GOOS == "darwin" {
		return mac
	}
	return other
}

// ModifierNamesHint 返回录制提示里可用的修饰键名称。
//
// 返回：当前平台的主修饰键提示。
func ModifierNamesHint() string {
	if runtime.GOOS == "darwin" {
		return "⌘、⌥ 或 ⌃"
	}
	return "Ctrl 或 Alt"
}

// AcceptableMods 是允许出现在自定义键位里的修饰键掩码，CapsLock 等位数会被忽略。
var AcceptableMods = ui.Cmd | ui.Alt | ui.Ctrl | ui.Shift

// FormatBinding 把键位编码成持久化文本。
//
// 参数：
//   - mods：修饰键；
//   - key：主键。
//
// 返回：如 "cmd+shift+c" 的文本；主键不可持久化时返回空串。
func FormatBinding(mods ui.Modifiers, key ui.Key) string {
	name, ok := keyNames[key]
	if !ok {
		return ""
	}
	parts := make([]string, 0, len(modifierForms)+1)
	for _, m := range modifierForms {
		if mods&m.bit != 0 {
			parts = append(parts, m.token)
		}
	}
	parts = append(parts, name.token)
	return strings.Join(parts, "+")
}

// ParseBinding 解析持久化文本。
//
// 参数：
//   - s：持久化文本。
//
// 返回：
//   - mods：修饰键；
//   - key：主键；
//   - ok：至少一个修饰键、修饰键不重复且主键在键表中时为 true。
func ParseBinding(s string) (mods ui.Modifiers, key ui.Key, ok bool) {
	parts := strings.Split(s, "+")
	if len(parts) < 2 {
		return 0, 0, false
	}
	for _, part := range parts[:len(parts)-1] {
		recognized := false
		for _, m := range modifierForms {
			if m.token != part {
				continue
			}
			if mods&m.bit != 0 {
				return 0, 0, false
			}
			mods |= m.bit
			recognized = true
			break
		}
		if !recognized {
			return 0, 0, false
		}
	}
	key, ok = keyByToken[parts[len(parts)-1]]
	if !ok {
		return 0, 0, false
	}
	return mods, key, true
}

// BindingLabel 返回键位的界面显示文本。
//
// 参数：
//   - mods：修饰键；
//   - key：主键。
//
// 返回：如 macOS 的 ⌘⇧C；未知主键显示 "?"。
func BindingLabel(mods ui.Modifiers, key ui.Key) string {
	var b strings.Builder
	for _, m := range modifierForms {
		if mods&m.bit != 0 {
			b.WriteString(m.label)
		}
	}
	if n, ok := keyNames[key]; ok {
		b.WriteString(n.label)
	} else {
		b.WriteString("?")
	}
	return b.String()
}

// reservedBindings 是不允许自定义到的系统键位。
var reservedBindings = map[string]string{
	"cmd+q": "「退出应用」",
	"cmd+w": "「关闭窗口」",
	"cmd+h": "「隐藏应用」",
	"cmd+m": "「最小化窗口」",
}

// ValidateRecord 校验一次录制输入，但不写入存储。
//
// 参数：
//   - id：正在录制的动作 ID；
//   - mods：输入事件的修饰键；
//   - key：输入事件的主键；
//   - current：当前生效键位表，用于同组冲突检测。
//
// 返回：规范化后的修饰键；why 非空表示不能采用，调用方应保持录制并提示。
func ValidateRecord(id string, mods ui.Modifiers, key ui.Key, current map[string]Binding) (normalized ui.Modifiers, why string) {
	act, ok := ActionOf(id)
	if !ok {
		return 0, "未知的快捷键动作"
	}
	if _, ok := keyNames[key]; !ok {
		return 0, "这个键不能作为快捷键"
	}
	mods &= AcceptableMods
	if mods&(ui.Cmd|ui.Alt|ui.Ctrl) == 0 {
		return mods, "请用 " + ModifierNamesHint() + " 加一个键"
	}
	if reserved, exists := reservedBindings[FormatBinding(mods, key)]; exists {
		return mods, "与系统快捷键冲突：" + reserved
	}
	for _, other := range Actions() {
		if other.ID == id || other.Group != act.Group {
			continue
		}
		b := current[other.ID]
		if b.Mods == mods && b.Key == key {
			return mods, "与「" + other.Label + "」冲突"
		}
	}
	return mods, ""
}
