// 文件：read.go
// 功能：只读列表查询用例与 CLI 安全 DTO：展平项目任务、关联名称、过滤部署历史。
//       不读取钥匙串，也不返回命令、环境变量、凭据、部署输出等敏感内容。
// 作者：Portal
// 日期：2026-12-04

package service

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"cc.banmao.portal/portal/internal/domain"
)

// ProjectListItem 是项目列表的只读行模型。
type ProjectListItem struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Path        string    `json:"path"`
	Description string    `json:"description,omitempty"`
	Owner       string    `json:"owner,omitempty"`
	Tags        []string  `json:"tags,omitempty"`
	TaskCount   int       `json:"taskCount"`
	ServerCount int       `json:"serverCount"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// ServerListItem 是服务器列表的只读行模型，不包含面板账号等资产明细。
type ServerListItem struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Host    string `json:"host"`
	Port    int    `json:"port,omitempty"`
	User    string `json:"user,omitempty"`
	Dir     string `json:"dir,omitempty"`
	Company string `json:"company,omitempty"`
	Region  string `json:"region,omitempty"`
	Status  string `json:"status"`
}

// TaskListItem 是任务列表的只读行模型。
// 刻意不包含 Command 与 Env，避免命令行内联密钥或环境变量进入终端日志。
type TaskListItem struct {
	ProjectID   string `json:"projectId"`
	ProjectName string `json:"projectName"`
	ID          string `json:"id"`
	Name        string `json:"name"`
	Group       string `json:"group,omitempty"`
	Dir         string `json:"dir,omitempty"`
	Schedule    string `json:"schedule,omitempty"`
}

// DeployHistoryFilter 是部署历史查询条件；空字符串表示不限制。
type DeployHistoryFilter struct {
	ProjectID string // 项目 ID；空表示全部项目
	ServerID  string // 服务器 ID；空表示全部服务器
}

// DeployHistoryItem 是部署历史的只读行模型，不包含部署配置、阶段明细和输出日志。
type DeployHistoryItem struct {
	ID          string    `json:"id"`
	ProjectID   string    `json:"projectId"`
	ProjectName string    `json:"projectName"`
	ServerID    string    `json:"serverId"`
	ServerName  string    `json:"serverName"`
	Status      string    `json:"status"`
	Stage       string    `json:"stage,omitempty"`
	Code        int       `json:"code,omitempty"`
	StartedAt   time.Time `json:"startedAt"`
	EndedAt     time.Time `json:"endedAt,omitzero"`
	Release     string    `json:"release,omitempty"`
	Commit      string    `json:"commit,omitempty"`
}

// ListProjects 返回全部项目的安全列表，保持存储中的显示顺序。
//
// 返回：非 nil 的项目行切片。
func (c *Core) ListProjects() []ProjectListItem {
	projects := c.store.Projects()
	items := make([]ProjectListItem, 0, len(projects))
	for _, project := range projects {
		items = append(items, ProjectListItem{
			ID:          project.ID,
			Name:        project.Name,
			Path:        project.Path,
			Description: project.Description,
			Owner:       project.Owner,
			Tags:        slices.Clone(project.Tags),
			TaskCount:   len(project.Tasks),
			ServerCount: len(project.Servers),
			CreatedAt:   project.CreatedAt,
			UpdatedAt:   project.UpdatedAt,
		})
	}
	return items
}

// ListServers 返回全部服务器的安全列表；未知或空状态统一显示为 running。
//
// 返回：非 nil 的服务器行切片。
func (c *Core) ListServers() []ServerListItem {
	servers := c.store.Servers()
	items := make([]ServerListItem, 0, len(servers))
	for _, server := range servers {
		status := server.Status
		if status == "" {
			status = domain.ServerStatusRunning
		}
		items = append(items, ServerListItem{
			ID:      server.ID,
			Name:    server.Name,
			Host:    server.Host,
			Port:    server.Port,
			User:    server.User,
			Dir:     server.Dir,
			Company: server.Company,
			Region:  server.Region,
			Status:  status,
		})
	}
	return items
}

// ListTasks 展平全部项目或指定项目下的任务。
//
// 参数：
//   - projectID：项目 ID；空字符串表示全部项目。
//
// 返回：任务行切片；项目不存在时返回错误。
func (c *Core) ListTasks(projectID string) ([]TaskListItem, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID != "" {
		if _, ok := c.store.ByID(projectID); !ok {
			return nil, fmt.Errorf("项目不存在：%s", projectID)
		}
	}
	items := make([]TaskListItem, 0)
	for _, project := range c.store.Projects() {
		if projectID != "" && project.ID != projectID {
			continue
		}
		for _, task := range project.Tasks {
			items = append(items, TaskListItem{
				ProjectID:   project.ID,
				ProjectName: project.Name,
				ID:          task.ID,
				Name:        task.Name,
				Group:       task.Group,
				Dir:         task.Dir,
				Schedule:    domain.ScheduleSummary(task),
			})
		}
	}
	return items, nil
}

// ListDeployHistory 返回过滤后的部署记录，最新在前。
//
// 参数：
//   - filter：项目与服务器过滤条件；空值表示不限。
//   - limit：最多返回条数，必须为正数。
//
// 返回：部署行切片；项目或服务器 ID 不存在、limit 非正数时返回错误。
func (c *Core) ListDeployHistory(filter DeployHistoryFilter, limit int) ([]DeployHistoryItem, error) {
	if limit <= 0 {
		return nil, fmt.Errorf("limit 必须为正整数，得到 %d", limit)
	}
	filter.ProjectID = strings.TrimSpace(filter.ProjectID)
	filter.ServerID = strings.TrimSpace(filter.ServerID)
	if filter.ProjectID != "" {
		if _, ok := c.store.ByID(filter.ProjectID); !ok {
			return nil, fmt.Errorf("项目不存在：%s", filter.ProjectID)
		}
	}
	if filter.ServerID != "" {
		if _, ok := c.store.ServerByID(filter.ServerID); !ok {
			return nil, fmt.Errorf("服务器不存在：%s", filter.ServerID)
		}
	}

	projects := c.projectNames()
	servers := c.serverNames()
	runs := c.store.DeployHistorySnapshot()
	items := make([]DeployHistoryItem, 0, min(limit, len(runs)))
	for _, run := range runs {
		if filter.ProjectID != "" && run.ProjectID != filter.ProjectID {
			continue
		}
		if filter.ServerID != "" && run.ServerID != filter.ServerID {
			continue
		}
		items = append(items, DeployHistoryItem{
			ID:          run.ID,
			ProjectID:   run.ProjectID,
			ProjectName: displayName(projects, run.ProjectID, run.ProjectID),
			ServerID:    run.ServerID,
			ServerName:  displayName(servers, run.ServerID, run.ServerName),
			Status:      run.Status,
			Stage:       run.Stage,
			Code:        run.Code,
			StartedAt:   run.StartedAt,
			EndedAt:     run.EndedAt,
			Release:     run.Release,
			Commit:      run.Commit,
		})
		if len(items) == limit {
			break
		}
	}
	return items, nil
}

// projectNames 返回项目 ID → 名称索引。
func (c *Core) projectNames() map[string]string {
	projects := c.store.Projects()
	names := make(map[string]string, len(projects))
	for _, project := range projects {
		names[project.ID] = project.Name
	}
	return names
}

// serverNames 返回服务器 ID → 当前名称索引。
func (c *Core) serverNames() map[string]string {
	servers := c.store.Servers()
	names := make(map[string]string, len(servers))
	for _, server := range servers {
		names[server.ID] = server.Name
	}
	return names
}

// displayName 优先使用当前名称，其次使用历史快照名或 ID。
//
// 参数：
//   - names：当前实体名称索引；
//   - id：实体 ID；
//   - fallback：历史记录中的名称快照，可能为空。
//
// 返回：用于展示的名称。
func displayName(names map[string]string, id, fallback string) string {
	if name := names[id]; name != "" {
		return name
	}
	if fallback != "" {
		return fallback
	}
	return id
}
