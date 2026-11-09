// 文件：paletteview.go
// 功能：命令面板（⌘K）的界面与状态：输入框 + 分组结果列表 + 底部按键提示。
//       打开即聚焦输入框；↑↓ 移动、↵ 执行并关闭、⌘↵ 执行后保留面板、esc 关闭。
//       结果来自 palette.go 的纯排序函数，这里只负责拼装候选与渲染。
// 作者：Portal
// 日期：2026-11-06

package shell

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"portal/internal/storage"
	"portal/internal/ui/design"
)

// 命令面板的尺寸规格（DIP）。
const (
	paletteWidth        float32 = 560  // 面板宽度上限
	paletteMaxHeight    float32 = 480  // 面板高度上限
	paletteMinHeight    float32 = 240  // 窗口过矮时的最小高度
	paletteHeightGutter float32 = 160  // 面板高度与窗口下沿之间的余量
	paletteTopRatio     float32 = 0.18 // 面板顶边在窗口高度中的位置
	paletteInputHeight  float32 = 48   // 输入框高度
	paletteRowHeight    float32 = 40   // 每条结果的行高
	paletteFooterHeight float32 = 36   // 底部按键提示行的高度
	paletteDetailWidth  float32 = 220  // 结果行右侧说明的最大宽度
	paletteGroupGap     float32 = 16   // 分组之间的留白
)

// 无结果时的创建入口标识：不走 rankPalette，只在「没有命中」时渲染。
const (
	paletteCreateProject = "create:project" // 新建项目（选本地文件夹）
	paletteCreateTask    = "create:task"    // 新建任务（用输入内容作任务名）
)

// paletteState 是命令面板的会话状态；关闭后输入与光标保留，下次打开时清空。
type paletteState struct {
	open   bool   // 面板是否打开
	query  string // 输入框内容
	cursor int    // 当前选中项在扁平结果里的下标
	focus  bool   // 下一帧把焦点交给输入框
	reveal bool   // 下一帧把选中项滚入可视区
}

// openPalette 打开命令面板：清空查询、光标归零，并请求聚焦。
func (a *App) openPalette() {
	a.palette.open = true
	a.palette.query = ""
	a.palette.cursor = 0
	a.palette.focus = true
	a.palette.reveal = true
}

// closePalette 关闭命令面板；焦点由 Overlay 自动还给打开前的元素。
func (a *App) closePalette() {
	a.palette.open = false
	a.palette.focus = false
	a.palette.reveal = false
}

// movePaletteCursor 在当前结果里上下移动选中项，越界时停在两端。
//
// 参数：
//   - delta：+1 向下，-1 向上；
//   - count：当前结果条数。
func (a *App) movePaletteCursor(delta, count int) {
	if count <= 0 {
		a.palette.cursor = 0
		return
	}
	next := a.palette.cursor + delta
	if next < 0 {
		next = 0
	}
	if next >= count {
		next = count - 1
	}
	a.palette.cursor = next
	a.palette.reveal = true
}

