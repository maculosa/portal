// 文件：internal/domain/task.go
// 功能：任务的领域模型与定时 / 重试 / 分组等纯业务规则（零 IO、零 UI、零文件系统）。
// 作者：Portal
// 日期：2026-11-10

package domain

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Task 是一个可执行的任务定义：一条命令加上它在哪跑。
type Task struct {
	// ID 是任务的稳定标识（NewID 生成）。
	ID string `json:"id"`
	// Name 是显示名，如「启动开发服务」。
	Name string `json:"name"`
	// Command 是命令行，经 shell 执行（sh -lc），可用管道、&& 与内联环境变量。
	Command string `json:"command"`
	// Dir 是相对项目根的工作目录，空表示项目根。
	Dir string `json:"dir,omitempty"`
	// Group 是任务在列表中的分组名（自由文本）；空表示未分组，列表里排在最末。
	// 列表按分组名升序分段展示，组内保持 p.Tasks 中的保存顺序。
	Group string `json:"group,omitempty"`
	// Env 是追加在系统环境之后的环境变量，每项形如 KEY=VALUE。
	Env []string `json:"env,omitempty"`
	// ScheduleMode 是定时运行方式：空表示不定时，可选 "interval" 与 "daily"。
	ScheduleMode string `json:"scheduleMode,omitempty"`
	// ScheduleEvery 是 interval 模式的间隔分钟数（1–10080）。
	ScheduleEvery int `json:"scheduleEvery,omitempty"`
	// ScheduleDailyAt 是 daily 模式的运行时刻，形如 "09:30"。
	ScheduleDailyAt string `json:"scheduleDailyAt,omitempty"`
	// RetryCount 是非零退出后自动重试的次数（0 表示不重试）。
	RetryCount int `json:"retryCount,omitempty"`
	// RetryDelay 是每次重试前的等待秒数（0 表示立即重试）。
	RetryDelay int `json:"retryDelay,omitempty"`
}

// 任务定时运行方式（Task.ScheduleMode 的取值）。
const (
	// ScheduleInterval 表示按固定间隔运行，间隔见 Task.ScheduleEvery。
	ScheduleInterval = "interval"
	// ScheduleDaily 表示每天固定时刻运行，时刻见 Task.ScheduleDailyAt。
	ScheduleDaily = "daily"
)

// 任务运行参数与上限：重试相关为业务规则，输出相关上限见 ui/shell/exec 包。
const (
	MaxRetry      = 10   // 最多自动重试次数
	MaxRetryDelay = 3600 // 单次重试前最多等待的秒数
)

// 运行结束时写入历史的状态值；存稳定代码，界面负责中文显示。
const (
	RunStatusExited  = "exited"  // 正常退出（看退出码区分成功与否）
	RunStatusStopped = "stopped" // 被用户主动停止
)

// RunRecord 是一次任务运行的完整记录，供重启后在任务页回溯。
// 持久化与裁剪在 internal/storage/history.go。
type RunRecord struct {
	// ID 是记录的稳定标识（storage.NewID 生成）。
	ID string `json:"id"`
	// ProjectID 是所属项目 ID。
	ProjectID string `json:"projectId"`
	// TaskID 是所属任务 ID；任务删除后记录会被清理。
	TaskID string `json:"taskId"`
	// TaskName 是运行时的任务名快照，任务改名后历史仍可读。
	TaskName string `json:"taskName"`
	// Command 是运行时的命令快照。
	Command string `json:"command"`
	// StartedAt 是开始时刻。
	StartedAt time.Time `json:"startedAt"`
	// EndedAt 是结束时刻。
	EndedAt time.Time `json:"endedAt,omitzero"`
	// Status 是结束状态，取 RunStatus* 常量。
	Status string `json:"status"`
	// Code 是退出码；被停止时为 -1。
	Code int `json:"code"`
	// Attempt 是第几次尝试：1 表示首次运行，2 起为失败后的自动重试。
	Attempt int `json:"attempt,omitempty"`
	// Lines 是保留的输出行（只保留末尾 storage.HistoryLineLimit 行）。
	Lines []string `json:"lines,omitempty"`
	// Dropped 是输出超过上限、未能保留的更早行数，界面据此显式提示。
	Dropped int `json:"dropped,omitempty"`
}

