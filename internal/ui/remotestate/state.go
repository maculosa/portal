// 文件：state.go
// 功能：项目「服务器」页签的状态模型、部署流水线状态与纯逻辑。
//       视图在 shell 侧只读取导出的字段与常量；不依赖 App 与页面构建。
// 作者：Portal
// 日期：2026-11-09

package remotestate

import (
	"cc.banmao.portal/portal/internal/domain"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	execpkg "cc.banmao.portal/portal/internal/platform/exec"
	"cc.banmao.portal/portal/internal/platform/remote"
	"cc.banmao.portal/portal/internal/storage"
	"cc.banmao.portal/portal/internal/ui/exec"
)

// 服务器页的参数与上限。
const (
	MaxConcurrent    = 4   // 同一项目同时执行的远端命令数上限
	HistoryLimit     = 10  // 每台服务器保留的历史命令条数
	DefaultPaneWidth = 240 // 引用列表默认宽度，可拖拽调整
)

// 服务器页输出区分段控件的取值。
const (
	OutViewCommand       = 0 // 命令输出
	OutViewDeploy        = 1 // 部署输出
	OutViewDeployHistory = 2 // 部署历史
)

// 服务器页运行与部署的快捷键动作 ID；键位在外壳注册。
const (
	ActionRun    = "server.run"    // 运行 / 停止远端命令
	ActionDeploy = "server.deploy" // 一键部署 / 停止部署
)

// TestConnection 相关常量在 server 模块里；这里只保留部署与执行。

// State 是一个项目在「服务器」页签的状态。
type State struct {
	Selected      string               // 当前选中的服务器 ID
	Cmd           string               // 命令输入
	History       map[string][]string  // 服务器 ID → 最近执行的命令（各 10 条，只在内存里）
	HistorySel    string               // 历史下拉当前选中的命令（选中即填入命令输入）
	Runs          map[string]*exec.Run // 服务器 ID → 运行状态（含输出缓冲）
	Deploys       map[string]*DeployRun
	Adding        bool   // 是否展开「＋ 引用服务器」的候选清单
	ShowDeploy    bool   // 是否展开部署参数区
	ExcludesFor   string // 排除规则草稿所属的服务器 ID（切换服务器时重载）
	ExcludesDraft string // 排除规则草稿（每行一条）
	KeepFor       string // 保留版本数草稿所属的服务器 ID（切换服务器时重载）
	KeepDraft     float64
	OutView       int          // 输出区显示：取 OutView* 常量
	List          ui.ListState // 引用列表
	ListRow       int          // 列表选中行（每帧由 Selected 推出）

	DeployHistID   string       // 正在查看的部署记录 ID；空表示停在历史列表
	DeployHistRow  int          // 部署历史列表的选中行
	DeployHistList ui.ListState // 部署历史列表
	DeployHistOut  ui.ListState // 部署记录的输出列表

	Batch         *Batch // 批量部署批次状态；nil 表示这个项目还没开始过批量（会话级）
	BatchContinue bool   // 批量部署遇到失败后继续下一台（默认关闭即失败即停）
}

// RunFor 返回某台服务器的运行状态，必要时创建。
func (s *State) RunFor(serverID string) *exec.Run {
	if r := s.Runs[serverID]; r != nil {
		return r
	}
	r := &exec.Run{}
	s.Runs[serverID] = r
	return r
}

// RunningCount 返回正在执行的远端命令数。
func (s *State) RunningCount() int {
	n := 0
	for _, r := range s.Runs {
		if r.Status == exec.StatusRunning {
			n++
		}
	}
	return n
}

// DeployRunFor 返回某台服务器的部署状态，必要时创建。
func (s *State) DeployRunFor(serverID string) *DeployRun {
	if r := s.Deploys[serverID]; r != nil {
		return r
	}
	r := &DeployRun{}
	s.Deploys[serverID] = r
	return r
}

// SyncExcludesDraft 把排除规则草稿与当前服务器的引用同步（切换服务器时重载）。
func (s *State) SyncExcludesDraft(serverID string, ref *domain.ProjectServer) {
	if s.ExcludesFor == serverID {
		return
	}
	s.ExcludesFor = serverID
	s.ExcludesDraft = strings.Join(ref.Excludes, "\n")
}

