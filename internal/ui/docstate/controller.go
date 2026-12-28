// 文件：controller.go
// 功能：文档页的处理器：扫描文件、打开/切换文件、草稿防抖保存、冲突处理、
//       重载与退出前落盘。进程内的异步回写与代号控制都收敛在这里，页面只读取 State。
// 作者：Portal
// 日期：2026-11-09

package docstate

import (
	"cc.banmao.portal/portal/internal/domain"
	"errors"
	"os"
	"time"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/platform/docs"
)

// SaveDebounce 是草稿停止输入后落盘的等待时间（与备注一致）。
const SaveDebounce = 500 * time.Millisecond

// Host 是控制器依赖的宿主能力。由 ui/shell 的 App 实现。
type Host interface {
	// AsyncRun 在后台执行 work，完成（或失败）后在主线程调用 apply。
	AsyncRun(work func() error, apply func(error))
	// Invalidate 请求窗口重绘。
	Invalidate()
	// Projects 返回全部项目的只读视图（正文索引构建用）。
	Projects() []domain.Project
	// ProjectPath 返回项目在磁盘上的目录；项目不存在时 ok 为 false。
	ProjectPath(id string) (path string, ok bool)
	// DocReader 返回文档扫描与读写句柄。
	DocReader() docs.DocReader
	// NotifySuccess 以成功样式提示一条消息。
	NotifySuccess(msg string)
	// NotifyWarn 以警告样式提示一条消息。
	NotifyWarn(msg string)
	// NotifyError 以错误样式提示一条消息。
	NotifyError(msg string)
	// AskConfirm 弹出二次确认；用户确认后执行 onOK。
	AskConfirm(title, message, okLabel string, onOK func())
}

// Controller 管理各项目的文档页状态与读写流程。
type Controller struct {
	host      Host              // 宿主能力
	states    map[string]*State // 项目 ID → 文档页状态
	search    SearchState       // 全局正文索引（命令面板按内容检索）
	searchGen uint64            // 索引代号：失效后自增，用于丢弃仍在后台的旧索引结果
}

// NewController 创建控制器。
//
// 参数：
//   - host：宿主能力实现，通常为 *App。
//
// 返回：初始化完成的控制器。
func NewController(host Host) *Controller {
	return &Controller{host: host, states: map[string]*State{}}
}

// StateOf 返回项目的文档页状态，必要时创建。
//
// 参数：
//   - id：项目 ID。
//
// 返回：该项目在文档页的状态。
func (c *Controller) StateOf(id string) *State {
	if s := c.states[id]; s != nil {
		return s
	}
	s := &State{Mode: ModePreview} // 打开文档页先看渲染效果
	c.states[id] = s
	return s
}

// Forget 释放项目的文档页状态（项目被移除时调用）。
//
// 参数：
//   - id：项目 ID。
func (c *Controller) Forget(id string) {
	delete(c.states, id)
}

// Reset 清空全部项目的状态（从云端恢复后调用）。
func (c *Controller) Reset() {
	c.states = map[string]*State{}
}

// Len 返回当前缓存了状态的项目数（仅用于诊断与测试）。
func (c *Controller) Len() int {
	return len(c.states)
}

// EnsureLoaded 首次进入文档页时扫描一次文件列表。
//
// 参数：
//   - id：项目 ID。
func (c *Controller) EnsureLoaded(id string) {
	if c.StateOf(id).Loaded {
		return
	}
	c.Scan(id)
}

// Scan 在后台扫描项目里的 Markdown 文件，结果回主线程写状态。
//
// 参数：
//   - id：项目 ID。
func (c *Controller) Scan(id string) {
	path, ok := c.host.ProjectPath(id)
	if !ok {
		return
	}
	var excludes []string
	for _, p := range c.host.Projects() {
		if p.ID == id {
			excludes = p.DocExcludeDirs
			break
		}
	}
	s := c.StateOf(id)
	s.Loaded = true
	var found []docs.Doc
	var err error
	c.host.AsyncRun(func() error {
		found, err = docs.ListWithExcludes(c.host.DocReader(), path, excludes)
		return nil
	}, func(error) {
		if err != nil {
			s.Missing = errors.Is(err, os.ErrNotExist)
			s.ListErr = "扫描失败：" + err.Error()
			return
		}
		s.Missing = false
		s.ListErr = ""
		s.Docs = found
	})
}

