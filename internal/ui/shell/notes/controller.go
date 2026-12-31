// 文件：controller.go
// 功能：项目备注的草稿状态：装载、失焦 / 防抖保存与切换前的立即落盘。
// 作者：Portal
// 日期：2026-11-10

package notes

import (
	"time"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
)

// Debounce 是备注停止输入后自动保存的等待时间。
const Debounce = 500 * time.Millisecond

// Host 是控制器依赖的宿主能力。由 ui/shell 的 App 实现，
// 控制器只通过这组能力访问应用，不直接持有 App。
type Host interface {
	// Project 按 ID 返回项目；项目不存在时 ok 为 false。
	Project(id string) (*domain.Project, bool)
	// UpdateNotes 把备注写回项目（不落盘）。
	UpdateNotes(id, text string)
	// PersistNotes 把备注变更落盘。
	PersistNotes()
	// NotesVisible 报告备注区是否在前台：当前项目等于 id 且停在概览页签。
	NotesVisible(id string) bool
}

// Controller 持有当前项目的备注草稿与编辑 / 预览模式。
type Controller struct {
	host    Host      // 宿主能力
	id      string    // 草稿所属的项目 ID
	text    string    // 草稿文本
	seen    string    // 上一帧的草稿文本，用于判断输入何时停下
	edited  bool      // 备注区是否曾获得焦点（用于识别失焦）
	at      time.Time // 草稿最近一次变化的时间（防抖基准）
	preview bool      // 备注卡片是否处于 Markdown 只读预览态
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

// Text 返回草稿文本的地址，供输入框直接绑定读写。
//
// 返回：指向草稿文本的指针。
func (c *Controller) Text() *string {
	return &c.text
}

// Sync 在切换到另一个项目时落盘旧草稿并装载新项目的备注；切换项目后回到编辑态。
//
// 参数：
//   - p：当前显示的项目。
func (c *Controller) Sync(p *domain.Project) {
	if c.id == p.ID {
		return
	}
	c.Flush()
	c.id, c.text, c.seen, c.edited, c.at = p.ID, p.Notes, p.Notes, false, time.Time{}
	c.preview = false
}

// Preview 报告备注卡片是否处于 Markdown 只读预览态。
//
// 返回：预览态为 true，编辑态为 false。
func (c *Controller) Preview() bool { return c.preview }

// SetPreview 切换备注卡片的编辑 / 预览态；进入预览前先落盘草稿，退出预览只改模式。
//
// 参数：
//   - on：true 进入 Markdown 预览，false 回到编辑。
func (c *Controller) SetPreview(on bool) {
	if on {
		c.Flush()
	}
	c.preview = on
}

// Track 维护备注草稿：记录输入停止时间，失焦或静置 Debounce 后落盘。
//
// 参数：
//   - ctx：当前帧上下文，用于在防抖到点后再要一帧；
//   - p：当前项目（已保存的备注）；
//   - area：备注输入框，用于判断焦点。
func (c *Controller) Track(ctx *ui.Context, p *domain.Project, area ui.Element) {
	if c.text != c.seen {
		c.seen = c.text
		c.at = time.Now()
	}
	focused := area.Focused()
	if c.text == p.Notes { // 草稿与已保存内容一致，无需保存
		c.edited = focused
		return
	}

	blurred := c.edited && !focused
	c.edited = focused
	switch {
	case blurred:
		c.save(p)
	case time.Since(c.at) >= Debounce:
		c.save(p)
	default:
		ctx.After(Debounce) // 到点后再要一帧，触发上面的保存
	}
}

// Flush 立即落盘当前备注草稿（切换项目、离开概览页或退出前调用）。
// 草稿与已保存内容一致时不产生写入。
func (c *Controller) Flush() {
	if c.id == "" {
		return
	}
	p, ok := c.host.Project(c.id)
	if !ok || p.Notes == c.text {
		return
	}
	c.save(p)
}

// FlushIfHidden 在备注区不在前台时落盘草稿并回到编辑态（切页签、切项目、回欢迎页）。
func (c *Controller) FlushIfHidden() {
	if c.id == "" || c.host.NotesVisible(c.id) {
		return
	}
	c.Flush()
	c.preview = false
}

// Drop 丢弃指定项目的草稿（项目被移除时调用）。
//
// 参数：
//   - id：项目 ID。
func (c *Controller) Drop(id string) {
	if c.id != id {
		return
	}
	c.clear()
}

// Reset 清空草稿（从云端恢复后调用）。
func (c *Controller) Reset() {
	c.clear()
}

// save 把备注草稿写回项目并落盘。
//
// 参数：
//   - p：草稿所属的项目。
func (c *Controller) save(p *domain.Project) {
	text := c.text
	c.host.UpdateNotes(p.ID, text)
	c.seen = text
	c.host.PersistNotes()
}

// clear 清空草稿状态并回到编辑态。
func (c *Controller) clear() {
	c.id, c.text, c.seen, c.edited, c.at = "", "", "", false, time.Time{}
	c.preview = false
}