// SyncKeepDraft 把保留版本数草稿与当前服务器的引用同步（切换服务器时重载）。
func (s *State) SyncKeepDraft(serverID string, ref *domain.ProjectServer) {
	if s.KeepFor == serverID {
		return
	}
	s.KeepFor = serverID
	s.KeepDraft = float64(ref.KeepReleases)
}

// PushHistory 记录一条执行过的命令：去重后置顶，最多保留 HistoryLimit 条。
func (s *State) PushHistory(serverID, command string) {
	h := slices.DeleteFunc(s.History[serverID], func(c string) bool { return c == command })
	h = append([]string{command}, h...)
	if len(h) > HistoryLimit {
		h = h[:HistoryLimit]
	}
	s.History[serverID] = h
}

// FollowBatchSwitch 在用户手动切换服务器时停止批次跟随。
func (s *State) FollowBatchSwitch(serverID string) {
	b := s.Batch
	if b == nil || b.Done || !b.Follow || serverID == b.Current {
		return
	}
	b.Follow = false
}

// PaneWidth 返回设置里保存的引用列表宽度，未设置时用默认值。
func PaneWidth(s *storage.Store) float32 {
	if w := s.Settings().RemotePaneWidth; w > 0 {
		return w
	}
	return DefaultPaneWidth
}

// TargetOf 构造远端执行目标：dir 非空时覆盖服务器默认目录（项目引用优先）。
func TargetOf(srv *domain.Server, dir string) remote.RemoteTarget {
	if dir == "" {
		dir = srv.Dir
	}
	return remote.RemoteTarget{Host: srv.Host, Port: srv.Port, User: srv.User, Dir: dir}
}

// ProjectRefOf 返回项目对某台服务器的引用。
func ProjectRefOf(p *domain.Project, serverID string) (domain.ProjectServer, bool) {
	for _, ref := range p.Servers {
		if ref.ServerID == serverID {
			return ref, true
		}
	}
	return domain.ProjectServer{}, false
}

// RefIndex 返回项目里对某台服务器的引用下标；未引用时返回 -1。
func RefIndex(p *domain.Project, serverID string) int {
	for i, ref := range p.Servers {
		if ref.ServerID == serverID {
			return i
		}
	}
	return -1
}

// Step 是部署流水线的阶段。
type Step int

const (
	StepIdle    Step = iota // 未开始
	StepBuild               // 本地构建（命令为空则跳过）
	StepPrepare             // 远端建发布目录（顺便验证连接与权限）
	StepSync                // rsync 上传到发布目录
	StepSwitch              // 把 current 软链切到本次发布
	StepPost                // 远端发布后命令（命令为空则跳过）
	StepHealth              // 远端健康检查（命令为空则跳过）
	StepPrune               // 清理远端旧版本目录（未配置保留数则跳过）
	StepDone                // 全部阶段完成

	StepRollback // 单独的回滚：把 current 切回上一个发布版本
)

// StepName 返回阶段在界面上的名字；未开始时为空串。
func StepName(step Step) string {
	switch step {
	case StepBuild:
		return "构建"
	case StepPrepare:
		return "准备远端目录"
	case StepSync:
		return "上传"
	case StepSwitch:
		return "切换版本"
	case StepPost:
		return "发布"
	case StepHealth:
		return "健康检查"
	case StepPrune:
		return "清理旧版本"
	case StepRollback:
		return "回滚"
	default:
		return ""
	}
}

// DeployRun 是一次部署的状态（一个「项目 × 服务器」同一时刻只允许一次）。
type DeployRun struct {
	Step       Step            // 当前阶段
	Out        exec.Buffer     // 全部阶段的输出（阶段标题分隔）
	List       ui.ListState    // 输出列表（跟随末尾）
	Status     exec.Status     // 复用共用的运行状态
	Code       int             // 结束阶段的退出码
	Started    time.Time       // 开始时刻
	Ended      time.Time       // 结束时刻；进行中为零值
	Err        string          // 启动失败等非退出码原因
	Session    execpkg.Session // 当前阶段的会话（用于停止）
	ShowHidden bool            // 是否已展开被折叠的更早输出
	Stages     []StageTiming   // 已结束阶段的耗时，结束后写入部署历史
	StageAt    time.Time       // 当前阶段的开始时刻；零值表示没有阶段在计时
	Recorded   bool            // 本次部署是否已写入部署历史（避免重复记录）
}

