// 文件：controller.go
// 功能：命令面板的宿主契约与控制器：打开 / 关闭、光标移动、候选拼装、动作与执行分派。
// 作者：Portal
// 日期：2026-11-09

package palettestate

import (
	"strings"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/docstate"
	"cc.banmao.portal/portal/internal/ui/workstate"
)

// Host 是命令面板对宿主（shell.App）的能力契约：数据读取、导航跳转与跨模块联动。
type Host interface {
	// 数据读取
	Projects() []domain.Project                    // 全部项目（含任务）
	Servers() []domain.Server                      // 全局服务器库
	Accounts() []domain.Account                    // 全局账号库
	ProjectByID(id string) (*domain.Project, bool) // 按 ID 查项目（部署动作用）
	ServerByID(id string) (*domain.Server, bool)   // 按 ID 查服务器（部署动作用）
	CurrentProjectID() string                      // 当前项目 ID；空串表示不在项目页
	DocController() *docstate.Controller           // 文档索引与正文搜索控制器

	// 动作执行
	AddProjectByPicker()         // 选择本地文件夹新建项目
	OpenSettingsWindow()         // 打开设置窗口
	SwitchToProjects()           // 切换到「项目」模块
	SwitchToServers()            // 切换到「服务器」模块
	SwitchToAccounts()           // 切换到「账号」模块
	NewTaskWithName(name string) // 在当前项目任务页进入新建态，预填任务名

	// 导航跳转
	OpenProject(id string)          // 打开项目（记录最近打开）
	OpenServer(id string)           // 跳到服务器详情
	OpenAccount(id string)          // 跳到账号详情
	OpenDoc(projectID, rel string)  // 跳到项目文档页并打开文件
	OpenTaskTab(projectID string)   // 跳到项目的任务页签
	OpenDeployTab(projectID string) // 跳到项目的服务器页签（部署前跳转）

	// 工作台
	Workbench() domain.Workbench // 工作台数据（工作项 / 笔记 / 回顾）
	SwitchToToday()              // 切换到工作台今日页
	SwitchToInbox()              // 切换到工作台收件箱页
	SwitchToNotes()              // 切换到工作台笔记页
	SwitchToReview()             // 切换到工作台回顾页
	FocusCapture()               // 跳到今日页并把焦点放到捕捉框
	CaptureItem(text string)     // 直接建一条收件箱条目
	OpenItem(id string)          // 跳到工作项所在页面并选中它
	OpenNote(id string)          // 跳到笔记页并选中它

	// 跨模块联动
	AskConfirm(title, message, okLabel string, onOK func()) // 二次确认弹层
	StartDeploy(projectID, serverID string)                 // 启动部署
	Invalidate()                                            // 触发重绘
}

// Action 是一条可执行的动作：ID 与候选一一对应，执行时按 ID 反查。
type Action struct {
	Candidate Candidate // 参与搜索与展示的候选
	Run       func()    // 执行动作
}

// Controller 是命令面板的控制器：持有会话状态，向视图提供输入与执行入口。
type Controller struct {
	host  Host  // 宿主能力（数据、导航、跨模块联动）
	state State // 会话状态（输入、光标、焦点）
}

// NewController 构造命令面板控制器。
//
// 参数：
//   - host：宿主实现（shell.App）。
//
// 返回：注入宿主后的控制器。
func NewController(host Host) *Controller {
	return &Controller{host: host}
}

// State 返回会话状态指针，供视图直接读写输入与光标。
//
// 返回：状态指针（与控制器同生命周期）。
func (c *Controller) State() *State {
	return &c.state
}

// Open 打开命令面板：清空查询、光标归零，并请求聚焦。
func (c *Controller) Open() {
	c.state.Open = true
	c.state.Query = ""
	c.state.Cursor = 0
	c.state.Focus = true
	c.state.Reveal = true
}

// Close 关闭命令面板；焦点由 Overlay 自动还给打开前的元素。
func (c *Controller) Close() {
	c.state.Open = false
	c.state.Focus = false
	c.state.Reveal = false
}