// NormalizeSchedule 校验并规范化编辑草稿里的定时计划。
//
// 参数：
//   - draft：任务草稿（会被就地修正，清掉与当前模式无关的字段）；
//   - everyDraft：间隔分钟输入框的原始文本。
//
// 返回：配置合法时返回 nil；否则返回与界面提示一致的中文说明。
func NormalizeSchedule(draft *Task, everyDraft string) error {
	draft.ScheduleDailyAt = strings.TrimSpace(draft.ScheduleDailyAt)
	switch draft.ScheduleMode {
	case ScheduleInterval:
		minutes, err := strconv.Atoi(strings.TrimSpace(everyDraft))
		if err != nil || minutes < 1 || minutes > 7*24*60 {
			return fmt.Errorf("定时间隔需为 1–10080 分钟")
		}
		draft.ScheduleEvery, draft.ScheduleDailyAt = minutes, ""
		return nil
	case ScheduleDaily:
		if _, _, ok := ParseDailyAt(draft.ScheduleDailyAt); !ok {
			return fmt.Errorf("每天运行时间需为 HH:MM，例如 09:30")
		}
		draft.ScheduleEvery = 0
		return nil
	default:
		draft.ScheduleMode = ""
		draft.ScheduleEvery, draft.ScheduleDailyAt = 0, ""
		return nil
	}
}

// NormalizeRetry 校验并写入草稿的重试配置；输入留空按 0 处理。
//
// 参数：
//   - draft：任务草稿（会就地写入 RetryCount / RetryDelay）；
//   - retryDraft：重试次数输入框草稿；
//   - delayDraft：重试间隔秒数输入框草稿。
//
// 返回：配置合法时返回 nil；否则返回与界面提示一致的中文说明。
func NormalizeRetry(draft *Task, retryDraft, delayDraft string) error {
	count, err := parseOptionalDraftInt(retryDraft)
	if err != nil || count < 0 || count > MaxRetry {
		return fmt.Errorf("重试次数需为 0–%d", MaxRetry)
	}
	delay, err := parseOptionalDraftInt(delayDraft)
	if err != nil || delay < 0 || delay > MaxRetryDelay {
		return fmt.Errorf("重试间隔需为 0–%d 秒", MaxRetryDelay)
	}
	draft.RetryCount, draft.RetryDelay = count, delay
	return nil
}

// parseOptionalDraftInt 解析可留空的整数输入框。
//
// 参数：
//   - text：输入框原始文本。
//
// 返回：
//   - 解析后的整数，空串视为 0；
//   - 解析失败时的错误。
func parseOptionalDraftInt(text string) (int, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, nil
	}
	return strconv.Atoi(text)
}

// ParseDailyAt 解析 "HH:MM" 形式的每日运行时刻。
//
// 参数：
//   - at：待解析文本，如 "09:30"。
//
// 返回：
//   - hour：小时（0–23）；
//   - minute：分钟（0–59）；
//   - ok：解析是否成功。
func ParseDailyAt(at string) (hour, minute int, ok bool) {
	t, err := time.ParseInLocation("15:04", at, time.Local)
	if err != nil {
		return 0, 0, false
	}
	return t.Hour(), t.Minute(), true
}

// ParseEnvLines 把「每行一条 KEY=VALUE」的输入解析成环境变量列表，忽略空行。
//
// 参数：
//   - text：多行输入文本。
//
// 返回：去掉空白行后的行列表。
func ParseEnvLines(text string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}

// UngroupedTitle 是未分组任务的分段标题。
const UngroupedTitle = "未分组"

// Entry 是任务列表中的一行：分组标题或一个任务。
type Entry struct {
	Header   bool   // 为真表示分组标题行（不可选中）
	Title    string // 标题行的显示名（未分组时为 UngroupedTitle）
	Group    string // 分组规范名，未分组为空串
	Count    int    // 该组的任务数（仅标题行有效）
	TaskID   string // 任务 ID（仅任务行有效）
	TaskName string // 任务名（仅任务行有效，供列表无障碍标签使用）
}

