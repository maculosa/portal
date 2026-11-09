// 文件：servers.go
// 功能：服务器运行状态、远端执行与输出操作。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"portal/internal/platform"
	"portal/internal/storage"
	"portal/ui/shell/exec"
)

// 服务器页的参数与上限。
const (
	remoteMaxConcurrent    = 4                // 同一项目同时执行的远端命令数上限
	remoteHistoryLimit     = 10               // 每台服务器保留的历史命令条数
	remoteTestCommand      = "echo portal-ok" // 「测试连接」使用的固定命令
	remoteTestTimeout      = 15 * time.Second // 「测试连接」的总超时（ssh 自身另有 ConnectTimeout）
	defaultRemotePaneWidth = 240              // 引用列表默认宽度，可拖拽调整
)

// 服务器页输出区分段控件的取值。
const (
	outViewCommand       = 0 // 命令输出
	outViewDeploy        = 1 // 部署输出
	outViewDeployHistory = 2 // 部署历史
)

// remoteTest 是一台服务器「测试连接」的最近一次结果（只在内存里，重启后清空）。
type remoteTest struct {
	running bool          // 正在测试
	at      time.Time     // 完成时刻
	elapsed time.Duration // 往返耗时
	err     string        // 失败原因；空表示成功
}

// remoteState 是一个项目在「服务器」页签的状态。
type remoteState struct {
	selected      string                // 当前选中的服务器 ID
	cmd           string                // 命令输入
	history       map[string][]string   // 服务器 ID → 最近执行的命令（各 10 条，只在内存里）
	historySel    string                // 历史下拉当前选中的命令（选中即填入命令输入）
	runs          map[string]*exec.Run  // 服务器 ID → 运行状态（含输出缓冲）
	deploys       map[string]*deployRun // 服务器 ID → 部署状态（Phase 5b）
	adding        bool                  // 是否展开「＋ 引用服务器」的候选清单
	showDeploy    bool                  // 是否展开部署参数区
	excludesFor   string                // 排除规则草稿所属的服务器 ID（切换服务器时重载）
	excludesDraft string                // 排除规则草稿（每行一条）
	keepFor       string                // 保留版本数草稿所属的服务器 ID（切换服务器时重载）
	keepDraft     float64               // 保留版本数草稿（数字输入框用浮点）
	outView       int                   // 输出区显示：取 outView* 常量
	list          ui.ListState          // 引用列表
	listRow       int                   // 列表选中行（每帧由 selected 推出）

	deployHistID   string       // 正在查看的部署记录 ID；空表示停在历史列表
	deployHistRow  int          // 部署历史列表的选中行
	deployHistList ui.ListState // 部署历史列表
	deployHistOut  ui.ListState // 部署记录的输出列表

	batch         *deployBatch // 批量部署批次状态；nil 表示这个项目还没开始过批量（会话级）
	batchContinue bool         // 批量部署遇到失败后继续下一台（默认关闭即失败即停）
}

// runFor 返回某台服务器的运行状态，必要时创建。
func (s *remoteState) runFor(serverID string) *exec.Run {
	if r := s.runs[serverID]; r != nil {
		return r
	}
	r := &exec.Run{}
	s.runs[serverID] = r
	return r
}

// runningCount 返回正在执行的远端命令数。
func (s *remoteState) runningCount() int {
	n := 0
	for _, r := range s.runs {
		if r.Status == exec.StatusRunning {
			n++
		}
	}
	return n
}

// remoteStateOf 返回项目的服务器页状态，必要时创建。
func (a *App) remoteStateOf(id string) *remoteState {
	if s := a.remoteStates[id]; s != nil {
		return s
	}
	s := &remoteState{
		history: map[string][]string{},
		runs:    map[string]*exec.Run{},
		deploys: map[string]*deployRun{},

		deployHistRow: -1, // 历史列表初始不选中，点哪条看哪条
	}
	a.remoteStates[id] = s
	return s
}

// remotePaneWidth 返回设置里保存的引用列表宽度，未设置时用默认值。
func remotePaneWidth(s *storage.Store) float32 {
	if w := s.Settings().RemotePaneWidth; w > 0 {
		return w
	}
	return defaultRemotePaneWidth
}

