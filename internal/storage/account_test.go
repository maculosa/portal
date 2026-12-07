package storage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"cc.banmao.portal/portal/internal/domain"
)

func TestAccountLibraryRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	srv := s.AddServer(domain.Server{Name: "生产 web 1", Host: "dev-box"})
	p, err := s.Add(filepath.Join(dir, "proj"), "")
	if err != nil {
		t.Fatal(err)
	}
	creds := []domain.Credential{
		{ID: NewID(), Account: "admin", Notes: "仅后台使用"},
		{ID: NewID()},
		{ID: NewID(), Account: "只读"},
	}
	acc1 := s.AddAccount(domain.Account{Name: "前台", URL: "https://admin.example.com",
		Credentials: creds, ServerID: srv.ID})
	acc2 := s.AddAccount(domain.Account{Name: "宝塔"})
	if !s.AddAccountRef(p.ID, acc1.ID) || !s.AddAccountRef(p.ID, acc2.ID) {
		t.Fatal("引用账号失败")
	}
	if ref, ok := s.AccountRef(p.ID, acc1.ID); ok {
		ref.Dir = "apps/admin"
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}

	again, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	accs := again.Accounts()
	if len(accs) != 2 {
		t.Fatalf("账号未随文件恢复：%+v", accs)
	}
	first := accs[0]
	if first.ID != acc1.ID || first.Name != "前台" || first.URL != "https://admin.example.com" ||
		first.ServerID != srv.ID {
		t.Errorf("第一个账号不一致：%+v", first)
	}
	got := first.Credentials
	if len(got) != 3 {
		t.Fatalf("凭据数量为 %d，期望 3：%+v", len(got), got)
	}
	for i, want := range creds {
		if got[i].ID != want.ID || got[i].Account != want.Account || got[i].Notes != want.Notes {
			t.Errorf("第 %d 条凭据不一致：%+v，期望 %+v", i+1, got[i], want)
		}
		if got[i].SecretRef != "" {
			t.Errorf("新凭据不应写出 SecretRef：%+v", got[i])
		}
	}

	proj, ok := again.ByID(p.ID)
	if !ok || len(proj.Accounts) != 2 {
		t.Fatalf("引用未随文件恢复：%+v", proj)
	}
	if ref := proj.Accounts[0]; ref.AccountID != acc1.ID || ref.Dir != "apps/admin" {
		t.Errorf("第一条引用（含子目录）不一致：%+v", ref)
	}
	if ref := proj.Accounts[1]; ref.AccountID != acc2.ID || ref.Dir != "" {
		t.Errorf("第二条引用不一致：%+v", ref)
	}

	// 空字段省略：第二条账号只写出 id 与 name（url / credentials / serverId / secretRef 都不写）
	data, err := os.ReadFile(filepath.Join(dir, fileName))
	if err != nil {
		t.Fatal(err)
	}
	var raw struct {
		Accounts []map[string]any `json:"accounts"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	if len(raw.Accounts) != 2 {
		t.Fatalf("顶层账号库应写出 2 条：%s", data)
	}
	for _, key := range []string{"url", "credentials", "serverId"} {
		if _, ok := raw.Accounts[1][key]; ok {
			t.Errorf("空账号不应写出 %s 键：%s", key, data)
		}
	}
	if strings.Contains(string(data), "secretRef") {
		t.Errorf("新凭据不应写出 secretRef 键：%s", data)
	}
}

// TestAccountLibraryMigrationV1 验证 v1 文件装载时把项目下的账号提升进全局账号库：
// 项目改建引用（保留子目录）、旧单账号与既有凭据记下旧钥匙串引用名、版本升到 2。
func TestAccountLibraryMigrationV1(t *testing.T) {
	dir := t.TempDir()
	legacy := `{
	  "version": 1,
	  "settings": {"editor": "code"},
	  "projects": [
	    {"id": "p1", "name": "一号", "path": "/tmp/p1", "accounts": [
	      {"id": "a1", "name": "前台", "url": "https://admin.example.com", "account": "admin",
	       "serverId": "srv1", "dir": "apps/admin"},
	      {"id": "a2", "name": "宝塔", "credentials": [{"id": "c1", "account": "ops", "notes": "只读"}]}
	    ]},
	    {"id": "p2", "name": "二号", "path": "/tmp/p2", "accounts": [
	      {"id": "a3", "name": "工行", "dir": "apps/bank", "credentials": [{"id": "c2", "account": "abc"}]}
	    ]},
	    {"id": "p3", "name": "没账号", "path": "/tmp/p3"}
	  ]
	}`
	if err := os.WriteFile(filepath.Join(dir, fileName), []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}

	s, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	accs := s.Accounts()
	if len(accs) != 3 {
		t.Fatalf("应提升出 3 个账号：%+v", accs)
	}
	// a1：旧单账号字段迁成凭据（ID 沿用账号 ID），域名与服务器原样保留
	a1, ok := s.AccountByID("a1")
	if !ok || a1.Name != "前台" || a1.URL != "https://admin.example.com" || a1.ServerID != "srv1" {
		t.Fatalf("a1 不一致：%+v", a1)
	}
	if len(a1.Credentials) != 1 {
		t.Fatalf("a1 应迁移出 1 条凭据：%+v", a1.Credentials)
	}
	if cred := a1.Credentials[0]; cred.ID != "a1" || cred.Account != "admin" ||
		cred.SecretRef != "project:p1:account:a1" {
		t.Errorf("a1 的凭据应沿用旧引用名：%+v", cred)
	}
	// a2：既有凭据同样记下旧引用名
	a2, _ := s.AccountByID("a2")
	if len(a2.Credentials) != 1 || a2.Credentials[0].SecretRef != "project:p1:account:c1" {
		t.Errorf("a2 的凭据应沿用旧引用名：%+v", a2.Credentials)
	}
	// 项目侧引用：保留各自子目录与顺序；没有旧账号的项目为空
	p1, _ := s.ByID("p1")
	if len(p1.Accounts) != 2 || p1.Accounts[0].AccountID != "a1" || p1.Accounts[0].Dir != "apps/admin" ||
		p1.Accounts[1].AccountID != "a2" || p1.Accounts[1].Dir != "" {
		t.Errorf("p1 的引用不一致：%+v", p1.Accounts)
	}
	p2, _ := s.ByID("p2")
	if len(p2.Accounts) != 1 || p2.Accounts[0].AccountID != "a3" || p2.Accounts[0].Dir != "apps/bank" {
		t.Errorf("p2 的引用不一致：%+v", p2.Accounts)
	}
	if p3, _ := s.ByID("p3"); len(p3.Accounts) != 0 {
		t.Errorf("没有旧账号的项目不应有引用：%+v", p3.Accounts)
	}
	if s.doc.Version != domain.Version {
		t.Errorf("迁移后版本应为 %d，得到 %d", domain.Version, s.doc.Version)
	}

	// 保存后为新结构：顶层账号库写出，项目下是引用（accountId），不再有凭据对象
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, fileName))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Version  int              `json:"version"`
		Accounts []map[string]any `json:"accounts"`
		Projects []struct {
			Accounts []map[string]any `json:"accounts"`
		} `json:"projects"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Version != domain.Version || len(doc.Accounts) != 3 {
		t.Fatalf("保存后应为 v%d 且写出 3 个账号：%s", domain.Version, data)
	}
	ref := doc.Projects[0].Accounts[0]
	if ref["accountId"] != "a1" || ref["dir"] != "apps/admin" {
		t.Errorf("项目下应写出引用：%s", data)
	}
	if _, ok := ref["credentials"]; ok {
		t.Errorf("项目下不应再写出凭据：%s", data)
	}
}

