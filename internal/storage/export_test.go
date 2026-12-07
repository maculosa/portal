package storage

import (
	"cc.banmao.portal/portal/internal/domain"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

// sampleServer 返回一台字段齐全的服务器（含面板与规格），供导出用例复用。
func sampleServer(id string) domain.Server {
	return domain.Server{
		ID: id, Name: "生产 web 1", Host: "prod-web-1", Port: 22, User: "root",
		Dir: "/srv/app", Notes: "部署用",
		Panels: []domain.Panel{
			{ID: "p1", Kind: domain.PanelKindBT, Label: "宝塔", URL: "https://panel.example.com", Account: "admin"},
			{ID: "p2", Kind: domain.PanelKind1Panel, Label: "1Panel", URL: "https://p.example.com"},
		},
		Vendor: "阿里云", Region: "香港", Company: "宸阳",
		Tags:   []string{"生产"},
		Spec:   domain.ServerSpec{CPU: "2", Memory: "4", Disk: "80", Bandwidth: "5", OS: "CentOS 7.9", Expiry: "2026-12-31"},
		Status: domain.ServerStatusRunning,
	}
}

// mapLookup 用固定表实现 SecretLookup；表里没有的引用按「读不到」处理。
func mapLookup(secrets map[string]string) SecretLookup {
	return func(ref string) (string, error) {
		if pwd, ok := secrets[ref]; ok {
			return pwd, nil
		}
		return "", errors.New("no secret")
	}
}

// TestExportSnapshotsAreIndependent 验证服务器与账号快照包含嵌套切片的深拷贝：
// 取得快照后修改原库，不应改变稍后导出的内容。
func TestExportSnapshotsAreIndependent(t *testing.T) {
	s, err := Load(t.TempDir())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	s.AddServer(sampleServer("s1"))
	s.AddAccount(domain.Account{
		ID: "a1", Name: "原账号", Credentials: []domain.Credential{{ID: "c1", Account: "old"}},
	})

	servers := s.ServerSnapshot()
	accounts := s.AccountSnapshot()
	s.doc.Servers[0].Name = "修改后的服务器"
	s.doc.Servers[0].Panels[0].Label = "修改后的面板"
	s.doc.Servers[0].Tags[0] = "修改后的标签"
	s.doc.Accounts[0].Name = "修改后的账号"
	s.doc.Accounts[0].Credentials[0].Account = "new"

	serverRes, err := ExportServersFrom(servers, false, nil)
	if err != nil {
		t.Fatalf("ExportServersFrom: %v", err)
	}
	var serverDoc ServersDoc
	if err := json.Unmarshal(serverRes.Data, &serverDoc); err != nil {
		t.Fatalf("解析服务器导出：%v", err)
	}
	if got := serverDoc.Servers[0]; got.Name != "生产 web 1" ||
		got.Panels[0].Label != "宝塔" || got.Tags[0] != "生产" {
		t.Errorf("服务器快照被原库修改污染：%+v", got)
	}

	accountRes, err := ExportAccountsFrom(accounts, false, nil)
	if err != nil {
		t.Fatalf("ExportAccountsFrom: %v", err)
	}
	var accountDoc AccountsDoc
	if err := json.Unmarshal(accountRes.Data, &accountDoc); err != nil {
		t.Fatalf("解析账号导出：%v", err)
	}
	if got := accountDoc.Accounts[0]; got.Name != "原账号" || got.Credentials[0].Account != "old" {
		t.Errorf("账号快照被原库修改污染：%+v", got)
	}
}

// TestExportServersWithoutSecrets 验证不含密码的服务器导出：信封字段、全字段投影、
// 无 secrets 段，且完全不读钥匙串。
func TestExportServersWithoutSecrets(t *testing.T) {
	s, err := Load(t.TempDir())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	s.AddServer(sampleServer("s1"))

	read := false
	res, err := s.ExportServers(false, func(string) (string, error) {
		read = true
		return "", nil
	})
	if err != nil {
		t.Fatalf("ExportServers: %v", err)
	}
	if read {
		t.Error("不含密码时不应读取钥匙串")
	}
	if res.Count != 1 || res.MissingSecrets != 0 {
		t.Errorf("计数不符：Count=%d MissingSecrets=%d", res.Count, res.MissingSecrets)
	}
	if !strings.HasSuffix(string(res.Data), "\n") {
		t.Error("导出文本应以换行结尾")
	}

	var doc ServersDoc
	if err := json.Unmarshal(res.Data, &doc); err != nil {
		t.Fatalf("导出 JSON 解析失败：%v", err)
	}
	if doc.Format != ExportFormatServers || doc.Version != ExportVersion || doc.IncludeSecrets {
		t.Errorf("信封字段不符：%+v", doc)
	}
	if doc.ExportedAt.IsZero() || time.Since(doc.ExportedAt) > time.Minute {
		t.Errorf("导出时间异常：%v", doc.ExportedAt)
	}
	if len(doc.Servers) != 1 {
		t.Fatalf("应有 1 台服务器：%+v", doc.Servers)
	}
	got := doc.Servers[0]
	if got.ID != "s1" || got.Name != "生产 web 1" || got.Host != "prod-web-1" || got.Port != 22 ||
		got.User != "root" || got.Dir != "/srv/app" || got.Notes != "部署用" ||
		got.Vendor != "阿里云" || got.Region != "香港" || got.Company != "宸阳" ||
		got.Status != domain.ServerStatusRunning {
		t.Errorf("服务器字段投影不符：%+v", got.Server)
	}
	if len(got.Panels) != 2 || got.Panels[0].ID != "p1" || got.Panels[1].Kind != domain.PanelKind1Panel {
		t.Errorf("面板应原样导出：%+v", got.Panels)
	}
	if got.Spec.CPU != "2" || got.Spec.Expiry != "2026-12-31" || len(got.Tags) != 1 {
		t.Errorf("规格与标签应原样导出：%+v", got.Server)
	}
	if got.Secrets != nil {
		t.Errorf("不含密码时不应有 secrets 段：%+v", got.Secrets)
	}
	if strings.Contains(string(res.Data), "\"secrets\"") {
		t.Error("不含密码时导出文本不应出现 secrets 键")
	}
}

// TestExportServersWithSecrets 验证含密码的服务器导出：密码按引用名落位、
// 读不到的项留空并计数；lookup 为 nil 时全部按读不到处理。
func TestExportServersWithSecrets(t *testing.T) {
	s, err := Load(t.TempDir())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	s.AddServer(sampleServer("s1"))                                   // p2 不 seed 密码 → 缺 1
	s.AddServer(domain.Server{ID: "s2", Name: "备用机", Host: "backup"}) // SSH 缺 → 缺 1

	res, err := s.ExportServers(true, mapLookup(map[string]string{
		domain.SSHSecretRef("s1"):         "ssh-pwd",
		domain.PanelSecretRef("s1", "p1"): "panel-pwd",
	}))
	if err != nil {
		t.Fatalf("ExportServers: %v", err)
	}
	if res.Count != 2 || res.MissingSecrets != 2 {
		t.Errorf("计数不符：Count=%d MissingSecrets=%d", res.Count, res.MissingSecrets)
	}

	var doc ServersDoc
	if err := json.Unmarshal(res.Data, &doc); err != nil {
		t.Fatalf("导出 JSON 解析失败：%v", err)
	}
	if !doc.IncludeSecrets {
		t.Error("含密码导出应标记 includeSecrets")
	}
	first := doc.Servers[0].Secrets
	if first == nil || first.SSH != "ssh-pwd" || first.Panels["p1"] != "panel-pwd" {
		t.Errorf("s1 的密码不符：%+v", first)
	}
	if _, ok := first.Panels["p2"]; ok {
		t.Errorf("未读到的面板密码不应出现：%+v", first.Panels)
	}
	if doc.Servers[1].Secrets != nil {
		t.Errorf("一项都没读到的服务器不应有 secrets 段：%+v", doc.Servers[1].Secrets)
	}

	// lookup 为 nil：全部按读不到处理（s1 的 SSH + 两个面板 + s2 的 SSH = 4）。
	res, err = s.ExportServers(true, nil)
	if err != nil {
		t.Fatalf("ExportServers(nil lookup): %v", err)
	}
	if res.MissingSecrets != 4 {
		t.Errorf("nil lookup 应计满缺失：%d", res.MissingSecrets)
	}
}

// TestExportAccountsWithoutSecrets 验证不含密码的账号导出：凭据字段保留、
// 内部迁移字段 secretRef 不外泄、无凭据的账号省略 credentials。
func TestExportAccountsWithoutSecrets(t *testing.T) {
	s, err := Load(t.TempDir())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	pinned := time.Now().Truncate(time.Second)
	s.AddAccount(domain.Account{
		ID: "a1", Name: "前台", URL: "https://admin.example.com", ServerID: "s1",
		Group: "客户", PinnedAt: pinned,
		Credentials: []domain.Credential{
			{ID: "c1", Account: "admin", Notes: "仅后台使用"},
			{ID: "c2", Account: "ops", SecretRef: "project:p1:account:c2"},
		},
	})
	s.AddAccount(domain.Account{ID: "a2", Name: "空的"})

	res, err := s.ExportAccounts(false, nil)
	if err != nil {
		t.Fatalf("ExportAccounts: %v", err)
	}
	if res.Count != 2 || res.MissingSecrets != 0 {
		t.Errorf("计数不符：Count=%d MissingSecrets=%d", res.Count, res.MissingSecrets)
	}
	raw := string(res.Data)
	if strings.Contains(raw, "\"password\"") {
		t.Error("不含密码时导出文本不应出现 password 键")
	}
	if strings.Contains(raw, "secretRef") {
		t.Error("内部迁移字段 secretRef 不应出现在导出文本里")
	}

	var doc AccountsDoc
	if err := json.Unmarshal(res.Data, &doc); err != nil {
		t.Fatalf("导出 JSON 解析失败：%v", err)
	}
	if doc.Format != ExportFormatAccounts || doc.Version != ExportVersion || doc.IncludeSecrets {
		t.Errorf("信封字段不符：%+v", doc)
	}
	got := doc.Accounts[0]
	if got.ID != "a1" || got.Name != "前台" || got.URL != "https://admin.example.com" ||
		got.ServerID != "s1" || got.Group != "客户" {
		t.Errorf("账号字段投影不符：%+v", got)
	}
	if !got.PinnedAt.Equal(pinned) {
		t.Errorf("置顶时间不符：%v", got.PinnedAt)
	}
	if len(got.Credentials) != 2 || got.Credentials[0].Account != "admin" ||
		got.Credentials[0].Notes != "仅后台使用" || got.Credentials[1].ID != "c2" {
		t.Errorf("凭据字段投影不符：%+v", got.Credentials)
	}
	if doc.Accounts[1].Credentials != nil {
		t.Errorf("无凭据的账号不应有 credentials 段：%+v", doc.Accounts[1].Credentials)
	}
}

// TestExportAccountsWithSecrets 验证含密码的账号导出：新凭据按 account:<ID>、
// 迁移凭据按旧 SecretRef 读取，读不到的留空并计数。
func TestExportAccountsWithSecrets(t *testing.T) {
	s, err := Load(t.TempDir())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	s.AddAccount(domain.Account{
		ID: "a1", Name: "前台",
		Credentials: []domain.Credential{
			{ID: "c1", Account: "admin"},
			{ID: "c2", Account: "ops", SecretRef: "project:p1:account:c2"},
		},
	})

	res, err := s.ExportAccounts(true, mapLookup(map[string]string{
		"account:c1":            "pwd-1",
		"project:p1:account:c2": "pwd-2",
	}))
	if err != nil {
		t.Fatalf("ExportAccounts: %v", err)
	}
	if res.MissingSecrets != 0 {
		t.Errorf("全部读到时应无缺失：%d", res.MissingSecrets)
	}

	var doc AccountsDoc
	if err := json.Unmarshal(res.Data, &doc); err != nil {
		t.Fatalf("导出 JSON 解析失败：%v", err)
	}
	creds := doc.Accounts[0].Credentials
	if len(creds) != 2 || creds[0].Password != "pwd-1" || creds[1].Password != "pwd-2" {
		t.Errorf("凭据密码不符：%+v", creds)
	}

	// 只 seed c1：c2 读不到 → 留空并计 1。
	res, err = s.ExportAccounts(true, mapLookup(map[string]string{"account:c1": "pwd-1"}))
	if err != nil {
		t.Fatalf("ExportAccounts(部分缺失): %v", err)
	}
	if res.MissingSecrets != 1 {
		t.Errorf("应计 1 项缺失：%d", res.MissingSecrets)
	}
	var partial AccountsDoc
	if err := json.Unmarshal(res.Data, &partial); err != nil {
		t.Fatalf("导出 JSON 解析失败：%v", err)
	}
	if partial.Accounts[0].Credentials[1].Password != "" {
		t.Errorf("读不到的密码应留空：%+v", partial.Accounts[0].Credentials[1])
	}
}

// TestExportEmptyLibraries 验证空库导出仍是合法文档（空数组而不是 null）。
func TestExportEmptyLibraries(t *testing.T) {
	s, err := Load(t.TempDir())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	servers, err := s.ExportServers(false, nil)
	if err != nil {
		t.Fatalf("ExportServers: %v", err)
	}
	if servers.Count != 0 || !strings.Contains(string(servers.Data), "\"servers\": []") {
		t.Errorf("空服务器导出不符：%s", servers.Data)
	}
	accounts, err := s.ExportAccounts(false, nil)
	if err != nil {
		t.Fatalf("ExportAccounts: %v", err)
	}
	if accounts.Count != 0 || !strings.Contains(string(accounts.Data), "\"accounts\": []") {
		t.Errorf("空账号导出不符：%s", accounts.Data)
	}
	history, err := s.ExportHistory()
	if err != nil {
		t.Fatalf("ExportHistory: %v", err)
	}
	if history.Count != 0 || !strings.Contains(string(history.Data), "\"runs\": []") {
		t.Errorf("空历史导出不符：%s", history.Data)
	}
}

// TestExportHistory 验证历史导出：信封字段、记录内容与条数，且不含密码相关字段。
func TestExportHistory(t *testing.T) {
	s, err := Load(t.TempDir())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	s.AppendRun(historyRecord("p1", "t1"))
	s.AppendRun(historyRecord("p2", "t2"))

	res, err := s.ExportHistory()
	if err != nil {
		t.Fatalf("ExportHistory: %v", err)
	}
	if res.Count != 2 || res.MissingSecrets != 0 {
		t.Errorf("导出统计不符：%+v", res)
	}
	if !strings.HasSuffix(string(res.Data), "\n") {
		t.Error("导出文本应以换行结尾")
	}
	var doc HistoryExport
	if err := json.Unmarshal(res.Data, &doc); err != nil {
		t.Fatalf("导出 JSON 解析失败：%v", err)
	}
	if doc.Format != ExportFormatHistory || doc.Version != HistoryVersion || doc.ExportedAt.IsZero() {
		t.Errorf("信封字段不符：%+v", doc)
	}
	if len(doc.Runs) != 2 || doc.Runs[0].TaskID != "t1" || doc.Runs[1].TaskID != "t2" {
		t.Errorf("导出记录不符：%+v", doc.Runs)
	}
	if strings.Contains(string(res.Data), "password") || strings.Contains(string(res.Data), "secret") {
		t.Error("历史导出不应包含密码相关字段")
	}
}
