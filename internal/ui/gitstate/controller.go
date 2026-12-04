// 文件：controller.go
// 功能：Git 页的处理器：按项目加载分支与提交、增量加载、详情缓存、分支切换与刷新。
//       进程内的并发与代次控制都收敛在这里，页面只读取 State。
// 作者：Portal
// 日期：2026-11-09

package gitstate

import (
	"errors"

	"cc.banmao.portal/portal/internal/platform/gitx"
)

// Git 页的加载参数。
const (
	PageSize   = 200  // 每次加载的提交条数
	MaxCommits = 5000 // 单个项目最多保留的提交数，防止长时间滚动无限累积
)

// Host 是控制器依赖的宿主能力。由 ui/shell 的 App 实现，
// 控制器只通过这组能力访问应用，不直接持有 App。
type Host interface {
	// AsyncRun 在后台执行 work，完成（或失败）后在主线程调用 apply。
	AsyncRun(work func() error, apply func(error))
	// ProjectPath 返回项目在磁盘上的目录；项目不存在时 ok 为 false。
	ProjectPath(id string) (path string, ok bool)
	// GitReader 返回只读的 git 查询句柄。
	GitReader() gitx.GitReader
	// NotifyError 以错误样式提示一条消息。
	NotifyError(msg string)
}

// Controller 管理各项目的 Git 页状态与加载流程。
type Controller struct {
	host   Host              // 宿主能力
	states map[string]*State // 项目 ID → Git 页状态
	seq    map[string]int    // 项目 ID → 加载代号，用于丢弃过期结果
}

// NewController 创建控制器。
//
// 参数：
//   - host：宿主能力实现，通常为 *App。
//
// 返回：初始化完成的控制器。
func NewController(host Host) *Controller {
	return &Controller{
		host:   host,
		states: map[string]*State{},
		seq:    map[string]int{},
	}
}

// StateOf 返回项目的 Git 状态，必要时创建。
//
// 参数：
//   - id：项目 ID。
//
// 返回：该项目在 Git 页的状态。
func (c *Controller) StateOf(id string) *State {
	if s := c.states[id]; s != nil {
		return s
	}
	s := &State{Details: map[string]gitx.CommitDetail{}}
	c.states[id] = s
	return s
}

// LoadedState 返回项目已存在的 Git 状态；从未打开过 Git 页时返回 nil。
// 只读查询（如底部状态栏的分支）用，不新建状态。
//
// 参数：
//   - id：项目 ID。
//
// 返回：已存在的状态；没有时为 nil。
func (c *Controller) LoadedState(id string) *State {
	return c.states[id]
}

// Forget 释放项目的 Git 状态与加载代号（项目被移除时调用）。
//
// 参数：
//   - id：项目 ID。
func (c *Controller) Forget(id string) {
	delete(c.states, id)
	delete(c.seq, id)
}

// Reset 清空全部项目的状态与代号（从云端恢复后调用）。
func (c *Controller) Reset() {
	c.states = map[string]*State{}
	c.seq = map[string]int{}
}

// Len 返回当前缓存了状态的项目数（仅用于诊断与测试）。
func (c *Controller) Len() int {
	return len(c.states)
}

// EnsureLoaded 在首次进入 Git 页时触发加载。
//
// 参数：
//   - id：项目 ID。
func (c *Controller) EnsureLoaded(id string) {
	s := c.StateOf(id)
	if s.Loaded {
		return
	}
	s.Loaded = true
	c.Load(id)
}

// Load 加载分支列表与当前查看分支的最近一页提交。
// 已有加载在进行时忽略本次调用；过期结果由代号机制丢弃。
//
// 参数：
//   - id：项目 ID。
func (c *Controller) Load(id string) {
	s := c.StateOf(id)
	if s.Loading {
		return
	}
	path, ok := c.host.ProjectPath(id)
	if !ok {
		return
	}
	s.Loading, s.Err = true, ""
	c.seq[id]++
	seq, branch := c.seq[id], s.Branch

	var commits []gitx.Commit
	var branches []gitx.Branch
	c.host.AsyncRun(func() error {
		var err error
		if commits, err = c.host.GitReader().Log(path, branch, 0, PageSize); err != nil {
			return err
		}
		branches, err = c.host.GitReader().Branches(path)
		return err
	}, func(err error) {
		if c.seq[id] != seq {
			return // 已有更新的加载，丢弃本次结果
		}
		s.Loading = false
		if err != nil {
			c.applyError(s, err)
			return
		}
		s.Commits = commits
		s.Branches = branches
		s.DetailErr = ""
		s.NotRepo = false
		s.Empty = len(commits) == 0 && len(branches) == 0
		s.More = len(commits) == PageSize
	})
}