// StageTiming 记录一个阶段的耗时与退出码，供结束后写入部署历史。
type StageTiming struct {
	Step Step          // 阶段
	Dur  time.Duration // 耗时
	Code int           // 退出码
}

// FinishStage 记下当前阶段的耗时并停止计时；没有阶段在计时时忽略。
func (r *DeployRun) FinishStage(code int) {
	if r.StageAt.IsZero() {
		return
	}
	r.Stages = append(r.Stages, StageTiming{Step: r.Step, Dur: time.Since(r.StageAt), Code: code})
	r.StageAt = time.Time{}
}

// Elapsed 返回部署耗时：进行中算到此刻，结束后算到结束时刻。
func (r *DeployRun) Elapsed() time.Duration { return exec.ElapsedOf(r.Started, r.Ended) }

// Plan 是一次部署的执行计划：校验通过后组装，流水线各阶段只读它。
type Plan struct {
	projectID  string
	serverID   string
	serverName string
	projectDir string              // 本地项目根（构建的工作目录）
	source     string              // 上传内容在项目内的相对目录（历史快照用）
	local      string              // 上传内容的本地绝对目录
	target     remote.RemoteTarget // 远端目标（Dir 为基目录）
	build      string              // 本地构建命令（可空）
	excludes   []string            // 上传排除规则
	delete     bool                // 上传时删除远端多余文件
	post       string              // 远端发布后命令（可空）
	health     string              // 远端健康检查命令（可空）
	autoRoll   bool                // 健康检查失败时是否自动回滚
	keep       int                 // 远端保留的发布版本数；0 表示不清理
	commit     string              // 部署时本地 HEAD 的短哈希（非 git 仓库为空）
	commitMsg  string              // 部署时 HEAD 提交的标题
	releaseID  string              // 本次发布的版本号（releases 下的目录名；回滚为空）
	releaseDir string              // 远端发布目录：<基目录>/releases/<版本号>
	currentDir string              // 远端 current 软链：<基目录>/current
	batch      string              // 批量部署的批次号；单独部署为空
	batchIndex int                 // 本台在批次里的台号（1 起始）；0 表示不在批次里
	batchTotal int                 // 批次的目标服务器数；0 表示不在批次里
}

// SetReleaseAt 按给定时刻生成本次发布的版本号与相关远端目录。
//
// 参数：at 是发布时刻，格式化成精确到秒的版本号。
// 返回：无。就地更新 releaseID、releaseDir 与 currentDir。
//
// 每个版本一个独立目录，current 软链只在切换阶段更新：上传失败时线上仍是旧版本，
// 回滚只需把软链切回去。批量部署在每台开始时重新调用，让每台用自己的发布时刻。
func (p *Plan) SetReleaseAt(at time.Time) {
	base := strings.TrimRight(p.target.Dir, "/")
	p.releaseID = at.Format("20060102-150405")
	p.releaseDir = base + "/releases/" + p.releaseID
	p.currentDir = base + "/current"
}

// Batch 是一次批量部署的批次状态（一个项目同一时刻只允许一个批次）。
type Batch struct {
	ID          string  // 批次号：开始时刻的时间戳，写入每条部署记录
	ProjectID   string  // 所属项目 ID
	Plans       []*Plan // 全部目标的执行计划，按项目引用的先后排列
	Total       int     // 目标服务器数（开始时确定，停止后不变）
	Index       int     // 已开始执行的台数，也是当前台号的 1 基下标
	Current     string  // 当前正在部署的服务器 ID；空表示没有在执行
	CurrentName string  // 当前服务器名，供批次状态条显示
	Succeeded   int     // 已成功台数
	Failed      int     // 已失败台数
	StopOnFail  bool    // 失败即停；false 表示失败后继续下一台
	Stopping    bool    // 已请求停止：当前这台结束后不再开始下一台
	Stopped     bool    // 是否由用户主动停止（用于区分「失败即停」）
	Done        bool    // 批次是否已结束（结束后仍保留汇总）
	Follow      bool    // 是否跟随当前服务器；用户手动切换后置 false
}

// Finish 把批次标记为结束并清空当前目标。
func (b *Batch) Finish() {
	b.Done = true
	b.Current, b.CurrentName = "", ""
}

// DeployBusy 报告项目里是否有单台部署正在运行。
func DeployBusy(s *State) bool {
	for _, run := range s.Deploys {
		if run != nil && run.Status == exec.StatusRunning {
			return true
		}
	}
	return false
}

