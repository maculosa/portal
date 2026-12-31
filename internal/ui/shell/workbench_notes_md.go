// 文件：internal/ui/shell/workbench_notes_md.go
// 功能：笔记页与概览备注的 Markdown 预览：主题选项缓存、渲染视图、空正文提示、
//       编辑 / 预览切换、按光标位置定位预览以及链接（网页 / 邮件 / 页内锚点）的
//       安全打开。渲染复用 mygo 内置 ui/markdown（CommonMark + GFM），共享能力在 ui/widget。
// 作者：Portal
// 日期：2026-12-29

package shell

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"cc.banmao.portal/portal/internal/platform/dock"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/widget"
	"cc.banmao.portal/portal/internal/ui/workstate"
)

// noteEmptyPreviewText 是笔记预览态下正文为空时显示的一行提示。
const noteEmptyPreviewText = "这条笔记还没有正文，切回编辑写点什么"

// noteOverviewEmptyPreviewText 是概览备注预览态下备注为空时显示的一行提示。
const noteOverviewEmptyPreviewText = "还没有备注，切回编辑写点什么"

// toggleNoteMode 切换笔记的编辑 / Markdown 预览模式。切进预览前先落盘草稿
// （保存失败不阻断，错误由现有 toast 与页头「未保存」反馈），并按正文光标所在
// 块记录滚动目标；模式只存在内存里。
//
// 参数：
//   - c：当前帧上下文。
func (a *App) toggleNoteMode(c *ui.Context) {
	st := &a.workCtl.Notes
	if st.Mode == workstate.NoteModeEdit {
		a.saveNoteDraft()
		st.Mode = workstate.NoteModePreview
		// 正文里编辑过（记下了光标）才按光标所在块定位；否则从顶部看起。
		st.PreviewAnchor = 0
		if st.Caret > 0 {
			st.PreviewAnchor = widget.MarkdownCaretBlock(st.Body, st.Caret)
		}
	} else {
		st.Mode = workstate.NoteModeEdit
	}
	st.ModeFocus = true
	a.invalidate()
}

// noteMDOptions 返回预览用的 Markdown 选项：按当前主题与 Markdown 显示设置缓存，
// 二者不变时复用同一份，让预览视图保留段落解析缓存；GFM 扩展、data: 内嵌图片、
// HTML 块安全渲染与锚点定位由 widget.NewMarkdownOptionsWith 统一提供。
// 笔记页与概览备注共用这一份；设置页改动 Markdown 设置后下次渲染即重建。
//
// 参数：
//   - c：当前帧上下文。
//
// 返回：可交给 markdown.View 的选项。
func (a *App) noteMDOptions(c *ui.Context) *markdown.Options {
	t := *c.Theme()
	style := a.store.Settings().Markdown
	if a.noteMD != nil && a.noteMDTheme == t && a.noteMDStyle == style {
		return a.noteMD
	}
	a.noteMDTheme = t
	a.noteMDStyle = style
	a.noteMD = widget.NewMarkdownOptionsWith(c.Theme(), style, a.openNoteLink)
	return a.noteMD
}

// noteMarkdownView 在预览区渲染 Markdown 正文；正文为空时显示一行灰色提示。
// anchor 是这一次要滚到的锚点（空串表示不定位）；jump 为真且 anchor 非空时强制
// 再滚一次（切进预览、重复点同一位置的定位）。链接点击产生的页内锚点由
// noteLinkAnchor 暂存，优先于传入的 anchor 并在此消费。
//
// 参数：
//   - c：当前帧上下文；
//   - body：Markdown 原文；
//   - anchor：滚动锚点（带回车前缀 # 或 portal-caret-N 块锚点）；
//   - jump：是否强制重滚一次。
func (a *App) noteMarkdownView(c *ui.Context, body, anchor string, jump bool) {
	a.noteMarkdownBody(c, body, noteEmptyPreviewText, anchor, jump)
}

// noteOverviewMarkdown 在概览备注卡片里渲染只读 Markdown；备注为空时显示概览专用的占位提示。
// 页内锚点与链接点击的消费方式与笔记页预览一致。
//
// 参数：
//   - c：当前帧上下文；
//   - text：备注原文。
func (a *App) noteOverviewMarkdown(c *ui.Context, text string) {
	a.noteMarkdownBody(c, text, noteOverviewEmptyPreviewText, "", false)
}

// noteMarkdownBody 是笔记页与概览备注共用的预览渲染：空正文显示 emptyText 占位，
// 否则用缓存的 Markdown 选项渲染并按 anchor / jump 滚动定位。
//
// 参数：
//   - c：当前帧上下文；
//   - body：Markdown 原文；
//   - emptyText：正文为空时的占位提示；
//   - anchor：滚动锚点（带着 # 前缀或 portal-caret-N 块锚点）；
//   - jump：是否强制重滚一次。
func (a *App) noteMarkdownBody(c *ui.Context, body, emptyText, anchor string, jump bool) {
	md := a.noteMDOptions(c)
	if strings.TrimSpace(body) == "" {
		a.noteLinkAnchor = ""
		md.Anchor = ""
		ui.Text(c, emptyText).FontSize(design.FontBody).
			TextColor(design.GraphiteText3()).TextAlign(ui.Start)
		return
	}
	if a.noteLinkAnchor != "" {
		anchor, jump = a.noteLinkAnchor, true
		a.noteLinkAnchor = ""
	}
	if md.Anchor != anchor {
		md.Anchor = anchor
	}
	if jump && anchor != "" {
		md.AnchorVersion++
	}
	markdown.View(c, body, md)
}

// openNoteLink 处理预览里点击的链接：网页（http/https）经 App 打开通道交给系统
// 浏览器；mailto: 交给系统邮件客户端（同样经 App.opener，失败给 toast）；页内
// #锚点 记下，下一帧由内层视图按标题 slug 滚动；其它协议（javascript:、file:、
// 相对路径等）一律忽略，不打开外部程序。
//
// 参数：
//   - dest：链接目标地址。
func (a *App) openNoteLink(dest string) {
	if strings.HasPrefix(dest, "#") {
		if len(dest) > 1 {
			a.noteLinkAnchor = dest
			a.invalidate()
		}
		return
	}
	if !ui.SafeToOpen(dest) {
		return
	}
	if isWebURL(dest) {
		a.openIn(dock.KindURL, dest)
		return
	}
	if isMailtoURL(dest) {
		if err := a.opener.Open(dock.KindURL, dest); err != nil {
			a.notifyError("打开失败：" + err.Error())
		}
	}
}

// isMailtoURL 判断地址是否是 mailto: 链接（忽略大小写与首尾空白）。
//
// 参数：
//   - url：待判断的地址。
//
// 返回：mailto: 链接时为 true。
func isMailtoURL(url string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(url)), "mailto:")
}