// remoteTargetOf 构造远端执行目标：dir 非空时覆盖服务器默认目录（项目引用优先）。
func remoteTargetOf(srv *storage.Server, dir string) platform.RemoteTarget {
	if dir == "" {
		dir = srv.Dir
	}
	return platform.RemoteTarget{Host: srv.Host, Port: srv.Port, User: srv.User, Dir: dir}
}

// projectRefOf 返回项目对某台服务器的引用。
func projectRefOf(p *storage.Project, serverID string) (storage.ProjectServer, bool) {
	for _, ref := range p.Servers {
		if ref.ServerID == serverID {
			return ref, true
		}
	}
	return storage.ProjectServer{}, false
}

// runRemote 在项目引用的某台服务器上执行命令：
// 危险命令先二次确认，同一台服务器重复运行被忽略，并发上限 remoteMaxConcurrent。
func (a *App) runRemote(projectID, serverID string) {
	s := a.remoteStateOf(projectID)
	command := strings.TrimSpace(s.cmd)
	if command == "" {
		return // 空命令：按钮禁用，回车也走这里
	}
	if run := s.runs[serverID]; run != nil && run.Status == exec.StatusRunning {
		return // 同一台服务器已在运行
	}
	target, ok := a.remoteTargetFor(projectID, serverID)
	if !ok || strings.TrimSpace(target.Host) == "" {
		return // 未引用、服务器已删除或目标为空
	}
	if s.runningCount() >= remoteMaxConcurrent {
		a.notifyError(fmt.Sprintf("同时执行的远端命令已达上限 %d", remoteMaxConcurrent))
		return
	}
	if isDangerousCommand(command) {
		a.askRunRemote(projectID, serverID, command)
		return
	}
	a.startRemoteRun(projectID, serverID, command)
}

// remoteTargetFor 返回项目在某台服务器上的执行目标；
// 服务器已删除或项目未引用时返回 false。
func (a *App) remoteTargetFor(projectID, serverID string) (platform.RemoteTarget, bool) {
	p, ok := a.store.ByID(projectID)
	if !ok {
		return platform.RemoteTarget{}, false
	}
	ref, ok := projectRefOf(p, serverID)
	if !ok {
		return platform.RemoteTarget{}, false
	}
	srv, ok := a.store.ServerByID(serverID)
	if !ok {
		return platform.RemoteTarget{}, false
	}
	return remoteTargetOf(srv, ref.Dir), true
}

// askRunRemote 弹出危险命令的二次确认，确认后执行、取消则既不执行也不写入历史。
// 系统对话框会阻塞到用户作答，因此在后台协程里弹出；测试可注入 confirm 同步替换。
func (a *App) askRunRemote(projectID, serverID, command string) {
	name := serverID
	if srv, ok := a.store.ServerByID(serverID); ok {
		name = srv.Name
	}
	title := "在 " + name + " 上执行危险命令？"
	message := "命令：" + command + "\n\n这条命令可能造成破坏，确认执行吗？"
	if a.confirm != nil {
		if a.confirm(title, message) {
			a.startRemoteRun(projectID, serverID, command)
		}
		return
	}
	var confirmed bool
	a.asyncRun(func() error {
		result, err := mygo.Dialog.Message(mygo.MessageOptions{
			Parent:        a.win,
			Type:          mygo.MessageWarning,
			Title:         title,
			Message:       message,
			Buttons:       []string{"执行", "取消"},
			DefaultButton: 1, // Enter 落在「取消」，默认不误执行
			CancelButton:  1,
		})
		if err != nil {
			return err
		}
		confirmed = result.Button == 0
		return nil
	}, func(err error) {
		switch {
		case err != nil:
			a.notifyError("无法显示确认对话框：" + err.Error())
		case confirmed:
			a.startRemoteRun(projectID, serverID, command)
		}
	})
}

