// 文件：meta.go
// 功能：Git 页的纯文案归纳：分支标签、空态提示、变更文件统计与上游状态。
//       不依赖 App 与会话状态，便于单测。
// 作者：Portal
// 日期：2026-11-15

package git

import (
	"fmt"

	"cc.banmao.portal/portal/internal/platform/gitx"
	"cc.banmao.portal/portal/internal/ui/gitstate"
)

// currentBranchLabel 返回工具行显示的分支文案。
func currentBranchLabel(s *gitstate.State) string {
	if s.Branch != "" {
		return "分支：" + s.Branch
	}
	for _, b := range s.Branches {
		if b.Current {
			return "分支：" + b.Name
		}
	}
	return "分支：HEAD"
}

// logEmptyHint 返回提交表的空态文案。
func logEmptyHint(s *gitstate.State) string {
	switch {
	case s.Loading:
		return "正在读取…"
	case s.Err != "":
		return "读取失败，可点击刷新重试"
	case s.Query != "":
		return "没有匹配的提交（只过滤已加载的提交）"
	default:
		return "没有提交"
	}
}

// filesSummary 汇总变更文件数量与增删行数。
func filesSummary(files []gitx.FileChange) string {
	adds, dels, binary := 0, 0, 0
	for _, f := range files {
		adds += f.Adds
		dels += f.Dels
		if f.Binary {
			binary++
		}
	}
	summary := fmt.Sprintf("共 %d 个文件 +%d −%d", len(files), adds, dels)
	if binary > 0 {
		summary += fmt.Sprintf("（其中 %d 个二进制）", binary)
	}
	return summary
}

// fileStatText 返回单个文件的行数文案。
func fileStatText(f gitx.FileChange) string {
	if f.Binary {
		return "二进制"
	}
	return fmt.Sprintf("+%d −%d", f.Adds, f.Dels)
}

// branchSummary 把分支的上游状态归纳为一行中文描述（无上游时为空）。
func branchSummary(b gitx.Branch) string {
	switch {
	case b.UpstreamGone:
		return "上游已失效"
	case b.Ahead > 0 && b.Behind > 0:
		return fmt.Sprintf("↑%d ↓%d", b.Ahead, b.Behind)
	case b.Ahead > 0:
		return fmt.Sprintf("↑%d", b.Ahead)
	case b.Behind > 0:
		return fmt.Sprintf("↓%d", b.Behind)
	}
	return ""
}