// paletteCandidates 汇总当前可搜索的内容：动作 + 全部项目 / 服务器 / 账号；
// 输入查询词后，项目下的任务也作为候选参与内容搜索。
//
// 返回：未排序的候选集合。
func (a *App) paletteCandidates() []paletteCandidate {
	out := a.paletteActionCandidates()
	// 任务只在输入查询词后参与：空查询是「最近使用」视图，
	// 让项目本体排在前面，不被人手一个任务挤占名额。
	searching := normalizePaletteText(a.palette.query) != ""
	for _, p := range a.store.Projects() {
		out = append(out, paletteCandidate{
			ID:       "project:" + p.ID,
			Category: paletteGroupProject,
			Title:    p.Name,
			Detail:   p.Path,
			Body:     paletteProjectBody(p),
			UsedAt:   p.LastOpenedAt,
		})
		if !searching {
			continue
		}
		// 任务并入「项目」分组：标题带项目前缀，说明显示命令，
		// 这样按命令内容也能搜到，且不改变既有的分组顺序。
		for _, task := range p.Tasks {
			out = append(out, paletteCandidate{
				ID:       "task:" + p.ID + ":" + task.ID,
				Category: paletteGroupProject,
				Title:    p.Name + " · " + task.Name,
				Detail:   task.Command,
				Body:     paletteTaskBody(task),
				UsedAt:   p.LastOpenedAt,
			})
		}
	}
	if searching {
		out = append(out, a.paletteDocCandidates(a.palette.query)...)
	}
	for _, srv := range a.store.Servers() {
		out = append(out, paletteCandidate{
			ID:       "server:" + srv.ID,
			Category: paletteGroupServer,
			Title:    srv.Name,
			Detail:   paletteServerDetail(srv),
			Body:     paletteServerBody(srv),
			UsedAt:   srv.PinnedAt,
		})
	}
	for _, acc := range a.store.Accounts() {
		out = append(out, paletteCandidate{
			ID:       "account:" + acc.ID,
			Category: paletteGroupAccount,
			Title:    acc.Name,
			Detail:   acc.URL,
			Body:     paletteAccountBody(acc),
			UsedAt:   acc.PinnedAt,
		})
	}
	return out
}

// paletteProjectBody 汇总项目里可被内容搜索命中的文本：描述、标签与备注。
//
// 参数：
//   - p：项目。
//
// 返回：以换行连接的正文；全部为空时返回空串。
func paletteProjectBody(p storage.Project) string {
	return strings.TrimSpace(strings.Join([]string{
		p.Description, strings.Join(p.Tags, " "), p.Notes,
	}, "\n"))
}

// paletteTaskBody 汇总任务里可被内容搜索命中的文本：工作目录与环境变量。
// 命令本身放在 Detail 里，档位更高，这里不重复。
//
// 参数：
//   - task：任务。
//
// 返回：以空格连接的正文；全部为空时返回空串。
func paletteTaskBody(task storage.Task) string {
	return strings.TrimSpace(strings.Join([]string{task.Dir, strings.Join(task.Env, " ")}, " "))
}

// paletteServerBody 汇总服务器里可被内容搜索命中的文本：登录信息、备注、
// 资产字段与面板名称。
//
// 参数：
//   - srv：服务器。
//
// 返回：以换行连接的正文；全部为空时返回空串。
func paletteServerBody(srv storage.Server) string {
	panels := make([]string, 0, len(srv.Panels))
	for _, panel := range srv.Panels {
		panels = append(panels, panel.Label, panel.URL, panel.Account)
	}
	return strings.TrimSpace(strings.Join([]string{
		srv.User, srv.Dir, srv.Notes, srv.Vendor, srv.Region, srv.Company,
		strings.Join(srv.Tags, " "), strings.Join(panels, " "),
	}, "\n"))
}

