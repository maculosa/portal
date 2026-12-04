// 文件：read_test.go
// 功能：验证只读查询 DTO 的字段白名单、任务展平、名称关联、过滤和参数错误。
// 作者：Portal
// 日期：2026-12-04

package service

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/storage"
)

// TestReadListsExcludeSensitiveFields 验证项目、服务器和任务列表不泄露命令、环境变量或面板信息。
func TestReadListsExcludeSensitiveFields(t *testing.T) {
	core := newReadOnlyCore(t)
	projects := core.ListProjects()
	if len(projects) != 1 || projects[0].TaskCount != 1 || projects[0].ServerCount != 1 {
		t.Fatalf("项目统计错误：%+v", projects)
	}
	servers := core.ListServers()
	if len(servers) != 2 || servers[0].Status != domain.ServerStatusRunning {
		t.Fatalf("服务器列表或默认状态错误：%+v", servers)
	}
	tasks, err := core.ListTasks("")
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 1 || tasks[0].ProjectName != "demo" || tasks[0].Schedule != "每 30 分钟" {
		t.Fatalf("任务展平或定时摘要错误：%+v", tasks)
	}

	payload, err := json.Marshal(struct {
		Projects []ProjectListItem `json:"projects"`
		Servers  []ServerListItem  `json:"servers"`
		Tasks    []TaskListItem    `json:"tasks"`
	}{projects, servers, tasks})
	if err != nil {
		t.Fatal(err)
	}
	text := string(payload)
	for _, forbidden := range []string{"secret-command", "SECRET_ENV", "panelAccount", "password", "notes"} {
		if strings.Contains(text, forbidden) {
			t.Errorf("只读 JSON 不应包含 %q：%s", forbidden, text)
		}
	}
}

// TestListTasksUnknownProject 验证未知项目 ID 会报错。
func TestListTasksUnknownProject(t *testing.T) {
	core := newReadOnlyCore(t)
	if _, err := core.ListTasks("missing"); err == nil || !strings.Contains(err.Error(), "项目不存在") {
		t.Fatalf("未知项目应返回明确错误，得到 %v", err)
	}
}

// TestListDeployHistoryFiltersAndLimit 验证部署历史关联名称、过滤、limit 与敏感字段排除。
func TestListDeployHistoryFiltersAndLimit(t *testing.T) {
	core := newReadOnlyCore(t)
	items, err := core.ListDeployHistory(DeployHistoryFilter{}, 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("应有两条部署记录，得到 %+v", items)
	}
	if items[0].ID != "new" || items[0].ProjectName != "demo" || items[0].ServerName != "production" {
		t.Fatalf("最新记录或名称关联错误：%+v", items[0])
	}

	filtered, err := core.ListDeployHistory(DeployHistoryFilter{ServerID: "  srv-2  "}, 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(filtered) != 1 || filtered[0].ID != "old" {
		t.Fatalf("服务器过滤错误：%+v", filtered)
	}
	limited, err := core.ListDeployHistory(DeployHistoryFilter{}, 1)
	if err != nil || len(limited) != 1 || limited[0].ID != "new" {
		t.Fatalf("limit 应保留最新一条：%+v, %v", limited, err)
	}
	if _, err := core.ListDeployHistory(DeployHistoryFilter{}, 0); err == nil {
		t.Fatal("limit=0 应报错")
	}
	if _, err := core.ListDeployHistory(DeployHistoryFilter{ProjectID: "missing"}, 1); err == nil {
		t.Fatal("未知项目过滤应报错")
	}
	if _, err := core.ListDeployHistory(DeployHistoryFilter{ServerID: "missing"}, 1); err == nil {
		t.Fatal("未知服务器过滤应报错")
	}

	payload, err := json.Marshal(items)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"secret-log", "secret-post", "config", "lines", "message"} {
		if strings.Contains(strings.ToLower(string(payload)), forbidden) {
			t.Errorf("部署 JSON 不应包含 %q：%s", forbidden, payload)
		}
	}
}

// newReadOnlyCore 构造含项目、服务器、任务与两条部署记录的临时 service。
//
// 参数：
//   - t：测试上下文。
//
// 返回：已加载测试数据的 Core。
func newReadOnlyCore(t *testing.T) *Core {
	t.Helper()
	store, err := storage.LoadReadOnly(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	project, err := store.Add(t.TempDir(), "demo")
	if err != nil {
		t.Fatal(err)
	}
	store.Update(project.ID, func(project *domain.Project) {
		project.ID = "p1"
		project.Notes = "private notes"
		project.Tasks = []domain.Task{{
			ID: "task-1", Name: "build", Command: "echo secret-command",
			Env: []string{"TOKEN=SECRET_ENV"}, ScheduleMode: domain.ScheduleInterval, ScheduleEvery: 30,
		}}
		project.Servers = []domain.ProjectServer{{ServerID: "srv-1"}}
	})
	store.AddServer(domain.Server{
		ID: "srv-1", Name: "production", Host: "example.com",
		Panels: []domain.Panel{{Account: "panelAccount"}},
	})
	store.AddServer(domain.Server{ID: "srv-2", Name: "backup", Host: "backup.example.com"})
	base := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	for _, run := range []domain.DeployRecord{
		{ID: "old", ProjectID: "p1", ServerID: "srv-2", ServerName: "old-name", StartedAt: base, Lines: []string{"secret-log"}, Config: domain.DeployConfig{Post: "secret-post"}},
		{ID: "new", ProjectID: "p1", ServerID: "srv-1", StartedAt: base.Add(time.Hour), Status: domain.DeployStatusSucceeded},
	} {
		store.AppendDeploy(run)
	}
	return New(store)
}
