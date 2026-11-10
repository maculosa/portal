package shell

import (
	"sync"
	"time"

	"github.com/egoist/mygo"
)

// clipboardClearAfter 是复制密码后自动清空剪贴板的时间。
const clipboardClearAfter = 30 * time.Second

// clipboardAPI 是系统剪贴板的最小接口；测试注入内存实现，不依赖原生剪贴板。
type clipboardAPI interface {
	ReadText() string
	WriteText(text string)
	Clear()
}

// systemClipboard 用 mygo 的剪贴板模块实现生产环境的读写。
type systemClipboard struct{}

// ReadText 返回系统剪贴板的文本。
func (systemClipboard) ReadText() string { return mygo.Clipboard.ReadText() }

// WriteText 把文本写入系统剪贴板。
func (systemClipboard) WriteText(text string) { mygo.Clipboard.WriteText(text) }

// Clear 清空系统剪贴板。
func (systemClipboard) Clear() { mygo.Clipboard.Clear() }

// clipboardGuard 记录本次复制的文本，到期后只在剪贴板内容仍等于记录时清除，
// 避免误清用户随后复制的内容；新复制会替换记录并重置定时器。
type clipboardGuard struct {
	mu    sync.Mutex
	api   clipboardAPI
	after time.Duration // 到期时长；默认 clipboardClearAfter，测试可改
	post  func(func())  // 把到期处理交给主线程；nil 表示直接执行（测试）
	text  string        // 本次复制的文本；空表示没有待清除的内容
	seq   int           // 复制序号：旧定时器的到期回调据此失效
	timer *time.Timer
}

// newClipboardGuard 构造使用系统默认 30 秒时长的守卫。
func newClipboardGuard(api clipboardAPI) *clipboardGuard {
	return &clipboardGuard{api: api, after: clipboardClearAfter}
}

// copy 写入剪贴板并记录；after 后自动清除（内容未被用户改过时）。
func (g *clipboardGuard) copy(text string) {
	if g == nil || g.api == nil {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.timer != nil {
		g.timer.Stop()
		g.timer = nil
	}
	g.seq++
	g.text = text
	seq := g.seq
	g.api.WriteText(text)
	g.timer = time.AfterFunc(g.after, func() {
		// 到期处理放到主线程：系统剪贴板 API 需要主线程，且与复制操作串行，
		// 避免定时器线程持锁等待主线程造成死锁。
		if g.post != nil {
			g.post(func() { g.expire(seq) })
			return
		}
		g.expire(seq)
	})
}

// expire 是定时器到期的处理；seq 已被新复制取代时忽略。
func (g *clipboardGuard) expire(seq int) {
	if g == nil || g.api == nil {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if seq != g.seq {
		return
	}
	g.timer = nil
	if g.api.ReadText() == g.text {
		g.api.Clear()
	}
	g.text = ""
	g.seq++
}

// clearNow 立即清除本次复制的内容（用户改过剪贴板则不动），并取消定时器。
// 锁定密码库、关闭主窗口、退出时调用。
func (g *clipboardGuard) clearNow() {
	if g == nil || g.api == nil {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.timer != nil {
		g.timer.Stop()
		g.timer = nil
	}
	if g.text != "" && g.api.ReadText() == g.text {
		g.api.Clear()
	}
	g.text = ""
	g.seq++ // 让尚未执行的到期回调失效
}

// clipboardText 返回剪贴板当前文本（测试里读注入的假实现）。
func (a *App) clipboardText() string {
	if a.clipboard == nil {
		return ""
	}
	return a.clipboard.ReadText()
}