// TestAccountPinRoundTrip 验证账号置顶时间随文档保存与恢复，取消置顶后不再写出。
func TestAccountPinRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, _ := Load(dir)
	acc := s.AddAccount(domain.Account{Name: "前台"})
	if s.PinAccount("missing") {
		t.Error("置顶不存在的账号应返回 false")
	}
	if !s.PinAccount(acc.ID) {
		t.Fatal("置顶应成功")
	}
	if got, _ := s.AccountByID(acc.ID); got.PinnedAt.IsZero() {
		t.Error("置顶应记下时间")
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}

	again, _ := Load(dir)
	got, ok := again.AccountByID(acc.ID)
	if !ok || got.PinnedAt.IsZero() {
		t.Fatalf("置顶状态应随文件恢复：%+v", got)
	}
	if !again.UnpinAccount(acc.ID) {
		t.Fatal("取消置顶应成功")
	}
	if got, _ := again.AccountByID(acc.ID); !got.PinnedAt.IsZero() {
		t.Errorf("取消置顶应清掉时间：%+v", got.PinnedAt)
	}
	if err := again.Save(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, fileName))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "pinnedAt") {
		t.Errorf("未置顶时不应写出 pinnedAt 键：%s", data)
	}
}

// TestAccountGroupMutationsRoundTrip 验证移动、重命名、解散分组及持久化；
// 解散只清分组名，不删除账号，置顶状态也保留。
func TestAccountGroupMutationsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	a := s.AddAccount(domain.Account{ID: "a", Name: "甲", Group: "客户"})
	b := s.AddAccount(domain.Account{ID: "b", Name: "乙", Group: "客户"})
	c := s.AddAccount(domain.Account{ID: "c", Name: "丙"})
	if !s.SetAccountGroup(c.ID, " 个人 ") {
		t.Fatal("移动到新分组应成功")
	}
	if got, _ := s.AccountByID(c.ID); got.Group != "个人" {
		t.Errorf("分组名应去除首尾空白：%+v", got)
	}
	if s.RenameAccountGroup("客户", "个人") {
		t.Error("重名分组应拒绝")
	}
	if !s.RenameAccountGroup("客户", " 重点客户 ") {
		t.Fatal("重命名应成功")
	}
	for _, id := range []string{a.ID, b.ID} {
		if got, _ := s.AccountByID(id); got.Group != "重点客户" {
			t.Errorf("%s 应使用新分组名：%+v", id, got)
		}
	}
	if n := s.DissolveAccountGroup("重点客户"); n != 2 {
		t.Errorf("应解散 2 个账号，得到 %d", n)
	}
	if len(s.Accounts()) != 3 {
		t.Error("解散分组不应删除账号")
	}
	if got, _ := s.AccountByID(a.ID); got.Group != "" {
		t.Errorf("解散后应为未分组：%+v", got)
	}
	if n := s.DissolveAccountGroup("不存在"); n != 0 {
		t.Errorf("不存在的分组不应有账号被清空：%d", n)
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}

	again, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := again.AccountByID(c.ID); got.Group != "个人" {
		t.Errorf("分组应随文件恢复：%+v", got)
	}
	if !again.SetAccountGroup(a.ID, "新分组") {
		t.Fatal("再次移动应成功")
	}
	if err := again.Save(); err != nil {
		t.Fatal(err)
	}
	third, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := third.AccountByID(a.ID); got.Group != "新分组" {
		t.Errorf("移动结果应落盘：%+v", got)
	}
}