// RefreshExclusions 在项目文档排除目录规则变更后刷新文档页与正文索引：
// 失效正文搜索索引并立即重新扫描该项目的文件列表（被排除文件的当前选中态保留，列表自然不含它）。
//
// 参数：
//   - projectID：项目 ID。
func (c *Controller) RefreshExclusions(projectID string) {
	c.InvalidateSearch()
	s := c.StateOf(projectID)
	s.Loaded = false
	c.Scan(projectID)
	c.host.Invalidate()
}

// AskReload 重新读取当前文档：有未保存改动时先确认（放弃草稿不可逆）；
// 冲突态（外部已改动）下重载本就是解决手段，直接执行。
//
// 参数：
//   - id：项目 ID。
func (c *Controller) AskReload(id string) {
	s := c.StateOf(id)
	if !s.Dirty || s.Conflict {
		c.Reload(id)
		return
	}
	c.host.AskConfirm("重新加载", "会放弃未保存的改动并重新读取文件。", "放弃并重载", func() {
		c.Reload(id)
	})
}

// Reload 重新扫描文件列表并重读当前文件（工具行的「重新加载」）。
// 未保存的草稿会先被放弃：这里读的就是磁盘上的版本。
//
// 参数：
//   - id：项目 ID。
func (c *Controller) Reload(id string) {
	s := c.StateOf(id)
	if s.Dirty && !s.Conflict {
		c.host.NotifySuccess("已放弃未保存的改动并重新读取")
	}
	rel := s.Selected
	c.Scan(id)
	if rel != "" {
		c.Open(id, rel)
	}
}

// Open 打开一个文件：先把状态清成「读取中」，读完填入内容与基线指纹。
//
// 参数：
//   - projectID：项目 ID；
//   - rel：相对项目根的文件路径。
func (c *Controller) Open(projectID, rel string) {
	path, ok := c.host.ProjectPath(projectID)
	if !ok {
		return
	}
	s := c.StateOf(projectID)
	s.seq++
	seq := s.seq
	s.Selected = rel
	s.File = docs.DocFile{}
	s.Draft, s.seen = "", ""
	s.Loading, s.Dirty, s.Saving, s.Conflict = true, false, false, false
	s.OpenErr, s.SaveErr = "", ""
	var file docs.DocFile
	var err error
	c.host.AsyncRun(func() error {
		file, err = c.host.DocReader().Read(path, rel)
		return nil
	}, func(error) {
		if s.seq != seq {
			return // 已经切到别的文件了
		}
		s.Loading = false
		if err != nil {
			s.OpenErr = openError(err)
			if errors.Is(err, os.ErrNotExist) {
				c.Scan(projectID) // 文件没了，刷新列表
			}
			return
		}
		s.File = file
		s.Draft, s.seen = file.Content, file.Content
	})
}

// Pick 选中一个文件：先处理掉当前未保存的草稿，再读取新文件。
//
// 参数：
//   - projectID：项目 ID；
//   - rel：相对项目根的文件路径。
func (c *Controller) Pick(projectID, rel string) {
	s := c.StateOf(projectID)
	if s.Selected == rel {
		return
	}
	c.Flush(projectID)
	if s.Dirty && s.Conflict {
		// 有冲突时不写盘也不留着草稿，避免误以为改动还在
		c.host.NotifySuccess("已放弃未保存的改动：" + s.Selected + "（磁盘版本较新）")
	}
	c.Open(projectID, rel)
}

// TrackDraft 维护编辑草稿：输入停止 SaveDebounce 或编辑器失焦后落盘。
//
// 参数：
//   - c：界面上下文，用于延迟再要一帧；
//   - projectID：项目 ID；
//   - area：编辑区元素，用于判断是否失焦。
func (c *Controller) TrackDraft(ctx *ui.Context, projectID string, area ui.Element) {
	s := c.StateOf(projectID)
	if s.Draft != s.seen {
		s.seen = s.Draft
		s.at = time.Now()
		s.Dirty = true
	}
	if !s.Dirty || s.Conflict || s.OpenErr != "" {
		return
	}
	blurred := !area.Focused()
	switch {
	case blurred:
		c.Flush(projectID)
	case time.Since(s.at) >= SaveDebounce:
		c.Flush(projectID)
	default:
		ctx.After(SaveDebounce) // 到点后再要一帧，触发上面的保存
	}
}

