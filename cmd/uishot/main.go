//go:build darwin

// 文件：cmd/uishot/main.go
// 功能：可复用的原生 UI 截图验证程序。用隔离的临时数据目录启动真实外壳
//
//	（跳过引导、种入一个项目直接显示概览），配合 mygo automation 插件
//	通过 Unix socket 截图，供与 docs/prototypes 原型比对。
//
// 用法：
//
//	go build -o /tmp/uishot ./cmd/uishot
//	MYGO_AUTOMATION=/tmp/uishot-$$.sock /tmp/uishot &
//	python3 cmd/uishot/client.py /tmp/uishot-$$.sock .mygo
//
// 可选环境变量：
//   - UISHOT_PROJECT：种子项目路径（默认取当前工作目录）。
//   - UISHOT_KEEP_DATA=1：退出时保留临时数据目录（默认删除）。
//
// 注意：只读验证工具，绝不读写真实用户数据目录。
package main

import (
	"log"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/egoist/mygo"
	_ "github.com/egoist/mygo/plugins/automation" // MYGO_AUTOMATION 指定 socket 时启用自动化
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/storage"
	"cc.banmao.portal/portal/internal/ui/shell"
)

// darwinMajorVersion 返回 macOS 主版本号（与 cmd/portal 保持一致的材质选择）。
func darwinMajorVersion() int {
	v, err := syscall.Sysctl("kern.osproductversion")
	if err != nil {
		return 0
	}
	major, _, _ := strings.Cut(v, ".")
	n, err := strconv.Atoi(major)
	if err != nil {
		return 0
	}
	return n
}

func liquidGlassVibrancy() mygo.Vibrancy {
	if darwinMajorVersion() >= 26 {
		return mygo.VibrancyGlass
	}
	return mygo.VibrancySidebar
}

// seed 在隔离目录里写入最小数据：标记引导已完成 + 一个项目（最近打开），
// 让 shell.New 恢复路由时直接进入该项目的概览页。
func seed(dir, projectPath string) error {
	s, err := storage.Load(dir)
	if err != nil {
		return err
	}
	if os.Getenv("UISHOT_ONBOARD") != "1" {
		s.SetOnboarded()
	}
	p, err := s.Add(projectPath, "")
	if err != nil {
		return err
	}
	p.LastOpenedAt = time.Now()
	// 种入一组任务与运行记录，让任务页、运行概览、Git/文档页的占位区域都能看到真实内容。
	dev := storage.NewID()
	test := storage.NewID()
	build := storage.NewID()
	s.Update(p.ID, func(pr *domain.Project) {
		pr.Tasks = []domain.Task{
			{ID: dev, Name: "dev", Command: "pnpm dev", Group: "开发"},
			{ID: test, Name: "test", Command: "go test ./...", Group: "开发"},
			{ID: build, Name: "build", Command: "make build", Group: "构建与发布"},
		}
	})
	now := time.Now()
	runs := []domain.RunRecord{
		{ProjectID: p.ID, TaskID: dev, TaskName: "dev", Command: "pnpm dev",
			StartedAt: now.Add(-2 * time.Hour), EndedAt: now.Add(-2*time.Hour + 90*time.Second),
			Status: domain.RunStatusExited, Code: 0,
			Lines: []string{"VITE v5.4.2  ready in 312 ms", "Local: http://localhost:5173/"}},
		{ProjectID: p.ID, TaskID: test, TaskName: "test", Command: "go test ./...",
			StartedAt: now.Add(-3 * time.Hour), EndedAt: now.Add(-3*time.Hour + 1800*time.Millisecond),
			Status: domain.RunStatusExited, Code: 0, Lines: []string{"ok  all packages"}},
		{ProjectID: p.ID, TaskID: build, TaskName: "build", Command: "make build",
			StartedAt: now.Add(-26 * time.Hour), EndedAt: now.Add(-26*time.Hour + 4200*time.Millisecond),
			Status: domain.RunStatusExited, Code: 0, Lines: []string{"built bin/portal"}},
		{ProjectID: p.ID, TaskID: test, TaskName: "test", Command: "go test ./...",
			StartedAt: now.Add(-28 * time.Hour), EndedAt: now.Add(-28*time.Hour + 900*time.Millisecond),
			Status: domain.RunStatusExited, Code: 1, Lines: []string{"FAIL  shell"}},
	}
	for _, rec := range runs {
		s.AppendRun(rec)
	}
	// 再铺两周的稀疏运行记录，让概览的 14 天柱状图与原型一样有连续形态。
	spread := []struct {
		task string
		name string
		cmd  string
		days int
		code int
		dur  time.Duration
		hour int
	}{
		{dev, "dev", "pnpm dev", 1, 0, 95 * time.Second, 9},
		{test, "test", "go test ./...", 2, 0, 2 * time.Second, 10},
		{build, "build", "make build", 3, 0, 5 * time.Second, 11},
		{test, "test", "go test ./...", 4, 1, 900 * time.Millisecond, 14},
		{dev, "dev", "pnpm dev", 5, 0, 80 * time.Second, 8},
		{build, "build", "make build", 6, 0, 4 * time.Second, 15},
		{test, "test", "go test ./...", 7, 0, 1800 * time.Millisecond, 9},
		{dev, "dev", "pnpm dev", 8, 0, 110 * time.Second, 10},
		{test, "test", "go test ./...", 9, 0, 2100 * time.Millisecond, 16},
		{build, "build", "make build", 10, 0, 6 * time.Second, 12},
		{test, "test", "go test ./...", 11, 1, 1200 * time.Millisecond, 13},
		{dev, "dev", "pnpm dev", 12, 0, 70 * time.Second, 11},
		{build, "build", "make build", 13, 0, 3 * time.Second, 9},
	}
	for i := len(spread) - 1; i >= 0; i-- {
		item := spread[i]
		day := time.Date(now.Year(), now.Month(), now.Day()-item.days, item.hour, 20, 0, 0, time.Local)
		s.AppendRun(domain.RunRecord{
			ProjectID: p.ID, TaskID: item.task, TaskName: item.name, Command: item.cmd,
			StartedAt: day, EndedAt: day.Add(item.dur),
			Status: domain.RunStatusExited, Code: item.code,
			Lines: []string{"$ " + item.cmd, "done"},
		})
	}
	// 种入服务器、账号与引用，让服务器/账号页签与两个全局模块有内容可核对。
	srv := domain.Server{
		ID: storage.NewID(), Name: "生产 web 1", Host: "43.139.10.21", User: "deploy",
		Dir: "/var/www/portal", Status: "running", Company: "斑马工作室",
		Vendor: "腾讯云", Region: "广州", Tags: []string{"web", "生产"},
		Spec: domain.ServerSpec{CPU: "2", Memory: "4", Disk: "80", Bandwidth: "5",
			OS: "Ubuntu 22.04 LTS", Expiry: "2026-12-31"},
		Panels: []domain.Panel{{ID: "bt", Kind: "bt", Label: "宝塔面板", URL: "https://43.139.10.21:8888"}},
		Notes:  "生产机只允许在 10:00–22:00 部署。",
	}
	s.AddServer(srv)
	acc := domain.Account{
		ID: storage.NewID(), Name: "宝塔", URL: "https://43.139.10.21:8888",
		ServerID: srv.ID,
		Credentials: []domain.Credential{{ID: storage.NewID(), Account: "admin",
			Notes: "生产面板"}},
	}
	s.AddAccount(acc)
	s.Update(p.ID, func(pr *domain.Project) {
		pr.Owner = "斑马工作室"
		pr.Servers = []domain.ProjectServer{{ServerID: srv.ID, Health: "curl -fsS /healthz"}}
		pr.Accounts = []domain.ProjectAccount{{AccountID: acc.ID}}
	})
	s.AppendDeploy(domain.DeployRecord{
		ID: storage.NewID(), ProjectID: p.ID, ServerID: srv.ID, ServerName: srv.Name,
		StartedAt: now.Add(-24 * time.Hour), EndedAt: now.Add(-24*time.Hour + 18*time.Second),
		Status: domain.DeployStatusSucceeded, Release: "20261117-143012",
		Commit: "a91f3c2", CommitSubject: "chore(release): v1.7.3",
		Stages: []domain.DeployStageRecord{
			{Step: "build", DurationMS: 3200}, {Step: "sync", DurationMS: 9800},
			{Step: "switch", DurationMS: 1200}, {Step: "health", DurationMS: 800},
		},
		Lines: []string{"== 构建 ==", "built bin/portal", "== 上传 ==", "sent 12 files", "== 健康 ==", "200 OK"},
	})
	if err := s.SaveHistory(); err != nil {
		return err
	}
	if err := s.SaveDeployHistory(); err != nil {
		return err
	}
	return s.Save()
}

