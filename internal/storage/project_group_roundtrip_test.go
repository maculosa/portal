// 文件：internal/storage/project_group_roundtrip_test.go
// 功能：项目新增 omitempty 分组与文档排除字段的旧 JSON 兼容与落盘往返测试。
// 作者：Portal
// 日期：2026-12-28

package storage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"cc.banmao.portal/portal/internal/domain"
)

func TestProjectGroupFieldsRoundTripAndLegacy(t *testing.T) {
	dir := t.TempDir()
	// 1. 旧 JSON（不含新字段，version=2）加载后新字段为空且不升 Version。
	legacyJSON := `{"version":2,"settings":{},"projects":[{"id":"p1","name":"旧项目","path":"` +
		filepath.ToSlash(filepath.Join(dir, "old")) + `","tags":[]}]}` + "\n"
	if err := os.WriteFile(filepath.Join(dir, "portal.json"), []byte(legacyJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := Load(dir)
	if err != nil {
		t.Fatalf("Load 旧 JSON: %v", err)
	}
	p, ok := s.ByID("p1")
	if !ok {
		t.Fatal("旧项目应加载成功")
	}
	if len(p.TaskGroups) != 0 || len(p.ServerGroups) != 0 || len(p.AccountGroups) != 0 || len(p.DocExcludeDirs) != 0 {
		t.Fatalf("旧数据加载后新字段应为空：%+v", p)
	}
	if domain.Version != 3 {
		t.Fatal("Version 应为 3（工作台引入后升一版）")
	}

	// 2. 写入新字段并落盘，重新 Load 后完全一致。
	s.Update("p1", func(p *domain.Project) {
		p.TaskGroups = []string{"开发", "空组"}
		p.ServerGroups = []string{"生产"}
		p.AccountGroups = []string{"客户"}
		p.DocExcludeDirs = []string{"tmp", "docs/草稿"}
		p.Servers = []domain.ProjectServer{{ServerID: "srv1", Group: "生产"}}
		p.Accounts = []domain.ProjectAccount{{AccountID: "acc1", Group: "客户"}}
	})
	if err := s.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
	again, err := Load(dir)
	if err != nil {
		t.Fatalf("Load 新 JSON: %v", err)
	}
	got, _ := again.ByID("p1")
	if !reflect.DeepEqual(got.TaskGroups, []string{"开发", "空组"}) ||
		!reflect.DeepEqual(got.ServerGroups, []string{"生产"}) ||
		!reflect.DeepEqual(got.AccountGroups, []string{"客户"}) ||
		!reflect.DeepEqual(got.DocExcludeDirs, []string{"tmp", "docs/草稿"}) ||
		got.Servers[0].Group != "生产" || got.Accounts[0].Group != "客户" {
		t.Fatalf("新字段序列化往返不一致：%+v", got)
	}
	doc, err := json.Marshal(got)
	if err != nil || string(doc) == "" {
		t.Fatalf("序列化失败：%v", err)
	}
	// 3. 结构体直接 Marshal/Unmarshal 往返一致。
	projBytes, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var clone domain.Project
	if err := json.Unmarshal(projBytes, &clone); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(clone.DocExcludeDirs, got.DocExcludeDirs) || clone.Servers[0].Group != "生产" {
		t.Fatalf("直接 JSON 往返不一致：%+v", clone)
	}

	// 4. 清空字段后 omitempty 不写出多余键，version 仍为 2。
	again.Update("p1", func(p *domain.Project) {
		p.TaskGroups, p.ServerGroups, p.AccountGroups, p.DocExcludeDirs = nil, nil, nil, nil
	})
	if err := again.Save(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "portal.json"))
	if err != nil {
		t.Fatal(err)
	}
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		t.Fatal(err)
	}
	if root["version"] != float64(3) {
		t.Errorf("版本号应写实为 3，得到 %v", root["version"])
	}
	projects := root["projects"].([]any)
	pmap := projects[0].(map[string]any)
	for _, key := range []string{"taskGroups", "serverGroups", "accountGroups", "docExcludeDirs"} {
		if _, exists := pmap[key]; exists {
			t.Errorf("空切片应被 omitempty 省略：%s", key)
		}
	}
}