// CheckSource 在上传前检查本地内容目录（构建阶段可能才把它生成出来）。
func CheckSource(plan *Plan) error {
	fi, err := os.Stat(plan.local)
	if err != nil || !fi.IsDir() {
		return fmt.Errorf("本地内容必须是存在的目录：%s", plan.local)
	}
	return nil
}

// BatchStatusText 返回批次状态条的文案：进行中给出进度与策略，结束后给出汇总。
//
// 参数：b 是批次状态，可为 nil。
// 返回：空串表示没有批次可显示。
func BatchStatusText(b *Batch) string {
	if b == nil {
		return ""
	}
	if b.Done {
		switch {
		case b.Stopped:
			return fmt.Sprintf("批量部署已停止 · 成功 %d/%d", b.Succeeded, b.Total)
		case b.Failed > 0:
			return fmt.Sprintf("批量部署结束 · 成功 %d/%d，失败 %d 台", b.Succeeded, b.Total, b.Failed)
		default:
			return fmt.Sprintf("批量部署完成 · 成功 %d/%d", b.Succeeded, b.Total)
		}
	}
	policy := "失败即停"
	if !b.StopOnFail {
		policy = "继续下一台"
	}
	return fmt.Sprintf("批量部署 %d/%d · 当前：%s · %s", b.Index, b.Total, b.CurrentName, policy)
}

// RollbackScript 返回回滚脚本：版本目录按时间戳命名，排序即发布先后，
// 取严格早于当前版本的最新一个切过去；没有可回滚的版本时以退出码 3 结束。
//
// 参数：base 是远端基目录，其下有 releases/<版本号> 与 current 软链。
// 返回：可直接交给远端 shell 执行的多行脚本。
func RollbackScript(base string) string {
	return strings.Join([]string{
		"set -e",
		"cd " + remote.QuoteRemotePath(base),
		`cur=$(basename "$(readlink current 2>/dev/null || true)")`,
		`prev=$(ls -1 releases 2>/dev/null | sort | awk -v c="$cur" '$0 < c' | tail -n 1)`,
		`if [ -z "$prev" ]; then echo "没有更早的发布版本可回滚" >&2; exit 3; fi`,
		`ln -sfn "$PWD/releases/$prev" "$PWD/current"`,
		`echo "已回滚到 $prev"`,
	}, "\n")
}

// PruneScript 返回清理旧版本的脚本：按版本号倒序保留最近 keep 个目录，
// 且永不删除 current 指向的版本与它的上一个版本（回滚目标）。
//
// 参数：
//   - base：远端基目录，其下有 releases/<版本号> 与 current 软链；
//   - keep：要保留的版本目录数（调用方保证大于 0）。
//
// 返回：可直接交给远端 shell 执行的多行脚本；删除动作逐条回显。
func PruneScript(base string, keep int) string {
	return strings.Join([]string{
		"set -e",
		"cd " + remote.QuoteRemotePath(base),
		`cur=$(basename "$(readlink current 2>/dev/null || true)")`,
		`prev=$(ls -1 releases 2>/dev/null | sort | awk -v c="$cur" '$0 < c' | tail -n 1)`,
		fmt.Sprintf("keep=%d", keep),
		`count=0`,
		`for v in $(ls -1 releases 2>/dev/null | sort -r); do`,
		`  count=$((count + 1))`,
		`  if [ "$count" -le "$keep" ]; then continue; fi`,
		`  if [ "$v" = "$cur" ] || [ "$v" = "$prev" ]; then continue; fi`,
		`  rm -rf "releases/$v"`,
		`  echo "已清理旧版本 $v"`,
		`done`,
	}, "\n")
}

// Echo 返回上传阶段回显用的命令摘要（真正执行的 argv 在 core 里构造）。
func Echo(plan *Plan) string {
	dest := plan.target.Host
	if plan.target.User != "" {
		dest = plan.target.User + "@" + dest
	}
	echo := fmt.Sprintf("rsync -avz %s/ → %s:%s/", plan.local, dest, plan.releaseDir)
	if plan.delete {
		echo += "（--delete）"
	}
	if n := len(plan.excludes); n > 0 {
		echo += fmt.Sprintf("，排除 %d 条", n)
	}
	return echo
}