func main() {
	// 临时数据目录必须在 main 作用域内持有，defer 才会覆盖整个 App 生命周期
	// （若在 WhenReady 闭包里 defer，闭包一返回目录就被删掉，后续 Persist 全部失败）。
	dir, err := os.MkdirTemp("", "uishot-data-")
	if err != nil {
		log.Fatal(err)
	}
	if os.Getenv("UISHOT_KEEP_DATA") != "1" {
		defer func() {
			if err := os.RemoveAll(dir); err != nil {
				log.Printf("清理临时数据目录失败：%v", err)
			}
		}()
	}
	mygo.App.WhenReady(func() {
		projectPath := os.Getenv("UISHOT_PROJECT")
		if projectPath == "" {
			wd, err := os.Getwd()
			if err != nil {
				log.Fatal(err)
			}
			projectPath = wd
		}
		if err := seed(dir, projectPath); err != nil {
			log.Fatal(err)
		}
		app, err := shell.New(dir)
		if err != nil {
			log.Fatal(err)
		}
		// 启动即应用外观（Graphite v2 恒为深色）；须在创建窗口前应用。
		app.ApplyStoredTheme()
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:  "Portal",
			Width:  1440, // 匹配原型 docs/prototypes/portal-main-graphite.png
			Height: 900,
			// 不设 StateKey：每次都以固定尺寸启动，不受历史窗口状态影响。
			TitleBarStyle:   mygo.TitleBarHidden,
			Transparent:     true,
			Vibrancy:        liquidGlassVibrancy(),
			VibrancyTint:    "light-dark(rgba(255,255,255,0.06), rgba(0,0,0,0.18))",
			AutoHideMenuBar: true,
			Content:         ui.View(app.View),
			Hidden:          false,
		})
		app.SetWindow(win)
		win.OnClosed(app.MainWindowClosed)
		mygo.App.SetMenu(app.Menu())
		mygo.App.OnQuit(app.Flush)
		win.OnReadyToShow(func() {
			win.Show()
			if os.Getenv("UISHOT_ONBOARD") == "1" {
				app.ShowOnboardWindow()
			}
			if os.Getenv("UISHOT_SETTINGS") == "1" {
				time.AfterFunc(600*time.Millisecond, app.OpenSettingsWindow)
			}
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
