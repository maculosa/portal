// 文件：deployplan_test.go
// 功能：验证部署计划的名称解析、歧义与共享 release 路径构造。
// 作者：Portal
// 日期：2026-12-05

package service

import (
	"strings"
	"testing"
	"time"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/storage"
)

// TestNewDeployPlanResolvesNames 验证项目/服务器唯一名称和项目级目录覆盖。
func TestNewDeployPlanResolvesNames(t *testing.T) {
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
		project.Name = "demo"
		project.Servers = []domain.ProjectServer{{ServerID: "s1", Dir: "/srv/app", Source: "dist"}}
	})
	store.AddServer(domain.Server{ID: "s1", Name: "prod", Host: "example.invalid", Dir: "/srv/default"})
	core := New(store)
	at := time.Date(2026, 12, 5, 12, 30, 45, 0, time.UTC)
	plan, err := core.NewDeployPlan("demo", "prod", at)
	if err != nil {
		t.Fatal(err)
	}
	if plan.ProjectName != "demo" || plan.ServerName != "prod" ||
		plan.Target.Dir != "/srv/app" || plan.ReleaseID != "20261205-123045" ||
		plan.CurrentDir != "/srv/app/current" {
		t.Fatalf("计划字段错误：%+v", plan)
	}
	if _, err := core.ResolveServer("missing"); err == nil {
		t.Fatal("未知服务器应报错")
	}
	if _, err := core.ResolveServer(" "); err == nil {
		t.Fatal("空服务器引用应报错")
	}
}

// TestNewDeployPlanRejectsAmbiguousServer 验证重名服务器不能被任意选中。
func TestNewDeployPlanRejectsAmbiguousServer(t *testing.T) {
	store, err := storage.LoadReadOnly(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	project, err := store.Add(t.TempDir(), "demo")
	if err != nil {
		t.Fatal(err)
	}
	store.Update(project.ID, func(project *domain.Project) {
		project.Servers = []domain.ProjectServer{{ServerID: "s1"}, {ServerID: "s2"}}
	})
	store.AddServer(domain.Server{ID: "s1", Name: "prod", Host: "one", Dir: "/one"})
	store.AddServer(domain.Server{ID: "s2", Name: "prod", Host: "two", Dir: "/two"})
	_, err = New(store).NewDeployPlan(project.ID, "prod", time.Now())
	if err == nil || !strings.Contains(err.Error(), "不唯一") {
		t.Fatalf("重名服务器应报歧义，得到 %v", err)
	}
}