// MoveCursor 在当前结果里上下移动选中项，越界时停在两端。
//
// 参数：
//   - delta：+1 向下，-1 向上；
//   - count：当前结果条数。
func (c *Controller) MoveCursor(delta, count int) {
	if count <= 0 {
		c.state.Cursor = 0
		return
	}
	next := c.state.Cursor + delta
	if next < 0 {
		next = 0
	}
	if next >= count {
		next = count - 1
	}
	c.state.Cursor = next
	c.state.Reveal = true
}

// Select 执行当前选中项；没有结果时什么都不做。
//
// 参数：
//   - count：当前可选结果条数；
//   - keepOpen：为真时执行后保留面板。
func (c *Controller) Select(count int, keepOpen bool) {
	if count == 0 || c.state.Cursor < 0 || c.state.Cursor >= count {
		return
	}
	c.RunHit(c.FlatHits()[c.state.Cursor], keepOpen)
}

// Candidates 汇总当前可搜索的内容：动作 + 全部项目 / 服务器 / 账号；
// 输入查询词后，项目下的任务也作为候选参与内容搜索。
//
// 返回：未排序的候选集合。
func (c *Controller) Candidates() []Candidate {
	out := c.ActionCandidates()
	// 任务只在输入查询词后参与：空查询是「最近使用」视图，
	// 让项目本体排在前面，不被人手一个任务挤占名额。
	searching := NormalizeText(c.state.Query) != ""
	if searching {
		out = append(out, c.workbenchCandidates()...)
	}
	for _, p := range c.host.Projects() {
		out = append(out, Candidate{
			ID:       "project:" + p.ID,
			Category: GroupProject,
			Title:    p.Name,
			Detail:   p.Path,
			Body:     ProjectBody(p),
			UsedAt:   p.LastOpenedAt,
		})
		if !searching {
			continue
		}
		// 任务并入「项目」分组：标题带项目前缀，说明显示命令，
		// 这样按命令内容也能搜到，且不改变既有的分组顺序。
		for _, task := range p.Tasks {
			out = append(out, Candidate{
				ID:       "task:" + p.ID + ":" + task.ID,
				Category: GroupProject,
				Title:    p.Name + " · " + task.Name,
				Detail:   task.Command,
				Body:     TaskBody(task),
				UsedAt:   p.LastOpenedAt,
			})
		}
	}
	if searching {
		out = append(out, docCandidates(c.host.DocController(), c.state.Query)...)
	}
	for _, srv := range c.host.Servers() {
		out = append(out, Candidate{
			ID:       "server:" + srv.ID,
			Category: GroupServer,
			Title:    srv.Name,
			Detail:   ServerDetail(srv),
			Body:     ServerBody(srv),
			UsedAt:   srv.PinnedAt,
		})
	}
	for _, acc := range c.host.Accounts() {
		out = append(out, Candidate{
			ID:       "account:" + acc.ID,
			Category: GroupAccount,
			Title:    acc.Name,
			Detail:   acc.URL,
			Body:     AccountBody(acc),
			UsedAt:   acc.PinnedAt,
		})
	}
	return out
}

