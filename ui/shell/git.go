package shell

import (
	"errors"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"portal/internal/platform"
)

// Git 页的加载参数。
const (
	gitPageSize   = 200  // 每次加载的提交条数
	gitMaxCommits = 5000 // 单个项目最多保留的提交数，防止长时间滚动无限累积
)

// gitState 是一个项目在 Git 页的加载状态，各项目各自保留。
type gitState struct {
	loaded            bool                             // 是否已触发过首次加载
	branch            string                           // 正在查看的分支；空表示当前 HEAD
	commits           []platform.Commit                // 已加载的提交，时间倒序
	branches          []platform.Branch                // 分支列表
	details           map[string]platform.CommitDetail // 哈希 → 详情缓存
	selected          string                           // 选中的提交哈希
	query             string                           // 搜索词（仅本地过滤）
	branchFilter      string                           // 分支面板的过滤词（名称子串）
	collapsedSections map[string]bool                  // 分支面板分节的折叠状态（按「本地」「远程」记）
	loading           bool                             // 正在加载日志与分支
	loadingMore       bool                             // 正在加载更早的提交
	loadingDetail     bool                             // 正在加载选中提交的详情
	more              bool                             // 还有更早的提交可加载
	notRepo           bool                             // 目录不在 git 仓库中
	empty             bool                             // 仓库还没有提交
	err               string                           // 最近一次失败的中文描述
	detailErr         string                           // 详情加载失败的中文描述
	logRow            int                              // 提交表的选中行（由选中哈希推导，表格回写）
	branchRow         int                              // 分支列表的选中行
	logList           ui.ListState                     // 提交表状态（选中与滚动位置）
	branchList        ui.ListState                     // 分支列表状态
}

// gitStateOf 返回项目的 Git 状态，必要时创建。
func (a *App) gitStateOf(id string) *gitState {
	if s := a.gitStates[id]; s != nil {
		return s
	}
	s := &gitState{details: map[string]platform.CommitDetail{}}
	a.gitStates[id] = s
	return s
}

// ensureGitLoaded 在首次进入 Git 页时触发加载。
func (a *App) ensureGitLoaded(id string) {
	s := a.gitStateOf(id)
	if s.loaded {
		return
	}
	s.loaded = true
	a.loadGit(id)
}

// loadGit 加载分支列表与当前查看分支的最近一页提交。
// 已有加载在进行时忽略本次调用；过期结果由代号机制丢弃。
func (a *App) loadGit(id string) {
	s := a.gitStateOf(id)
	if s.loading {
		return
	}
	p, ok := a.store.ByID(id)
	if !ok {
		return
	}
	s.loading, s.err = true, ""
	a.gitSeq[id]++
	seq, path, branch := a.gitSeq[id], p.Path, s.branch

	var commits []platform.Commit
	var branches []platform.Branch
	a.asyncRun(func() error {
		var err error
		if commits, err = a.git.Log(path, branch, 0, gitPageSize); err != nil {
			return err
		}
		branches, err = a.git.Branches(path)
		return err
	}, func(err error) {
		if a.gitSeq[id] != seq {
			return // 已有更新的加载，丢弃本次结果
		}
		s.loading = false
		if err != nil {
			a.applyGitError(s, err)
			return
		}
		s.commits = commits
		s.branches = branches
		s.detailErr = ""
		s.notRepo = false
		s.empty = len(commits) == 0 && len(branches) == 0
		s.more = len(commits) == gitPageSize
	})
}

// loadMoreGit 追加更早的提交，直到达到上限。
func (a *App) loadMoreGit(id string) {
	s := a.gitStateOf(id)
	if s.loading || s.loadingMore || !s.more || len(s.commits) >= gitMaxCommits {
		return
	}
	p, ok := a.store.ByID(id)
	if !ok {
		return
	}
	s.loadingMore = true
	seq, path, branch, skip := a.gitSeq[id], p.Path, s.branch, len(s.commits)

	var commits []platform.Commit
	a.asyncRun(func() error {
		var err error
		commits, err = a.git.Log(path, branch, skip, gitPageSize)
		return err
	}, func(err error) {
		if a.gitSeq[id] != seq {
			return
		}
		s.loadingMore = false
		if err != nil {
			s.err = "加载更多提交失败：" + err.Error()
			return
		}
		s.commits = append(s.commits, commits...)
		s.more = len(commits) == gitPageSize && len(s.commits) < gitMaxCommits
	})
}