// paletteAccountBody 汇总账号里可被内容搜索命中的文本：凭据的登录账号与备注。
//
// 参数：
//   - acc：账号。
//
// 返回：以换行连接的正文；全部为空时返回空串。
func paletteAccountBody(acc storage.Account) string {
	var lines []string
	for _, cred := range acc.Credentials {
		if cred.Account != "" {
			lines = append(lines, cred.Account)
		}
		if cred.Notes != "" {
			lines = append(lines, cred.Notes)
		}
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

// paletteServerDetail 返回服务器结果行右侧的说明：登录目标，有归属公司时一并带上。
//
// 参数：
//   - srv：服务器。
//
// 返回：说明文本；两者都为空时返回空串。
func paletteServerDetail(srv storage.Server) string {
	var parts []string
	if srv.Host != "" {
		parts = append(parts, srv.Host)
	}
	if srv.Company != "" {
		parts = append(parts, srv.Company)
	}
	return strings.Join(parts, " · ")
}

// paletteAction 是一条可执行的动作：ID 与候选一一对应，执行时按 ID 反查。
type paletteAction struct {
	candidate paletteCandidate // 参与搜索与展示的候选
	run       func()           // 执行动作
}

// paletteActions 返回当前上下文可执行的动作；新建任务与部署依赖当前项目。
//
// 返回：按固定顺序排列的动作。
func (a *App) paletteActions() []paletteAction {
	acts := []paletteAction{
		{
			candidate: paletteCandidate{
				ID: paletteCreateProject, Category: paletteGroupAction, Title: "新建项目…",
				Detail: "选择本地文件夹加入清单",
			},
			run: a.AddProjectByPicker,
		},
		{
			candidate: paletteCandidate{
				ID: "action:settings", Category: paletteGroupAction, Title: "打开设置…",
				Detail: "偏好、归属、密码库、备份与快捷键",
			},
			run: a.openSettingsWindow,
		},
		{
			candidate: paletteCandidate{
				ID: "action:module-projects", Category: paletteGroupAction, Title: "切换到「项目」模块",
			},
			run: func() { a.switchModule(moduleProjects) },
		},
		{
			candidate: paletteCandidate{
				ID: "action:module-servers", Category: paletteGroupAction, Title: "切换到「服务器」模块",
			},
			run: func() { a.switchModule(moduleServers) },
		},
		{
			candidate: paletteCandidate{
				ID: "action:module-accounts", Category: paletteGroupAction, Title: "切换到「账号」模块",
			},
			run: func() { a.switchModule(moduleAccounts) },
		},
	}
	pid := a.currentProjectID()
	if pid == "" {
		return acts
	}
	acts = append(acts, paletteAction{
		candidate: paletteCandidate{
			ID: paletteCreateTask, Category: paletteGroupAction, Title: "新建任务…",
			Detail: "在当前项目里新建一条可执行任务",
		},
		run: func() { a.newTaskWithName("") },
	})
	return append(acts, a.paletteDeployActions(pid)...)
}

// paletteActionCandidates 取出动作的候选部分。
//
// 返回：动作候选（不含实体）。
func (a *App) paletteActionCandidates() []paletteCandidate {
	acts := a.paletteActions()
	out := make([]paletteCandidate, 0, len(acts))
	for _, act := range acts {
		out = append(out, act.candidate)
	}
	return out
}

// paletteDeployActions 为当前项目引用的每台服务器生成一条部署动作。
// 执行时先跳到该项目的服务器页，再二次确认，避免模糊搜索误触。
//
// 参数：
//   - projectID：当前项目 ID。
//
// 返回：部署动作（无引用服务器时为空）。
func (a *App) paletteDeployActions(projectID string) []paletteAction {
	p, ok := a.store.ByID(projectID)
	if !ok {
		return nil
	}
	var acts []paletteAction
	for _, ref := range p.Servers {
		srv, ok := a.store.ServerByID(ref.ServerID)
		if !ok {
			continue
		}
		serverID, serverName, projectName := srv.ID, srv.Name, p.Name
		acts = append(acts, paletteAction{
			candidate: paletteCandidate{
				ID: "action:deploy:" + serverID, Category: paletteGroupAction,
				Title: "部署到「" + serverName + "」", Detail: "同步前会再确认一次",
			},
			run: func() {
				a.router.Push(projectRoute(projectID, tabNames[4]))
				a.invalidate()
				a.askConfirm("部署到「"+serverName+"」",
					"把「"+projectName+"」的最新文件同步到这台服务器。", "开始部署",
					func() { a.startDeploy(projectID, serverID) })
			},
		})
	}
	return acts
}

// newTaskWithName 跳到当前项目的任务页并进入新建态。
//
// 参数：
//   - name：预填的任务名；空串表示不预填。
func (a *App) newTaskWithName(name string) {
	pid := a.currentProjectID()
	if pid == "" {
		return
	}
	a.router.Push(projectRoute(pid, tabNames[1]))
	a.beginCreateTask(pid)
	if name != "" {
		a.taskStateOf(pid).edit.Name = name
	}
	a.invalidate()
}

// paletteCreateHits 在无结果时构造创建入口：任务（有当前项目时）与项目。
//
// 参数：
//   - query：输入内容，用作任务名与项目入口的提示；
//   - hasProject：当前是否在项目页（决定是否提供「新建任务」）。
//
// 返回：可被 ↑↓ 选中的创建入口，顺序固定。
func paletteCreateHits(query string, hasProject bool) []paletteHit {
	var hits []paletteHit
	if hasProject && query != "" {
		hits = append(hits, paletteHit{Candidate: paletteCandidate{
			ID: paletteCreateTask, Category: paletteGroupAction,
			Title: "新建任务：「" + query + "」", Detail: "把输入内容作为任务名",
		}})
	}
	hits = append(hits, paletteHit{Candidate: paletteCandidate{
		ID: paletteCreateProject, Category: paletteGroupAction, Title: "新建项目…",
		Detail: "选择本地文件夹加入清单",
	}})
	return hits
}

// runPaletteHit 执行一条结果：实体直接跳转，动作交给对应的 run。
//
// 参数：
//   - hit：选中的结果；
//   - keepOpen：为真时执行后保留面板并清空查询（⌘↵ 连续操作）。
func (a *App) runPaletteHit(hit paletteHit, keepOpen bool) {
	id := hit.Candidate.ID
	query := strings.TrimSpace(a.palette.query) // 连续执行会清空查询，先留住
	if keepOpen {
		a.palette.query = ""
		a.palette.cursor = 0
		a.palette.focus = true
	} else {
		a.closePalette()
	}
	switch {
	case strings.HasPrefix(id, "doc:"):
		rest := strings.TrimPrefix(id, "doc:")
		if pid, rel, ok := strings.Cut(rest, ":"); ok && pid != "" && rel != "" {
			a.ensureDocsLoaded(pid)
			a.router.Push(projectRoute(pid, tabNames[3]))
			a.openDoc(pid, rel)
			a.invalidate()
		}
	case strings.HasPrefix(id, "task:"):
		rest := strings.TrimPrefix(id, "task:")
		if pid, _, ok := strings.Cut(rest, ":"); ok && pid != "" {
			a.router.Push(projectRoute(pid, tabNames[1]))
			a.invalidate()
		}
	case strings.HasPrefix(id, "project:"):
		a.openProject(strings.TrimPrefix(id, "project:"))
	case strings.HasPrefix(id, "server:"):
		a.router.Push(serverRoute(strings.TrimPrefix(id, "server:")))
		a.invalidate()
	case strings.HasPrefix(id, "account:"):
		a.router.Push(accountRoute(strings.TrimPrefix(id, "account:")))
		a.invalidate()
	case id == paletteCreateTask:
		a.newTaskWithName(query)
	case id == paletteCreateProject:
		a.AddProjectByPicker()
	default:
		for _, act := range a.paletteActions() {
			if act.candidate.ID == id {
				act.run()
				return
			}
		}
	}
}

// commandPalette 构建命令面板：遮罩 + 顶部对齐的面板（输入框 / 结果 / 提示）。
// 未打开时什么都不画。
//
// 参数：
//   - c：当前构建上下文。
func (a *App) commandPalette(c *ui.Context) {
	if !a.palette.open {
		return
	}
	t := c.Theme()
	winW, winH := c.Size()
	panelW := min(paletteWidth, float32(winW)-2*design.SpaceXL)
	panelH := min(paletteMaxHeight, max(paletteMinHeight, float32(winH)-paletteHeightGutter))
	left := (float32(winW) - panelW) / 2
	top := float32(winH) * paletteTopRatio

	groups := rankPalette(a.palette.query, a.paletteCandidates(), paletteLimit)
	flat := paletteFlatten(groups)
	empty := len(flat) == 0
	if empty {
		flat = paletteCreateHits(strings.TrimSpace(a.palette.query), a.currentProjectID() != "")
	}
	if a.palette.cursor >= len(flat) {
		a.palette.cursor = max(0, len(flat)-1)
		a.palette.reveal = false
	}

	ui.DialogBase(c, &a.palette.open, func(backdrop, panel *ui.Element) {
		backdrop.Background(design.OverlayColor(t))
		panel.Absolute().Left(left).Top(top).Width(panelW).Height(panelH).
			Background(design.CardSurface(t)).Radius(design.RadiusXL).Border(1, t.Border).
			Shadow(0, design.ShadowModalY, design.ShadowModalBlur, 0, ui.RGBA(0, 0, 0, design.ShadowModalAlpha)).
			Children(func() {
				a.paletteSearchRow(c, len(flat))
				ui.Scroll(c).Grow(1).MinHeight(0).Padding(design.SpaceXS, design.SpaceMD).Children(func() {
					if empty {
						a.paletteCreateRows(c, flat)
						return
					}
					a.paletteGroupRows(c, groups)
				})
				a.paletteFooterRow(c)
			})
	})
}

// paletteSearchRow 构建面板顶部的输入框，并接管 ↑↓ / ↵ / ⌘↵ / esc。
//
// 参数：
//   - c：构建上下文；
//   - count：当前可选结果条数。
func (a *App) paletteSearchRow(c *ui.Context, count int) {
	t := c.Theme()
	input := ui.TextInput(c, &a.palette.query).Label("命令面板").
		Placeholder("搜索项目、服务器、账号或动作…").
		FillWidth().Height(paletteInputHeight).FontSize(design.FontTitle).
		Padding(design.SpaceMD, design.SpaceLG).Radius(design.RadiusLG).
		Background(t.Surface).Border(1, t.Border)
	if input.Changed() {
		a.palette.cursor = 0 // 查询变了，选中项回到第一条
	}
	input.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind != ui.InputKeyDown {
			return false
		}
		switch ev.Key {
		case ui.KeyDown:
			a.movePaletteCursor(1, count)
			return true
		case ui.KeyUp:
			a.movePaletteCursor(-1, count)
			return true
		case ui.KeyEnter:
			a.paletteSelect(count, ev.Mods&ui.Cmd != 0)
			return true
		case ui.KeyEscape:
			a.closePalette()
			return true
		}
		return false
	})
	if a.palette.focus {
		input.Focus()
		a.palette.focus = false
	}
	ui.Box(c).Height(design.SpaceSM) // 输入框与结果之间的留白
}