// groupName 返回任务的分组名（去掉首尾空白，空白即未分组）。
//
// 参数：
//   - task：任务定义。
//
// 返回：规范化后的分组名；未分组为空串。
func groupName(task Task) string {
	return strings.TrimSpace(task.Group)
}

// groupTitle 返回分组在列表里的显示名；空分组显示为「未分组」。
//
// 参数：
//   - group：分组规范名。
//
// 返回：列表里显示的标题。
func groupTitle(group string) string {
	if group == "" {
		return UngroupedTitle
	}
	return group
}

// GroupEntries 生成任务列表的显示行：分组按名称升序排列，未分组放在最后；
// 组内保持任务在 p.Tasks 里的保存顺序；折叠的分组只保留标题行。
//
// 参数：
//   - tasks：项目里的任务，按保存顺序传入；
//   - collapsed：分组折叠状态，键是分组规范名；nil 表示全部展开。
//
// 返回：可直接交给 ui.List 渲染的行序列；没有任务时返回 nil。
func GroupEntries(tasks []Task, collapsed map[string]bool) []Entry {
	if len(tasks) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(tasks))
	named := make([]string, 0, len(tasks))
	hasUngrouped := false
	for _, task := range tasks {
		group := groupName(task)
		if group == "" {
			hasUngrouped = true
			continue
		}
		if seen[group] {
			continue
		}
		seen[group] = true
		named = append(named, group)
	}
	sort.Strings(named)
	if hasUngrouped {
		named = append(named, "") // 未分组始终排在有名字的分组之后
	}

	entries := make([]Entry, 0, len(tasks)+len(named))
	for _, group := range named {
		count := 0
		for _, task := range tasks {
			if groupName(task) == group {
				count++
			}
		}
		entries = append(entries, Entry{
			Header: true,
			Title:  groupTitle(group),
			Group:  group,
			Count:  count,
		})
		if collapsed[group] {
			continue
		}
		for _, task := range tasks {
			if groupName(task) == group {
				entries = append(entries, Entry{
					Group:    group,
					TaskID:   task.ID,
					TaskName: task.Name,
				})
			}
		}
	}
	return entries
}

// EntryIndex 返回选中任务在显示行里的行号；没有选中或不在列表里时返回 -1。
//
// 参数：
//   - entries：显示行序列；
//   - id：任务 ID。
//
// 返回：任务行的下标；未找到时为 -1。
func EntryIndex(entries []Entry, id string) int {
	if id == "" {
		return -1
	}
	for i, entry := range entries {
		if !entry.Header && entry.TaskID == id {
			return i
		}
	}
	return -1
}

// MoveInGroup 把任务在所属分组内前移或后移一位：与最近的同组任务交换位置，
// 跳过中间其他分组的任务。
//
// 参数：
//   - p：所属项目，顺序直接保存在 p.Tasks；
//   - taskID：目标任务 ID；
//   - delta：-1 前移，1 后移。
//
// 返回：发生交换时返回 true；任务不存在或已到组内首 / 尾时返回 false。
func MoveInGroup(p *Project, taskID string, delta int) bool {
	idx := -1
	for i, task := range p.Tasks {
		if task.ID == taskID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return false
	}
	group := groupName(p.Tasks[idx])
	for j := idx + delta; j >= 0 && j < len(p.Tasks); j += delta {
		if groupName(p.Tasks[j]) != group {
			continue
		}
		p.Tasks[idx], p.Tasks[j] = p.Tasks[j], p.Tasks[idx]
		return true
	}
	return false
}

// Neighbors 报告任务在所属分组内是否还有前一项与后一项，
// 供上移 / 下移按钮决定是否可用。
//
// 参数：
//   - tasks：项目里的任务，按保存顺序传入；
//   - taskID：目标任务 ID。
//
// 返回：
//   - hasPrev：组内是否还有前一项；
//   - hasNext：组内是否还有后一项。
func Neighbors(tasks []Task, taskID string) (hasPrev, hasNext bool) {
	idx := -1
	for i, task := range tasks {
		if task.ID == taskID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return false, false
	}
	group := groupName(tasks[idx])
	for j := idx - 1; j >= 0; j-- {
		if groupName(tasks[j]) == group {
			hasPrev = true
			break
		}
	}
	for j := idx + 1; j < len(tasks); j++ {
		if groupName(tasks[j]) == group {
			hasNext = true
			break
		}
	}
	return hasPrev, hasNext
}