// loadGitDetail 加载选中提交的详情；命中缓存时直接返回。
func (a *App) loadGitDetail(id, hash string) {
	s := a.gitStateOf(id)
	s.detailErr = ""
	if _, ok := s.details[hash]; ok || s.loadingDetail {
		return
	}
	p, ok := a.store.ByID(id)
	if !ok {
		return
	}
	s.loadingDetail = true
	seq, path := a.gitSeq[id], p.Path

	var detail platform.CommitDetail
	a.asyncRun(func() error {
		var err error
		detail, err = a.git.Detail(path, hash)
		return err
	}, func(err error) {
		if a.gitSeq[id] != seq {
			return
		}
		s.loadingDetail = false
		if err != nil {
			s.detailErr = "读取提交详情失败：" + err.Error()
			return
		}
		s.details[hash] = detail
	})
}

// selectGitCommit 选中一条提交并加载其详情。
func (a *App) selectGitCommit(id, hash string) {
	s := a.gitStateOf(id)
	if s.selected == hash {
		return
	}
	s.selected = hash
	a.loadGitDetail(id, hash)
}

// showGitBranch 把 Git 页的日志切到指定分支（只读查询，不切换仓库的当前分支）。
func (a *App) showGitBranch(id, branch string) {
	s := a.gitStateOf(id)
	if s.branch == branch {
		return
	}
	s.branch = branch
	s.commits, s.more, s.selected = nil, false, ""
	s.loading = false // 让本次切换立刻开始新一轮加载，旧结果由代号丢弃
	a.loadGit(id)
}

// refreshGit 清空列表并重新加载，保留正在查看的分支、搜索词与面板的展示状态。
func (a *App) refreshGit(id string) {
	s := a.gitStateOf(id)
	branch, query := s.branch, s.query
	filter, collapsed := s.branchFilter, s.collapsedSections
	*s = gitState{
		loaded:            true,
		branch:            branch,
		query:             query,
		branchFilter:      filter,
		collapsedSections: collapsed,
		details:           map[string]platform.CommitDetail{},
		branchList:        s.branchList,
	}
	a.gitSeq[id]++
	a.loadGit(id)
}

// toggleSection 切换分支面板某分节（「本地」「远程」）的折叠状态。
func (s *gitState) toggleSection(title string) {
	if s.collapsedSections == nil {
		s.collapsedSections = map[string]bool{}
	}
	s.collapsedSections[title] = !s.collapsedSections[title]
}

// applyGitError 把加载失败落到状态上：非仓库是空态，其余记错误并提示。
func (a *App) applyGitError(s *gitState, err error) {
	if errors.Is(err, platform.ErrNotRepository) {
		s.notRepo = true
		return
	}
	s.err = "读取 Git 信息失败：" + err.Error()
	a.notifyError(s.err)
}

// visibleCommits 返回按搜索词过滤后的提交（只过滤已加载的部分）。
func (s *gitState) visibleCommits() []platform.Commit {
	if s.query == "" {
		return s.commits
	}
	query := strings.ToLower(strings.TrimSpace(s.query))
	var matched []platform.Commit
	for _, c := range s.commits {
		if strings.Contains(strings.ToLower(c.Subject), query) ||
			strings.Contains(strings.ToLower(c.Author), query) {
			matched = append(matched, c)
		}
	}
	return matched
}

// branchSummary 把分支的上游状态归纳为一行中文描述（无上游时为空）。
func branchSummary(b platform.Branch) string {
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