// paletteSelect 执行当前选中项；没有结果时什么都不做。
//
// 参数：
//   - count：当前可选结果条数；
//   - keepOpen：为真时执行后保留面板。
func (a *App) paletteSelect(count int, keepOpen bool) {
	if count == 0 || a.palette.cursor < 0 || a.palette.cursor >= count {
		return
	}
	a.runPaletteHit(a.paletteFlatHits()[a.palette.cursor], keepOpen)
}

// paletteFlatHits 重新计算当前结果序列，供回车执行时定位选中项。
//
// 返回：与界面展示顺序一致的扁平结果。
func (a *App) paletteFlatHits() []paletteHit {
	groups := rankPalette(a.palette.query, a.paletteCandidates(), paletteLimit)
	flat := paletteFlatten(groups)
	if len(flat) == 0 {
		return paletteCreateHits(strings.TrimSpace(a.palette.query), a.currentProjectID() != "")
	}
	return flat
}

// paletteGroupRows 按分组渲染结果。
//
// 参数：
//   - c：构建上下文；
//   - groups：rankPalette 的输出。
func (a *App) paletteGroupRows(c *ui.Context, groups []paletteGroup) {
	t := c.Theme()
	ui.Column(c).Gap(paletteGroupGap).Children(func() {
		index := 0
		for _, group := range groups {
			ui.Column(c).Gap(design.SpaceXXS).Children(func() {
				ui.Row(c).Padding(design.SpaceXS, design.SpaceMD).Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
					ui.Text(c, group.Title).FontSize(design.FontCaption).TextColor(t.TextMuted)
					if group.Total > len(group.Hits) {
						ui.Textf(c, "查看全部（%d）", group.Total).
							FontSize(design.FontCaption).TextColor(t.Accent)
					}
				})
				for _, hit := range group.Hits {
					a.paletteRow(c, hit, index)
					index++
				}
			})
		}
	})
}

