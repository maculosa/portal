// 文件：state.go
// 功能：任务页的状态模型：运行状态、编辑草稿、列表、运行历史与批量队列。
//       这里只描述数据与纯逻辑，不依赖 App 与页面构建。
// 作者：Portal
// 日期：2026-11-09

package taskstate

import (
	"cc.banmao.portal/portal/internal/domain"
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/platform/text"
	"cc.banmao.portal/portal/internal/ui/exec"
)

// 任务页的运行参数与上限（输出相关上限见 exec 包）。
const (
	MaxConcurrent    = 4   // 同一项目同时运行的任务数上限
	DefaultPaneWidth = 360 // 任务列表默认宽度（与 Graphite 原型一致）
)

// 任务动作 ID：与快捷键注册表（shell/keymap.go）一一对应，按钮气泡据此显示当前键位。
// 改动会让用户已有的自定义快捷键失效，因此保持稳定、只增不改。
const (
	ActionNew   = "task.new"   // 新建任务
	ActionEdit  = "task.edit"  // 编辑任务
	ActionRun   = "task.run"   // 运行 / 停止任务
	ActionClear = "task.clear" // 清空任务输出
)

// State 是一个项目在任务页的状态。
type State struct {
	Runs       map[string]*exec.Run // 任务 ID → 运行状态
	Selected   string               // 当前查看的任务
	Edit       *domain.Task         // 编辑草稿；nil 表示不在编辑态
	EnvDraft   string               // 环境变量输入框草稿（每行一条 KEY=VALUE）
	EveryDraft string               // 定时间隔（分钟）输入框草稿
	RetryDraft string               // 失败重试次数输入框草稿
	DelayDraft string               // 重试间隔秒数输入框草稿
	Sugg       []text.Suggestion    // 探测到的建议
	SuggErr    string               // 建议探测的失败说明（文件损坏等）
	SuggLoaded bool                 // 建议是否已探测过
	List       ui.ListState         // 任务列表
	ListRow    int                  // 任务列表的选中行（每帧由 Selected 推出）
	Collapsed  map[string]bool      // 分组折叠状态（按分组名记，只存在内存里）
	Query      string               // 任务列表的搜索关键词（匹配名称与命令）

	HistOpen  bool         // 右侧是否显示运行历史（false 时显示实时输出）
	HistRunID string       // 正在查看的历史记录 ID；空表示停在历史列表
	HistQuery string       // 历史列表的过滤关键词（匹配命令与输出）
	HistList  ui.ListState // 历史记录列表
	HistRow   int          // 历史列表的选中行
	HistOut   ui.ListState // 历史输出的滚动状态

	BatchMode    bool            // 是否处于批量勾选模式
	BatchSel     map[string]bool // 已勾选的任务 ID
	BatchQueue   []string        // 正在执行的批量队列（按列表顺序）
	BatchIndex   int             // 队列中当前运行项的下标 +1；0 表示未开始
	BatchRunning bool            // 批量是否正在执行
}

// RunFor 返回任务的运行状态，必要时创建。
//
// 参数：
//   - taskID：任务 ID。
//
// 返回：该任务的运行状态对象。
func (s *State) RunFor(taskID string) *exec.Run {
	if r := s.Runs[taskID]; r != nil {
		return r
	}
	r := &exec.Run{}
	s.Runs[taskID] = r
	return r
}

// RunningCount 返回正在运行的任务数。
//
// 返回：状态为运行中的任务数量。
func (s *State) RunningCount() int {
	n := 0
	for _, r := range s.Runs {
		if r.Status == exec.StatusRunning {
			n++
		}
	}
	return n
}

// ToggleHistory 在实时输出与运行历史之间切换；切换时回到历史列表顶部并清空过滤，
// 避免上次的过滤条件把记录隐藏起来。HistRow 置 -1 表示不预选，
// 避免只有一条记录时首次点击不产生选中变化。
func (s *State) ToggleHistory() {
	s.HistOpen = !s.HistOpen
	s.HistRunID = ""
	s.HistQuery = ""
	s.HistRow = -1
}

// ToggleBatchSel 切换某个任务是否在批量选中集合内。
//
// 参数：
//   - id：任务 ID。
func (s *State) ToggleBatchSel(id string) {
	if s.BatchSel == nil {
		s.BatchSel = map[string]bool{}
	}
	if s.BatchSel[id] {
		delete(s.BatchSel, id) // 取消勾选时删除键，避免计数包含 false 项
		return
	}
	s.BatchSel[id] = true
}

// BatchSelectedCount 返回当前勾选的任务数。
//
// 返回：勾选数量。
func (s *State) BatchSelectedCount() int {
	n := 0
	for _, on := range s.BatchSel {
		if on {
			n++
		}
	}
	return n
}