// Actions 返回当前上下文可执行的动作；新建任务与部署依赖当前项目。
//
// 返回：按固定顺序排列的动作。
func (c *Controller) Actions() []Action {
	acts := []Action{
		{
			Candidate: Candidate{
				ID: createProject, Category: GroupAction, Title: "新建项目…",
				Detail: "选择本地文件夹加入清单",
			},
			Run: c.host.AddProjectByPicker,
		},
		{
			Candidate: Candidate{
				ID: "action:settings", Category: GroupAction, Title: "打开设置…",
				Detail: "偏好、归属、密码库、备份与快捷键",
			},
			Run: c.host.OpenSettingsWindow,
		},
		{
			Candidate: Candidate{
				ID: "action:module-projects", Category: GroupAction, Title: "切换到「项目」模块",
			},
			Run: c.host.SwitchToProjects,
		},
		{
			Candidate: Candidate{
				ID: "action:module-servers", Category: GroupAction, Title: "切换到「服务器」模块",
			},
			Run: c.host.SwitchToServers,
		},
		{
			Candidate: Candidate{
				ID: "action:module-accounts", Category: GroupAction, Title: "切换到「账号」模块",
			},
			Run: c.host.SwitchToAccounts,
		},
		{
			Candidate: Candidate{
				ID: "action:capture", Category: GroupAction, Title: "捕捉到收件箱…",
				Detail: "打开今日页并把光标放到捕捉框",
			},
			Run: c.host.FocusCapture,
		},
		{
			Candidate: Candidate{
				ID: "action:goto-today", Category: GroupAction, Title: "打开「今日」",
				Detail: "今天要做什么",
			},
			Run: c.host.SwitchToToday,
		},
		{
			Candidate: Candidate{
				ID: "action:goto-inbox", Category: GroupAction, Title: "打开「收件箱」",
				Detail: c.inboxDetail(),
			},
			Run: c.host.SwitchToInbox,
		},
		{
			Candidate: Candidate{
				ID: "action:goto-notes", Category: GroupAction, Title: "打开「笔记」",
				Detail: "把想法写成能再找到的文字",
			},
			Run: c.host.SwitchToNotes,
		},
		{
			Candidate: Candidate{
				ID: "action:goto-review", Category: GroupAction, Title: "打开「回顾」",
				Detail: "看清自己做过什么",
			},
			Run: c.host.SwitchToReview,
		},
	}
	pid := c.host.CurrentProjectID()
	if pid == "" {
		return acts
	}
	acts = append(acts, Action{
		Candidate: Candidate{
			ID: createTask, Category: GroupAction, Title: "新建任务…",
			Detail: "在当前项目里新建一条可执行任务",
		},
		Run: func() { c.host.NewTaskWithName("") },
	})
	return append(acts, c.deployActions(pid)...)
}

// ActionCandidates 取出动作的候选部分。
//
// 返回：动作候选（不含实体）。
func (c *Controller) ActionCandidates() []Candidate {
	acts := c.Actions()
	out := make([]Candidate, 0, len(acts))
	for _, act := range acts {
		out = append(out, act.Candidate)
	}
	return out
}

// deployActions 为当前项目引用的每台服务器生成一条部署动作。
// 执行时先跳到该项目的服务器页，再二次确认，避免模糊搜索误触。
//
// 参数：
//   - projectID：当前项目 ID。
//
// 返回：部署动作（无引用服务器时为空）。
func (c *Controller) deployActions(projectID string) []Action {
	p, ok := c.host.ProjectByID(projectID)
	if !ok {
		return nil
	}
	var acts []Action
	for _, ref := range p.Servers {
		srv, ok := c.host.ServerByID(ref.ServerID)
		if !ok {
			continue
		}
		serverID, serverName, projectName := srv.ID, srv.Name, p.Name
		acts = append(acts, Action{
			Candidate: Candidate{
				ID: "action:deploy:" + serverID, Category: GroupAction,
				Title: "部署到「" + serverName + "」", Detail: "同步前会再确认一次",
			},
			Run: func() {
				c.host.OpenDeployTab(projectID)
				c.host.AskConfirm("部署到「"+serverName+"」",
					"把「"+projectName+"」的最新文件同步到这台服务器。", "开始部署",
					func() { c.host.StartDeploy(projectID, serverID) })
			},
		})
	}
	return acts
}

// FlatHits 重新计算当前结果序列，供回车执行时定位选中项。
//
// 返回：与界面展示顺序一致的扁平结果。
func (c *Controller) FlatHits() []Hit {
	groups := Rank(c.state.Query, c.Candidates(), Limit)
	flat := Flatten(groups)
	if len(flat) == 0 {
		return CreateHits(strings.TrimSpace(c.state.Query), c.host.CurrentProjectID() != "")
	}
	return flat
}