// accountOrder 取出账号库的 ID 顺序（顺序类用例共用）。
func accountOrder(s *Store) []string {
	ids := make([]string, 0, len(s.Accounts()))
	for _, acc := range s.Accounts() {
		ids = append(ids, acc.ID)
	}
	return ids
}

// TestPinAccountMovesToFront 验证置顶把账号移到库首：其余账号保持相对顺序，
// 且新置顶的仍在最前（最近置顶优先）；顺序随文件保存与恢复。
func TestPinAccountMovesToFront(t *testing.T) {
	dir := t.TempDir()
	s, _ := Load(dir)
	s.AddAccount(domain.Account{ID: "a", Name: "A"})
	s.AddAccount(domain.Account{ID: "b", Name: "B"})
	s.AddAccount(domain.Account{ID: "c", Name: "C"})

	if !s.PinAccount("c") {
		t.Fatal("置顶应成功")
	}
	if got := accountOrder(s); !slices.Equal(got, []string{"c", "a", "b"}) {
		t.Errorf("置顶后顺序应为 c,a,b：%v", got)
	}
	if !s.PinAccount("b") {
		t.Fatal("再次置顶应成功")
	}
	if got := accountOrder(s); !slices.Equal(got, []string{"b", "c", "a"}) {
		t.Errorf("最近置顶的应排在最前：%v", got)
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	again, _ := Load(dir)
	if got := accountOrder(again); !slices.Equal(got, []string{"b", "c", "a"}) {
		t.Errorf("顺序应随文件恢复：%v", got)
	}
}

// TestSetAccountOrder 验证按 ID 序列重排账号库：合法序列落盘，非法序列拒绝且不改动。
func TestSetAccountOrder(t *testing.T) {
	dir := t.TempDir()
	s, _ := Load(dir)
	s.AddAccount(domain.Account{ID: "a", Name: "A"})
	s.AddAccount(domain.Account{ID: "b", Name: "B"})
	s.AddAccount(domain.Account{ID: "c", Name: "C"})

	if s.SetAccountOrder([]string{"a", "b"}) {
		t.Error("数量不一致应拒绝")
	}
	if s.SetAccountOrder([]string{"a", "b", "x"}) {
		t.Error("未知 ID 应拒绝")
	}
	if s.SetAccountOrder([]string{"a", "a", "c"}) {
		t.Error("重复 ID 应拒绝")
	}
	if got := accountOrder(s); !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Errorf("拒绝时不应改动顺序：%v", got)
	}

	if !s.SetAccountOrder([]string{"c", "a", "b"}) {
		t.Fatal("合法序列应重排成功")
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	again, _ := Load(dir)
	if got := accountOrder(again); !slices.Equal(got, []string{"c", "a", "b"}) {
		t.Errorf("顺序应随文件恢复：%v", got)
	}
}

// projectOrder 取出项目清单的 ID 顺序（项目顺序类用例共用）。
func projectOrder(s *Store) []string {
	ids := make([]string, 0, len(s.Projects()))
	for _, p := range s.Projects() {
		ids = append(ids, p.ID)
	}
	return ids
}

// addProjects 往库里按顺序添加几个项目并返回它们的 ID（顺序类用例共用）。
func addProjects(t *testing.T, s *Store, dir string, names ...string) []string {
	t.Helper()
	ids := make([]string, 0, len(names))
	for _, name := range names {
		p, err := s.Add(filepath.Join(dir, name), name)
		if err != nil {
			t.Fatalf("Add(%s): %v", name, err)
		}
		ids = append(ids, p.ID)
	}
	return ids
}

// TestPinProjectMovesToFront 验证项目置顶：移到清单最前、其余保持相对顺序、
// 顺序随文件保存与恢复，取消置顶只清标记。
func TestPinProjectMovesToFront(t *testing.T) {
	dir := t.TempDir()
	s, _ := Load(dir)
	ids := addProjects(t, s, dir, "a", "b", "c")

	if s.PinProject("missing") {
		t.Error("置顶不存在的项目应返回 false")
	}
	if !s.PinProject(ids[2]) {
		t.Fatal("置顶应成功")
	}
	if got := projectOrder(s); !slices.Equal(got, []string{ids[2], ids[0], ids[1]}) {
		t.Errorf("置顶后顺序应为 c,a,b：%v", got)
	}
	if got, _ := s.ByID(ids[2]); got.PinnedAt.IsZero() {
		t.Error("置顶应记下时间")
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}

	again, _ := Load(dir)
	if got := projectOrder(again); !slices.Equal(got, []string{ids[2], ids[0], ids[1]}) {
		t.Errorf("顺序应随文件恢复：%v", got)
	}
	if !again.UnpinProject(ids[2]) {
		t.Fatal("取消置顶应成功")
	}
	if got, _ := again.ByID(ids[2]); !got.PinnedAt.IsZero() {
		t.Errorf("取消置顶应清掉时间：%+v", got.PinnedAt)
	}
	if got := projectOrder(again); !slices.Equal(got, []string{ids[2], ids[0], ids[1]}) {
		t.Errorf("取消置顶不应改变顺序：%v", got)
	}
}

// TestSetProjectOrder 验证按 ID 序列重排项目清单：合法序列落盘，非法序列拒绝且不改动。
func TestSetProjectOrder(t *testing.T) {
	dir := t.TempDir()
	s, _ := Load(dir)
	ids := addProjects(t, s, dir, "a", "b", "c")

	if s.SetProjectOrder(ids[:2]) {
		t.Error("数量不一致应拒绝")
	}
	if s.SetProjectOrder([]string{ids[0], ids[1], "x"}) {
		t.Error("未知 ID 应拒绝")
	}
	if s.SetProjectOrder([]string{ids[0], ids[0], ids[2]}) {
		t.Error("重复 ID 应拒绝")
	}
	if got := projectOrder(s); !slices.Equal(got, ids) {
		t.Errorf("拒绝时不应改动顺序：%v", got)
	}

	if !s.SetProjectOrder([]string{ids[2], ids[0], ids[1]}) {
		t.Fatal("合法序列应重排成功")
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	again, _ := Load(dir)
	if got := projectOrder(again); !slices.Equal(got, []string{ids[2], ids[0], ids[1]}) {
		t.Errorf("顺序应随文件恢复：%v", got)
	}
}

// TestOwnerList 验证归属清单的增删、去重与引用计数，以及项目归属的保存往返
// （移除清单条目不清洗已有数据）。
func TestOwnerList(t *testing.T) {
	dir := t.TempDir()
	s, _ := Load(dir)
	if s.AddOwner("  ") || s.AddOwner("") {
		t.Error("空名不应加入清单")
	}
	if !s.AddOwner(" 宸阳 ") {
		t.Fatal("添加应成功（去首尾空白）")
	}
	if !s.AddOwner("跃莱") {
		t.Fatal("添加应成功")
	}
	if s.AddOwner("宸阳") {
		t.Error("重名不应再次加入")
	}
	if got := s.Owners(); !slices.Equal(got, []string{"宸阳", "跃莱"}) {
		t.Fatalf("清单不符：%v", got)
	}

	ids := addProjects(t, s, dir, "a", "b")
	s.Update(ids[0], func(p *domain.Project) { p.Owner = "宸阳" })
	srv := s.AddServer(domain.Server{Name: "s1", Host: "h", Company: "宸阳"})
	if pj, sv := s.OwnerUsage("宸阳"); pj != 1 || sv != 1 {
		t.Errorf("引用计数不符：项目 %d 服务器 %d", pj, sv)
	}
	if pj, sv := s.OwnerUsage("不存在"); pj != 0 || sv != 0 {
		t.Errorf("未使用应为 0：%d / %d", pj, sv)
	}

	if !s.RemoveOwner("跃莱") || s.RemoveOwner("跃莱") {
		t.Error("移除应成功一次、第二次返回 false")
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	again, _ := Load(dir)
	if got := again.Owners(); !slices.Equal(got, []string{"宸阳"}) {
		t.Errorf("清单应随文件恢复：%v", got)
	}
	if got, _ := again.ByID(ids[0]); got.Owner != "宸阳" {
		t.Errorf("项目归属应随文件恢复：%q", got.Owner)
	}

	// 移除仍被使用的条目：已有数据保留原值，不清洗
	if !again.RemoveOwner("宸阳") {
		t.Fatal("移除应成功")
	}
	if got, _ := again.ByID(ids[0]); got.Owner != "宸阳" {
		t.Errorf("移除条目不应清洗项目上的值：%q", got.Owner)
	}
	if got, _ := again.ServerByID(srv.ID); got.Company != "宸阳" {
		t.Errorf("移除条目不应清洗服务器上的值：%q", got.Company)
	}
}

// TestAccountRefAPI 验证引用的增删、幂等、计数与删除账号时的引用清理。
func TestAccountRefAPI(t *testing.T) {
	dir := t.TempDir()
	s, _ := Load(dir)
	p1, err := s.Add(filepath.Join(dir, "p1"), "")
	if err != nil {
		t.Fatal(err)
	}
	p2, err := s.Add(filepath.Join(dir, "p2"), "")
	if err != nil {
		t.Fatal(err)
	}
	acc := s.AddAccount(domain.Account{Name: "前台"})
	if !s.AddAccountRef(p1.ID, acc.ID) {
		t.Fatal("添加引用失败")
	}
	if !s.AddAccountRef(p1.ID, acc.ID) {
		t.Error("重复添加应幂等并返回 true")
	}
	if s.AccountRefCount(acc.ID) != 1 {
		t.Errorf("引用计数应为 1，得到 %d", s.AccountRefCount(acc.ID))
	}
	s.AddAccountRef(p2.ID, acc.ID)
	if s.AccountRefCount(acc.ID) != 2 {
		t.Errorf("引用计数应为 2，得到 %d", s.AccountRefCount(acc.ID))
	}
	if ref, ok := s.AccountRef(p1.ID, acc.ID); !ok || ref.AccountID != acc.ID {
		t.Errorf("应取到引用指针：%+v", ref)
	}
	if !s.RemoveAccountRef(p1.ID, acc.ID) {
		t.Error("移除引用应返回 true")
	}
	if s.RemoveAccountRef(p1.ID, acc.ID) {
		t.Error("未引用时移除应返回 false")
	}

	// 删除账号：清理所有项目里的引用
	if !s.RemoveAccount(acc.ID) {
		t.Fatal("删除账号失败")
	}
	if s.RemoveAccount(acc.ID) {
		t.Error("重复删除应返回 false")
	}
	if _, ok := s.AccountByID(acc.ID); ok {
		t.Error("账号应已删除")
	}
	if s.AccountRefCount(acc.ID) != 0 {
		t.Errorf("删除后引用计数应为 0，得到 %d", s.AccountRefCount(acc.ID))
	}
	p, _ := s.ByID(p2.ID)
	if len(p.Accounts) != 0 {
		t.Errorf("删除账号应清理项目引用：%+v", p.Accounts)
	}
}

// TestAccountPaneWidthSetting 验证账号页列表宽度设置的往返。
func TestAccountPaneWidthSetting(t *testing.T) {
	dir := t.TempDir()
	s, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Settings().AccountPaneWidth; got != 0 {
		t.Errorf("未设置时宽度应为 0（表示用默认值），得到 %v", got)
	}
	s.SetAccountPaneWidth(260)
	if err := s.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}

	again, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := again.Settings().AccountPaneWidth; got != 260 {
		t.Errorf("宽度未随文件恢复，得到 %v", got)
	}
}

// TestForwardCompatibleRead 验证更高版本的文件仍能读取，且缺失字段被补齐。