// Flush 把未保存的草稿写回磁盘：指纹对不上就转为冲突状态，不覆盖外部改动。
// 判断依据是草稿与已读入内容是否一致，Dirty 只用于显示。
//
// 参数：
//   - projectID：项目 ID。
func (c *Controller) Flush(projectID string) {
	s := c.StateOf(projectID)
	if s.Saving || s.Conflict || s.Selected == "" || s.OpenErr != "" || s.Draft == s.File.Content {
		return
	}
	path, ok := c.host.ProjectPath(projectID)
	if !ok {
		return
	}
	root, rel, text, base := path, s.Selected, s.Draft, s.File.Stamp
	s.Saving = true
	var stamp docs.DocStamp
	var werr error
	c.host.AsyncRun(func() error {
		stamp, werr = c.host.DocReader().Write(root, rel, text, base)
		return nil
	}, func(error) {
		s.Saving = false
		if s.Selected != rel {
			// 保存期间已经切走：磁盘上的结果仍然有效，只是不再影响当前文件的状态
			if werr != nil {
				c.host.NotifyError("「" + rel + "」的保存未完成：" + writeError(werr))
			}
			return
		}
		switch {
		case werr == nil:
			s.File.Content, s.File.Stamp = text, stamp
			s.Dirty, s.SaveErr = false, ""
			c.InvalidateSearch() // 正文变了，下次搜索重建索引
		case errors.Is(werr, docs.ErrDocChanged):
			s.Conflict = true
			c.host.NotifyWarn("磁盘上的文件已被外部修改，暂未保存")
		default:
			s.SaveErr = writeError(werr)
			c.host.NotifyError("保存失败：" + s.SaveErr)
		}
	})
}

// Overwrite 用当前草稿覆盖磁盘版本（冲突提示里的「覆盖」）。
//
// 参数：
//   - projectID：项目 ID。
func (c *Controller) Overwrite(projectID string) {
	s := c.StateOf(projectID)
	if s.Selected == "" || !s.Conflict || s.OpenErr != "" {
		return
	}
	path, ok := c.host.ProjectPath(projectID)
	if !ok {
		return
	}
	root, rel, text := path, s.Selected, s.Draft
	s.Saving = true
	var stamp docs.DocStamp
	var werr error
	c.host.AsyncRun(func() error {
		stamp, werr = c.host.DocReader().WriteForce(root, rel, text)
		return nil
	}, func(error) {
		s.Saving = false
		if s.Selected != rel {
			if werr != nil {
				c.host.NotifyError("「" + rel + "」的覆盖未完成：" + writeError(werr))
			}
			return
		}
		if werr != nil {
			s.SaveErr = writeError(werr)
			c.host.NotifyError("覆盖失败：" + s.SaveErr)
			return
		}
		s.File.Stamp = stamp
		s.Conflict, s.Dirty, s.SaveErr = false, false, ""
		c.InvalidateSearch() // 正文变了，下次搜索重建索引
	})
}

// FlushAll 退出前把未保存的草稿同步落盘。
// 同步执行是必要的：退出时窗口已在收尾，异步回调可能不再被执行；
// 磁盘已被外部修改的文件不动，避免覆盖别人的改动。
func (c *Controller) FlushAll() {
	for id, s := range c.states {
		if s.Conflict || s.Selected == "" || s.OpenErr != "" || s.Draft == s.File.Content {
			continue
		}
		path, ok := c.host.ProjectPath(id)
		if !ok {
			continue
		}
		if _, err := c.host.DocReader().Write(path, s.Selected, s.Draft, s.File.Stamp); err == nil {
			s.File.Content, s.Dirty = s.Draft, false
		}
	}
}

// openError 把读取失败翻译成给用户看的说明。
//
// 参数：
//   - err：读取失败的原因。
//
// 返回：适合直接展示的中文说明。
func openError(err error) string {
	switch {
	case errors.Is(err, docs.ErrDocTooLarge):
		return "文件超过 1 MiB，建议用编辑器打开"
	case errors.Is(err, os.ErrNotExist):
		return "文件不存在，可能已被移动或删除"
	default:
		return "读取失败：" + err.Error()
	}
}

// writeError 把写入失败翻译成给用户看的说明。
//
// 参数：
//   - err：写入失败的原因。
//
// 返回：适合直接展示的中文说明。
func writeError(err error) string {
	switch {
	case errors.Is(err, docs.ErrDocTooLarge):
		return "内容超过 1 MiB，未写入"
	case errors.Is(err, os.ErrNotExist):
		return "文件不存在，可能已被移动或删除"
	default:
		return err.Error()
	}
}
