// 文件：state.go
// 功能：Git 页的状态模型：单个项目的加载状态、可见提交过滤与分节折叠。
//       这里只描述数据与纯逻辑，不依赖 App 与页面构建。
// 作者：Portal
// 日期：2026-11-09

package git

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"portal/internal/platform"
)

// State 是一个项目在 Git 页的加载状态，各项目各自保留。
type State struct {
	Loaded            bool                             // 是否已触发过首次加载
	Branch            string                           // 正在查看的分支；空表示当前 HEAD
	Commits           []platform.Commit                // 已加载的提交，时间倒序
	Branches          []platform.Branch                // 分支列表
	Details           map[string]platform.CommitDetail // 哈希 → 详情缓存
	Selected          string                           // 选中的提交哈希
	Query             string                           // 搜索词（仅本地过滤）
	BranchFilter      string                           // 分支面板的过滤词（名称子串）
	CollapsedSections map[string]bool                  // 分支面板分节的折叠状态（按「本地」「远程」记）
	Loading           bool                             // 正在加载日志与分支
	LoadingMore       bool                             // 正在加载更早的提交
	LoadingDetail     bool                             // 正在加载选中提交的详情
	More              bool                             // 还有更早的提交可加载
	NotRepo           bool                             // 目录不在 git 仓库中
	Empty             bool                             // 仓库还没有提交
	Err               string                           // 最近一次失败的中文描述
	DetailErr         string                           // 详情加载失败的中文描述
	LogRow            int                              // 提交表的选中行（由选中哈希推导，表格回写）
	BranchRow         int                              // 分支列表的选中行
	LogList           ui.ListState                     // 提交表状态（选中与滚动位置）
	BranchList        ui.ListState                     // 分支列表状态
}

// VisibleCommits 返回按搜索词过滤后的提交（只过滤已加载的部分）。
//
// 返回：名称或作者包含搜索词的提交；搜索词为空时返回全部已加载提交。
func (s *State) VisibleCommits() []platform.Commit {
	if s.Query == "" {
		return s.Commits
	}
	query := strings.ToLower(strings.TrimSpace(s.Query))
	var matched []platform.Commit
	for _, c := range s.Commits {
		if strings.Contains(strings.ToLower(c.Subject), query) ||
			strings.Contains(strings.ToLower(c.Author), query) {
			matched = append(matched, c)
		}
	}
	return matched
}

// ToggleSection 切换分支面板某分节（「本地」「远程」）的折叠状态。
//
// 参数：
//   - title：分节标题，取值为「本地」或「远程」。
func (s *State) ToggleSection(title string) {
	if s.CollapsedSections == nil {
		s.CollapsedSections = map[string]bool{}
	}
	s.CollapsedSections[title] = !s.CollapsedSections[title]
}