// RunHit 执行一条结果：实体直接跳转，动作交给对应的 Run。
//
// 参数：
//   - hit：选中的结果；
//   - keepOpen：为真时执行后保留面板并清空查询（⌘↵ 连续操作）。
func (c *Controller) RunHit(hit Hit, keepOpen bool) {
	id := hit.Candidate.ID
	query := strings.TrimSpace(c.state.Query) // 连续执行会清空查询，先留住
	if keepOpen {
		c.state.Query = ""
		c.state.Cursor = 0
		c.state.Focus = true
	} else {
		c.Close()
	}
	switch {
	case strings.HasPrefix(id, "doc:"):
		rest := strings.TrimPrefix(id, "doc:")
		if pid, rel, ok := strings.Cut(rest, ":"); ok && pid != "" && rel != "" {
			c.host.OpenDoc(pid, rel)
		}
	case strings.HasPrefix(id, "task:"):
		rest := strings.TrimPrefix(id, "task:")
		if pid, _, ok := strings.Cut(rest, ":"); ok && pid != "" {
			c.host.OpenTaskTab(pid)
		}
	case strings.HasPrefix(id, "project:"):
		c.host.OpenProject(strings.TrimPrefix(id, "project:"))
	case strings.HasPrefix(id, "server:"):
		c.host.OpenServer(strings.TrimPrefix(id, "server:"))
	case strings.HasPrefix(id, "account:"):
		c.host.OpenAccount(strings.TrimPrefix(id, "account:"))
	case strings.HasPrefix(id, "item:"):
		c.host.OpenItem(strings.TrimPrefix(id, "item:"))
	case strings.HasPrefix(id, "note:"):
		c.host.OpenNote(strings.TrimPrefix(id, "note:"))
	case id == createCapture:
		if query != "" {
			c.host.CaptureItem(query)
		}
	case id == createTask:
		c.host.NewTaskWithName(query)
	case id == createProject:
		c.host.AddProjectByPicker()
	default:
		for _, act := range c.Actions() {
			if act.Candidate.ID == id {
				act.Run()
				return
			}
		}
	}
}

// inboxDetail 返回「打开收件箱」动作的说明：带上当前待整理条数。
func (c *Controller) inboxDetail() string {
	n := len(workstate.InboxItems(c.host.Workbench().Items, false))
	if n == 0 {
		return "收件箱已清空"
	}
	return "显示「待整理 " + itoa(n) + " 条」"
}

// workbenchCandidates 构造工作项与笔记候选：标题 + 状态说明，正文参与内容搜索。
func (c *Controller) workbenchCandidates() []Candidate {
	wb := c.host.Workbench()
	today := workstate.TodayStr()
	projects := make(map[string]string, len(c.host.Projects()))
	for _, p := range c.host.Projects() {
		projects[p.ID] = p.Name
	}
	out := make([]Candidate, 0, len(wb.Items)+len(wb.Notes))
	for _, it := range wb.Items {
		out = append(out, Candidate{
			ID:       "item:" + it.ID,
			Category: GroupItem,
			Title:    it.Title,
			Detail:   itemDetail(it, today),
			Body:     strings.TrimSpace(it.Body + " " + projects[it.ProjectID]),
			UsedAt:   it.UpdatedAt,
		})
	}
	for _, n := range wb.Notes {
		out = append(out, Candidate{
			ID:       "note:" + n.ID,
			Category: GroupNote,
			Title:    workstate.NoteTitle(n),
			Detail:   noteDetail(n),
			Body:     n.Body,
			UsedAt:   n.UpdatedAt,
		})
	}
	return out
}

// itemDetail 返回工作项候选的说明：「待整理 · 12-26」/「今天到期」/「已完成」。
func itemDetail(it domain.WorkItem, today string) string {
	switch it.Status {
	case domain.ItemInbox:
		return "待整理 · " + workstate.MonthDay(workstate.DateOf(it.CreatedAt))
	case domain.ItemArchived:
		return "已归档 · " + workstate.MonthDay(workstate.DateOf(it.ArchivedAt))
	case domain.ItemDone:
		return "已完成"
	default: // 未完成（open）
		switch it.DueOn {
		case "":
			return "以后再说"
		case today:
			return "今天到期"
		default:
			return "到期 " + workstate.MonthDay(it.DueOn)
		}
	}
}

// noteDetail 返回笔记候选的说明：「笔记 · 12-26」。
func noteDetail(n domain.Note) string {
	stamp := workstate.DateOf(n.UpdatedAt)
	if stamp == "" {
		stamp = workstate.DateOf(n.CreatedAt)
	}
	if stamp == "" {
		return "笔记"
	}
	return "笔记 · " + workstate.MonthDay(stamp)
}

// itoa 把非负整数转成十进制文本（候选说明里拼条数用）。
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [12]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