// paletteCreateRows 渲染无结果时的创建入口。
//
// 参数：
//   - c：构建上下文；
//   - hits：paletteCreateHits 的输出。
func (a *App) paletteCreateRows(c *ui.Context, hits []paletteHit) {
	t := c.Theme()
	ui.Column(c).Gap(design.SpaceXXS).Children(func() {
		ui.Text(c, "没有匹配的结果").
			FontSize(design.FontCaption).TextColor(t.TextMuted).Padding(design.SpaceXS, design.SpaceMD)
		for i, hit := range hits {
			a.paletteRow(c, hit, i)
		}
	})
}

// paletteRow 渲染一条可点击的结果行；选中或悬停时铺淡色底。
//
// 参数：
//   - c：构建上下文；
//   - hit：结果；
//   - index：在扁平结果里的下标（点击时同步光标）；
//   - selected：是否为键盘选中项。
func (a *App) paletteRow(c *ui.Context, hit paletteHit, index int) {
	t := c.Theme()
	selected := index == a.palette.cursor
	row := ui.ButtonBase(c).Key("palette-row:"+hit.Candidate.ID).
		Label(hit.Candidate.Title).
		FillWidth().Height(paletteRowHeight).Shrink(0).
		Padding(0, design.SpaceMD).Radius(design.RadiusMD).
		AlignItems(ui.Center).Gap(design.SpaceSM)
	switch {
	case selected:
		row.Background(design.AccentSoft(t))
	case row.Hovered():
		row.Background(t.Surface)
	}
	row.Children(func() {
		ui.Icon(c, paletteCategoryIcon(hit.Candidate.Category)).FontSize(design.IconInline).
			TextColor(t.TextMuted).Shrink(0)
		ui.Text(c, hit.Candidate.Title).FontSize(design.FontBody).Grow(1).
			SingleLine().Ellipsis("…")
		// 正文命中时优先展示片段：用户需要看到是备注 / 命令里的哪一句命中的。
		detail := hit.Candidate.Detail
		if hit.Snippet != "" {
			detail = hit.Snippet
		}
		if detail != "" {
			ui.Text(c, detail).FontSize(design.FontCaption).TextColor(t.TextMuted).
				Shrink(0).MaxWidth(paletteDetailWidth).SingleLine().Ellipsis("…")
		}
	})
	if selected && a.palette.reveal {
		row.ScrollIntoView()
		a.palette.reveal = false
	}
	if row.Clicked() {
		a.palette.cursor = index
		a.runPaletteHit(hit, false)
	}
}

// paletteFooterRow 构建底部的按键提示行。
//
// 参数：
//   - c：构建上下文。
func (a *App) paletteFooterRow(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).FillWidth().Height(paletteFooterHeight).Shrink(0).
		Padding(0, design.SpaceLG).Gap(design.SpaceMD).AlignItems(ui.Center).
		Background(t.Surface).Children(func() {
		ui.Text(c, "↑↓ 移动").FontSize(design.FontCaption).TextColor(t.TextMuted)
		ui.Text(c, "↵ 执行").FontSize(design.FontCaption).TextColor(t.TextMuted)
		ui.Text(c, "⌘↵ 连续执行").FontSize(design.FontCaption).TextColor(t.TextMuted)
		ui.Spacer(c)
		ui.Text(c, "esc 关闭").FontSize(design.FontCaption).TextColor(t.TextMuted)
	})
}
