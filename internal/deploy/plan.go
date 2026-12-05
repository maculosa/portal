// 文件：plan.go
// 功能：部署执行计划的纯数据结构、目标解析与 release/current 路径规则。
//       GUI 流水线和 CLI 预检共用，不执行构建、SSH、rsync 或文件写入。
// 作者：Portal
// 日期：2026-12-05

// Package deploy 提供与界面和传输实现无关的部署计划规则。
package deploy

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/platform/remote"
)

// Plan 是一次部署的只读执行计划；阶段执行器只读它。
type Plan struct {
	ProjectID   string              // 项目稳定 ID
	ProjectName string              // 项目名称快照
	ServerID    string              // 服务器稳定 ID
	ServerName  string              // 服务器名称快照
	ProjectDir  string              // 本地项目根，也是构建工作目录
	Source      string              // 上传内容相对项目根的目录，用于历史快照
	Local       string              // 上传内容的本地绝对路径
	Target      remote.RemoteTarget // 远端目标，Dir 是部署基目录
	Build       string              // 本地构建命令，空表示跳过
	Excludes    []string            // rsync 排除规则
	Delete      bool                // 是否删除远端多余文件
	Post        string              // 远端发布后命令，空表示跳过
	Health      string              // 健康检查命令，空表示跳过
	AutoRoll    bool                // 健康检查失败后是否自动回滚
	Keep        int                 // 保留版本数，0 表示不清理
	Commit      string              // 本地 HEAD 短哈希，可为空
	CommitMsg   string              // HEAD 提交标题，可为空
	ReleaseID   string              // releases 下的版本目录名
	ReleaseDir  string              // 远端发布目录
	CurrentDir  string              // 远端 current 软链路径
}

// NewPlan 根据项目、服务器和项目引用构造计划，并校验静态目标配置。
// 本地源目录是否存在由调用方决定何时检查：GUI 允许构建阶段生成它，dry-run 会立即检查。
//
// 参数：
//   - project：已定位的项目；
//   - server：已定位且被项目引用的服务器；
//   - ref：项目对该服务器的部署配置；
//   - at：本次发布时刻。
//
// 返回：完整计划；Host 或远端目录为空时返回可直接展示的错误。
func NewPlan(project *domain.Project, server *domain.Server, ref domain.ProjectServer, at time.Time) (*Plan, error) {
	if strings.TrimSpace(server.Host) == "" {
		return nil, fmt.Errorf("服务器目标不能为空（Host 为空：%s）", server.Name)
	}
	target := TargetOf(server, ref.Dir)
	if strings.TrimSpace(target.Dir) == "" {
		return nil, fmt.Errorf("先在「远端目录」里设置部署目标目录（服务器：%s）", server.Name)
	}
	source := strings.TrimSpace(ref.Source)
	plan := &Plan{
		ProjectID: project.ID, ProjectName: project.Name,
		ServerID: server.ID, ServerName: server.Name,
		ProjectDir: project.Path, Source: source,
		Local: filepath.Join(project.Path, source), Target: target,
		Build: strings.TrimSpace(ref.Build), Excludes: ref.Excludes,
		Delete: ref.DeleteExtraneous, Post: strings.TrimSpace(ref.Post),
		Health: strings.TrimSpace(ref.Health), AutoRoll: ref.AutoRollback,
		Keep: ref.KeepReleases,
	}
	plan.SetReleaseAt(at)
	return plan, nil
}

// TargetOf 构造远端目标；dir 非空时覆盖服务器默认目录（项目引用优先）。
//
// 参数：
//   - server：全局服务器配置；
//   - dir：项目级远端目录，可为空。
//
// 返回：远端连接目标，不发起网络请求。
func TargetOf(server *domain.Server, dir string) remote.RemoteTarget {
	if strings.TrimSpace(dir) == "" {
		dir = server.Dir
	}
	return remote.RemoteTarget{Host: server.Host, Port: server.Port, User: server.User, Dir: dir}
}

// ProjectRefOf 返回项目对指定服务器的引用。
//
// 参数：
//   - project：项目配置；
//   - serverID：服务器稳定 ID。
//
// 返回：引用值；不存在时 ok=false。
func ProjectRefOf(project *domain.Project, serverID string) (ref domain.ProjectServer, ok bool) {
	for _, candidate := range project.Servers {
		if candidate.ServerID == serverID {
			return candidate, true
		}
	}
	return domain.ProjectServer{}, false
}

// SetReleaseAt 按发布时刻生成版本号及 release/current 路径。
//
// 参数：
//   - at：发布时刻，格式化为精确到秒的版本目录名。
//
// 返回：无；就地更新 ReleaseID、ReleaseDir 和 CurrentDir。
func (p *Plan) SetReleaseAt(at time.Time) {
	base := strings.TrimRight(p.Target.Dir, "/")
	p.ReleaseID = at.Format("20060102-150405")
	p.ReleaseDir = base + "/releases/" + p.ReleaseID
	p.CurrentDir = base + "/current"
}

// Stage 是预检中的一个将执行阶段。
type Stage struct {
	ID          string `json:"id"`          // 稳定阶段标识
	Name        string `json:"name"`        // 中文展示名
	Enabled     bool   `json:"enabled"`     // 按当前配置是否会执行
	Description string `json:"description"` // 无敏感命令正文的阶段说明
}

// Stages 返回与 GUI 流水线一致的阶段及跳过状态。
// prepare、sync、switch 始终执行；build/post/health/prune 由配置决定。
//
// 返回：按执行顺序排列的阶段列表。
func (p *Plan) Stages() []Stage {
	return []Stage{
		{ID: "build", Name: "构建", Enabled: p.Build != "", Description: "在本地项目根执行构建命令；未配置时跳过"},
		{ID: "prepare", Name: "准备远端目录", Enabled: true, Description: "创建本次 release 目录并检查连接权限"},
		{ID: "sync", Name: "上传", Enabled: true, Description: "同步本地源目录到 release 目录"},
		{ID: "switch", Name: "切换版本", Enabled: true, Description: "将 current 软链切换到本次 release"},
		{ID: "post", Name: "发布", Enabled: p.Post != "", Description: "在 current 目录执行发布后命令；未配置时跳过"},
		{ID: "health", Name: "健康检查", Enabled: p.Health != "", Description: "执行健康检查；未配置时跳过"},
		{ID: "prune", Name: "清理旧版本", Enabled: p.Keep > 0, Description: "按保留版本数清理旧 release；未配置时跳过"},
	}
}

// CheckLocalSource 检查上传源是否为已存在目录。
//
// 返回：目录不存在、不可访问或不是目录时返回可读错误。
func (p *Plan) CheckLocalSource() error {
	info, err := os.Stat(p.Local)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("本地内容必须是存在的目录：%s", p.Local)
	}
	return nil
}