// ByID 返回项目里指定 ID 的任务。
//
// 参数：
//   - p：所属项目；
//   - id：任务 ID。
//
// 返回：找到的任务与 true；不存在时返回零值与 false。
func ByID(p *Project, id string) (Task, bool) {
	for _, t := range p.Tasks {
		if t.ID == id {
			return t, true
		}
	}
	return Task{}, false
}

// ScheduleDue 判断任务在 now 是否该由定时器启动，并返回更新后的运行基准。
// last 为零表示首次检查：只把 now 记为基准、不立即运行，
// 避免应用启动瞬间把所有定时任务一起拉起来。
//
// 参数：
//   - task：任务定义（读取 ScheduleMode / ScheduleEvery / ScheduleDailyAt）；
//   - last：该任务上次自动运行的时间；零值表示还没登记过；
//   - now：当前时间。
//
// 返回：
//   - 第一个值：是否应该启动；
//   - 第二个值：写回的新基准时间。
func ScheduleDue(task Task, last, now time.Time) (bool, time.Time) {
	switch task.ScheduleMode {
	case ScheduleInterval:
		if task.ScheduleEvery <= 0 {
			return false, last
		}
		if last.IsZero() {
			return false, now
		}
		if now.Sub(last) >= time.Duration(task.ScheduleEvery)*time.Minute {
			return true, now
		}
		return false, last
	case ScheduleDaily:
		hour, minute, ok := ParseDailyAt(task.ScheduleDailyAt)
		if !ok {
			return false, last
		}
		target := time.Date(now.Year(), now.Month(), now.Day(), hour, minute, 0, 0, now.Location())
		if last.IsZero() {
			return false, now
		}
		if now.Before(target) || !last.Before(target) {
			return false, last
		}
		return true, now
	default:
		return false, last
	}
}

// ScheduleSummary 返回任务定时计划的一句话说明；不定时返回空串。
// 参数：
//   - task：任务定义。
//
// 返回：如「每 30 分钟」「每天 09:30」，不定时时为空串。
func ScheduleSummary(task Task) string {
	switch task.ScheduleMode {
	case ScheduleInterval:
		if task.ScheduleEvery <= 0 {
			return ""
		}
		if task.ScheduleEvery%60 == 0 {
			return "每 " + strconv.Itoa(task.ScheduleEvery/60) + " 小时"
		}
		return "每 " + strconv.Itoa(task.ScheduleEvery) + " 分钟"
	case ScheduleDaily:
		if _, _, ok := ParseDailyAt(task.ScheduleDailyAt); !ok {
			return ""
		}
		return "每天 " + task.ScheduleDailyAt
	default:
		return ""
	}
}

// ScheduleOptions 是编辑表单里「定时运行」下拉的选项，顺序与 ScheduleModeLabel 的映射一致。
var ScheduleOptions = []string{"不定时", "每隔一段时间", "每天固定时间"}

// ScheduleModeLabel 把存储里的模式值转成下拉显示文本。
//
// 参数：
//   - mode：Task.ScheduleMode 的取值。
//
// 返回：下拉显示文本；未知值按「不定时」处理。
func ScheduleModeLabel(mode string) string {
	switch mode {
	case ScheduleInterval:
		return ScheduleOptions[1]
	case ScheduleDaily:
		return ScheduleOptions[2]
	default:
		return ScheduleOptions[0]
	}
}

// ScheduleModeValue 把下拉显示文本转成存储里的模式值。
//
// 参数：
//   - label：下拉显示文本。
//
// 返回：ScheduleInterval / ScheduleDaily，或空串表示不定时。
func ScheduleModeValue(label string) string {
	switch label {
	case ScheduleOptions[1]:
		return ScheduleInterval
	case ScheduleOptions[2]:
		return ScheduleDaily
	default:
		return ""
	}
}