// startRemoteRun 真正启动一次远端执行并写入历史。
func (a *App) startRemoteRun(projectID, serverID, command string) {
	target, ok := a.remoteTargetFor(projectID, serverID)
	if !ok {
		return
	}
	s := a.remoteStateOf(projectID)
	run := s.runFor(serverID)
	err := a.startExecRun(run, command, exec.RecordMeta{}, exec.Finish{Notify: true},
		func(onLine func(string), onExit func(int, bool)) (platform.Session, error) {
			return a.remote.Start(target, command, onLine, func(code int, stopped bool) {
				// ssh 自己失败（无密钥、主机不可达等）时退出码是 255，给出可读提示。
				if code == 255 && !stopped {
					a.notifyError("连接失败：确认 ssh 免密可用，或用「在终端中打开」输密码")
				}
				onExit(code, stopped)
			})
		})
	if err != nil {
		a.notifyError("启动远端命令失败：" + err.Error())
		return
	}
	s.selected = serverID
	pushRemoteHistory(s, serverID, command)
}

// remoteStatusMarker 返回远端执行的状态标记：ssh 连接失败（退出码 255）用 !。
func remoteStatusMarker(t *ui.Theme, run *exec.Run) (string, ui.Color) {
	if isConnectFailure(run) {
		return "!", t.Danger
	}
	return statusMarker(t, run)
}

// remoteStatusText 返回远端执行的状态说明：连接失败单独标注，其余同共用文案。
func remoteStatusText(run *exec.Run) string {
	if isConnectFailure(run) {
		return "连接失败 · " + elapsedText(run.Elapsed())
	}
	return statusText(run)
}

// isConnectFailure 报告一次运行是否为 ssh 自身的连接失败。
func isConnectFailure(run *exec.Run) bool {
	return run != nil && run.Status == exec.StatusExited && run.Code == 255
}

// stopRemote 断开某台服务器上的执行；未在运行时是空操作。
func (a *App) stopRemote(projectID, serverID string) {
	s := a.remoteStateOf(projectID)
	if run := s.runs[serverID]; run != nil && run.Session != nil {
		run.Session.Stop()
		a.notifyWarn("已断开连接，远端进程可能仍在运行")
	}
}

// clearRemoteOutput 清空某台服务器的输出缓冲。
func (a *App) clearRemoteOutput(projectID, serverID string) {
	a.remoteStateOf(projectID).runFor(serverID).Out.Reset()
}

// copyRemoteOutput 把某台服务器的整段输出复制到剪贴板；没有输出时提示。
func (a *App) copyRemoteOutput(c *ui.Context, projectID, serverID string) {
	run := a.remoteStateOf(projectID).runs[serverID]
	text := ""
	if run != nil {
		text = run.Out.Text()
	}
	if text == "" {
		a.notify("没有可复制的输出")
		return
	}
	c.WriteClipboard(text)
	a.notifySuccess("已复制输出到剪贴板")
}

// pushRemoteHistory 记录一条执行过的命令：去重后置顶，最多保留 remoteHistoryLimit 条。
func pushRemoteHistory(s *remoteState, serverID, command string) {
	h := slices.DeleteFunc(s.history[serverID], func(c string) bool { return c == command })
	h = append([]string{command}, h...)
	if len(h) > remoteHistoryLimit {
		h = h[:remoteHistoryLimit]
	}
	s.history[serverID] = h
}

// dangerousPatterns 命中的命令在执行前需要二次确认。
var dangerousPatterns = []*regexp.Regexp{
	regexp.MustCompile(`\brm\s+-[a-z]*[rf]`),     // rm -rf、rm -f、rm -r
	regexp.MustCompile(`\bmkfs(\.[a-z0-9]+)?\b`), // mkfs、mkfs.ext4
	regexp.MustCompile(`\bdd\b`),                 // dd 裸写设备
	regexp.MustCompile(`\btruncate\b`),
	regexp.MustCompile(`\bshutdown\b`),
	regexp.MustCompile(`\breboot\b`),
	regexp.MustCompile(`\bkill\s+-9\b`),
	regexp.MustCompile(`\bsystemctl\s+(stop|restart|disable)\b`),
}