// LoadMore 追加更早的提交，直到达到上限。
//
// 参数：
//   - id：项目 ID。
func (c *Controller) LoadMore(id string) {
	s := c.StateOf(id)
	if s.Loading || s.LoadingMore || !s.More || len(s.Commits) >= MaxCommits {
		return
	}
	path, ok := c.host.ProjectPath(id)
	if !ok {
		return
	}
	s.LoadingMore = true
	seq, branch, skip := c.seq[id], s.Branch, len(s.Commits)

	var commits []gitx.Commit
	c.host.AsyncRun(func() error {
		var err error
		commits, err = c.host.GitReader().Log(path, branch, skip, PageSize)
		return err
	}, func(err error) {
		if c.seq[id] != seq {
			return
		}
		s.LoadingMore = false
		if err != nil {
			s.Err = "加载更多提交失败：" + err.Error()
			return
		}
		s.Commits = append(s.Commits, commits...)
		s.More = len(commits) == PageSize && len(s.Commits) < MaxCommits
	})
}

// LoadDetail 加载选中提交的详情；命中缓存时直接返回。
//
// 参数：
//   - id：项目 ID；
//   - hash：提交的完整哈希。
func (c *Controller) LoadDetail(id, hash string) {
	s := c.StateOf(id)
	s.DetailErr = ""
	if _, ok := s.Details[hash]; ok || s.LoadingDetail {
		return
	}
	path, ok := c.host.ProjectPath(id)
	if !ok {
		return
	}
	s.LoadingDetail = true
	seq := c.seq[id]

	var detail gitx.CommitDetail
	c.host.AsyncRun(func() error {
		var err error
		detail, err = c.host.GitReader().Detail(path, hash)
		return err
	}, func(err error) {
		if c.seq[id] != seq {
			return
		}
		s.LoadingDetail = false
		if err != nil {
			s.DetailErr = "读取提交详情失败：" + err.Error()
			return
		}
		s.Details[hash] = detail
	})
}

// SelectCommit 选中一条提交并加载其详情。
//
// 参数：
//   - id：项目 ID；
//   - hash：提交的完整哈希。
func (c *Controller) SelectCommit(id, hash string) {
	s := c.StateOf(id)
	if s.Selected == hash {
		return
	}
	s.Selected = hash
	c.LoadDetail(id, hash)
}

// ShowBranch 把 Git 页的日志切到指定分支（只读查询，不切换仓库的当前分支）。
//
// 参数：
//   - id：项目 ID；
//   - branch：分支名，空字符串表示跟随当前 HEAD。
func (c *Controller) ShowBranch(id, branch string) {
	s := c.StateOf(id)
	if s.Branch == branch {
		return
	}
	s.Branch = branch
	s.Commits, s.More, s.Selected = nil, false, ""
	s.Loading = false // 让本次切换立刻开始新一轮加载，旧结果由代号丢弃
	c.Load(id)
}

// Refresh 清空列表并重新加载，保留正在查看的分支、搜索词与面板的展示状态。
//
// 参数：
//   - id：项目 ID。
func (c *Controller) Refresh(id string) {
	s := c.StateOf(id)
	branch, query := s.Branch, s.Query
	filter, collapsed := s.BranchFilter, s.CollapsedSections
	*s = State{
		Loaded:            true,
		Branch:            branch,
		Query:             query,
		BranchFilter:      filter,
		CollapsedSections: collapsed,
		Details:           map[string]gitx.CommitDetail{},
		BranchList:        s.BranchList,
	}
	c.seq[id]++
	c.Load(id)
}

// applyError 把加载失败落到状态上：非仓库是空态，其余记错误并提示。
//
// 参数：
//   - s：项目状态；
//   - err：加载失败的原因。
func (c *Controller) applyError(s *State, err error) {
	if errors.Is(err, gitx.ErrNotRepository) {
		s.NotRepo = true
		return
	}
	s.Err = "读取 Git 信息失败：" + err.Error()
	c.host.NotifyError(s.Err)
}
