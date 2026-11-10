package storage

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"cc.banmao.portal/portal/internal/domain"
)

func TestServerRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	srv := s.AddServer(domain.Server{
		Name: "生产 web 1",
		Host: "deploy@10.0.0.8",
		Port: 2202,
		User: "deploy",
		Dir:  "~/apps/portal",
	})
	p, err := s.Add(filepath.Join(dir, "proj"), "")
	if err != nil {
		t.Fatal(err)
	}
	s.Update(p.ID, func(p *domain.Project) {
		p.Servers = []domain.ProjectServer{{ServerID: srv.ID, Dir: "/srv/app"}}
	})
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}

	again, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(again.Servers()) != 1 {
		t.Fatalf("服务器未随文件恢复：%+v", again.Servers())
	}
	got := again.Servers()[0]
	if got.ID != srv.ID || got.Name != "生产 web 1" || got.Host != "deploy@10.0.0.8" ||
		got.Port != 2202 || got.User != "deploy" || got.Dir != "~/apps/portal" {
		t.Errorf("服务器字段不一致：%+v", got)
	}
	proj, ok := again.ByID(p.ID)
	if !ok || len(proj.Servers) != 1 {
		t.Fatalf("项目引用未随文件恢复：%+v", proj)
	}
	if ref := proj.Servers[0]; ref.ServerID != srv.ID || ref.Dir != "/srv/app" {
		t.Errorf("项目引用字段不一致：%+v", ref)
	}
}

// TestServerOmitEmpty 验证空字段与空清单不写出多余的键。
func TestServerOmitEmpty(t *testing.T) {
	dir := t.TempDir()
	s, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	s.AddServer(domain.Server{Name: "别名机", Host: "dev-box"}) // Port/User/Dir 均为空
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, fileName))
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"port", "user", "dir", "remotePaneWidth"} {
		if strings.Contains(string(data), key) {
			t.Errorf("未设置的空字段不应写出 %q 键：%s", key, data)
		}
	}

	// 完全没有服务器时连 servers 键也不应出现。
	dir2 := t.TempDir()
	s2, _ := Load(dir2)
	if _, err := s2.Add(filepath.Join(dir2, "p"), ""); err != nil {
		t.Fatal(err)
	}
	if err := s2.Save(); err != nil {
		t.Fatal(err)
	}
	data2, err := os.ReadFile(filepath.Join(dir2, fileName))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data2), "servers") {
		t.Errorf("空服务器清单不应写出 servers 键：%s", data2)
	}
}

// TestRemoveServerClearsRefs 验证删除服务器会清理所有项目里的引用。
func TestRemoveServerClearsRefs(t *testing.T) {
	s, _ := Load(t.TempDir())
	srvA := s.AddServer(domain.Server{Name: "A", Host: "a"})
	srvB := s.AddServer(domain.Server{Name: "B", Host: "b"})
	// 指针在下一次增删后可能失效，先取出稳定 ID 再操作。
	idA, idB := srvA.ID, srvB.ID
	p1, _ := s.Add("/tmp/p1", "")
	p2, _ := s.Add("/tmp/p2", "")
	p1ID, p2ID := p1.ID, p2.ID
	s.Update(p1ID, func(p *domain.Project) {
		p.Servers = []domain.ProjectServer{{ServerID: idA}, {ServerID: idB}}
	})
	s.Update(p2ID, func(p *domain.Project) {
		p.Servers = []domain.ProjectServer{{ServerID: idA}}
	})

	if !s.RemoveServer(idA) {
		t.Fatal("RemoveServer 应命中已存在的 ID")
	}
	if len(s.Servers()) != 1 || s.Servers()[0].ID != idB {
		t.Errorf("删除后应只剩 B：%+v", s.Servers())
	}
	got1, _ := s.ByID(p1ID)
	if len(got1.Servers) != 1 || got1.Servers[0].ServerID != idB {
		t.Errorf("p1 应只留下 B 的引用：%+v", got1.Servers)
	}
	got2, _ := s.ByID(p2ID)
	if len(got2.Servers) != 0 {
		t.Errorf("p2 的引用应被清空：%+v", got2.Servers)
	}
	if _, ok := s.ServerByID(idA); ok {
		t.Error("被删除的服务器不应再能查到")
	}
	if s.RemoveServer("不存在的 ID") {
		t.Error("RemoveServer 未命中时应返回 false")
	}
}

// TestUpdateServer 验证就地修改服务器字段。
func TestUpdateServer(t *testing.T) {
	s, _ := Load(t.TempDir())
	srv := s.AddServer(domain.Server{Name: "旧名", Host: "old-host"})

	if !s.UpdateServer(srv.ID, func(srv *domain.Server) { srv.Name = "新名"; srv.Port = 22 }) {
		t.Fatal("UpdateServer 应命中已存在的 ID")
	}
	got, _ := s.ServerByID(srv.ID)
	if got.Name != "新名" || got.Port != 22 {
		t.Errorf("字段未更新：%+v", got)
	}
	if s.UpdateServer("不存在的 ID", func(*domain.Server) {}) {
		t.Error("UpdateServer 未命中时应返回 false")
	}
}

// TestRemotePaneWidthSetting 验证服务器页列表宽度设置的往返。
func TestRemotePaneWidthSetting(t *testing.T) {
	dir := t.TempDir()
	s, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Settings().RemotePaneWidth; got != 0 {
		t.Errorf("未设置时宽度应为 0（表示用默认值），得到 %v", got)
	}
	s.SetRemotePaneWidth(240)
	if err := s.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}

	again, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := again.Settings().RemotePaneWidth; got != 240 {
		t.Errorf("宽度未随文件恢复，得到 %v", got)
	}
}

// TestServerNotesAndPanelsRoundTrip 验证备注与面板随文档保存与恢复。
func TestServerNotesAndPanelsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	srv := s.AddServer(domain.Server{
		Name:  "生产 web 1",
		Host:  "dev-box",
		Notes: "# 备注\n面板到期 2026-12",
		Panels: []domain.Panel{
			{ID: NewID(), Kind: domain.PanelKindBT, Label: "宝塔", URL: "http://1.2.3.4:8888/abc", Account: "admin"},
			{ID: NewID(), Kind: domain.PanelKind1Panel, URL: "https://1.2.3.4:9999/entrance"},
		},
	})
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}

	again, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := again.ServerByID(srv.ID)
	if !ok {
		t.Fatal("服务器未随文件恢复")
	}
	if got.Notes != "# 备注\n面板到期 2026-12" {
		t.Errorf("备注不一致：%q", got.Notes)
	}
	if len(got.Panels) != 2 {
		t.Fatalf("面板数量为 %d，期望 2：%+v", len(got.Panels), got.Panels)
	}
	if p := got.Panels[0]; p.ID == "" || p.Kind != domain.PanelKindBT || p.Label != "宝塔" ||
		p.URL != "http://1.2.3.4:8888/abc" || p.Account != "admin" {
		t.Errorf("第一个面板不一致：%+v", p)
	}
	if p := got.Panels[1]; p.Kind != domain.PanelKind1Panel || p.Label != "" || p.Account != "" {
		t.Errorf("第二个面板不一致：%+v", p)
	}
}

// TestServerNotesPanelsOmitEmpty 验证没有备注与面板时不写出对应键，
// 面板的空字段同样省略。
func TestServerNotesPanelsOmitEmpty(t *testing.T) {
	dir := t.TempDir()
	s, _ := Load(dir)
	s.AddServer(domain.Server{Name: "干净机", Host: "dev-box"})
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, fileName))
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"notes", "panels"} {
		if strings.Contains(string(data), key) {
			t.Errorf("未设置的空字段不应写出 %q 键：%s", key, data)
		}
	}

	// 只有类型与 ID 的面板：可空字段不应写出。
	dir2 := t.TempDir()
	s2, _ := Load(dir2)
	s2.AddServer(domain.Server{Name: "面板机", Host: "dev-box", Panels: []domain.Panel{{ID: NewID(), Kind: domain.PanelKindBT}}})
	if err := s2.Save(); err != nil {
		t.Fatal(err)
	}
	data2, err := os.ReadFile(filepath.Join(dir2, fileName))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data2), "panels") || !strings.Contains(string(data2), domain.PanelKindBT) {
		t.Fatalf("面板应被写出：%s", data2)
	}
	for _, key := range []string{"label", "url", "account"} {
		if strings.Contains(string(data2), key) {
			t.Errorf("面板的空字段不应写出 %q 键：%s", key, data2)
		}
	}
}

// TestServerAssetFieldsRoundTrip 验证资产信息（厂商 / 地区 / 公司 / 标签 / 配置）随文档保存与恢复。
func TestServerAssetFieldsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	spec := domain.ServerSpec{CPU: "2", Memory: "4", Disk: "80", Bandwidth: "5", OS: "CentOS 7.9", Expiry: "2026-12-31"}
	srv := s.AddServer(domain.Server{
		Name: "生产 web 1", Host: "8.140.53.83",
		Vendor: "阿里云", Region: "华东1（杭州）", Company: "宸阳",
		Tags: []string{"生产", "核心"}, Spec: spec, Status: domain.ServerStatusMaintenance,
	})
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}

	again, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := again.ServerByID(srv.ID)
	if !ok {
		t.Fatal("服务器未随文件恢复")
	}
	if got.Vendor != "阿里云" || got.Region != "华东1（杭州）" || got.Company != "宸阳" {
		t.Errorf("资产文本字段不一致：%+v", got)
	}
	if len(got.Tags) != 2 || got.Tags[0] != "生产" || got.Tags[1] != "核心" {
		t.Errorf("标签不一致：%q", got.Tags)
	}
	if got.Spec != spec {
		t.Errorf("配置规格不一致：%+v", got.Spec)
	}
	if got.Status != domain.ServerStatusMaintenance {
		t.Errorf("状态不一致：%q", got.Status)
	}
}

// TestServerAssetOmitEmpty 验证资产信息全空时不写出对应键。
func TestServerAssetOmitEmpty(t *testing.T) {
	dir := t.TempDir()
	s, _ := Load(dir)
	s.AddServer(domain.Server{Name: "干净机", Host: "dev-box"})
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, fileName))
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"vendor", "region", "company", "tags", "spec", "status"} {
		if strings.Contains(string(data), key) {
			t.Errorf("未设置的资产字段不应写出 %q 键：%s", key, data)
		}
	}
}

// TestProjectServerDeployParamsRoundTrip 验证部署参数随文档保存与恢复。
func TestProjectServerDeployParamsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	srv := s.AddServer(domain.Server{Name: "生产", Host: "dev-box"})
	sid := srv.ID
	p, err := s.Add(filepath.Join(dir, "proj"), "")
	if err != nil {
		t.Fatal(err)
	}
	s.Update(p.ID, func(p *domain.Project) {
		p.Servers = []domain.ProjectServer{{
			ServerID: sid, Dir: "/srv/app",
			Build: "npm run build", Source: "dist",
			Excludes:         []string{"node_modules", "*.log"},
			DeleteExtraneous: true,
			Post:             "systemctl --user restart portal",
		}}
	})
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}

	again, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	proj, ok := again.ByID(p.ID)
	if !ok || len(proj.Servers) != 1 {
		t.Fatalf("引用未随文件恢复：%+v", proj)
	}
	ref := proj.Servers[0]
	if ref.Build != "npm run build" || ref.Source != "dist" || !ref.DeleteExtraneous ||
		ref.Post != "systemctl --user restart portal" {
		t.Errorf("部署字段不一致：%+v", ref)
	}
	if len(ref.Excludes) != 2 || ref.Excludes[0] != "node_modules" {
		t.Errorf("排除规则不一致：%v", ref.Excludes)
	}
}

// TestProjectServerDeployOmitEmpty 验证未配置部署参数时不写出对应键。
func TestProjectServerDeployOmitEmpty(t *testing.T) {
	dir := t.TempDir()
	s, _ := Load(dir)
	srv := s.AddServer(domain.Server{Name: "生产", Host: "dev-box"})
	p, err := s.Add(filepath.Join(dir, "proj"), "")
	if err != nil {
		t.Fatal(err)
	}
	s.Update(p.ID, func(p *domain.Project) {
		p.Servers = []domain.ProjectServer{{ServerID: srv.ID, Dir: "/srv/app"}}
	})
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, fileName))
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"build", "source", "excludes", "deleteExtraneous", "post"} {
		if strings.Contains(string(data), key) {
			t.Errorf("未配置的部署参数不应写出 %q 键：%s", key, data)
		}
	}
}

// TestAccountLibraryRoundTrip 验证全局账号库与项目引用（含子目录）随文档保存与恢复。

func TestPinServer(t *testing.T) {
	dir := t.TempDir()
	s, _ := Load(dir)
	srv := s.AddServer(domain.Server{Name: "web1"})
	if s.PinServer("missing") {
		t.Error("置顶不存在的服务器应返回 false")
	}
	if !s.PinServer(srv.ID) {
		t.Fatal("置顶应成功")
	}
	if got, _ := s.ServerByID(srv.ID); got.PinnedAt.IsZero() {
		t.Error("置顶应记下时间")
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}

	again, _ := Load(dir)
	got, ok := again.ServerByID(srv.ID)
	if !ok || got.PinnedAt.IsZero() {
		t.Fatalf("置顶状态应随文件恢复：%+v", got)
	}
	if !again.UnpinServer(srv.ID) {
		t.Fatal("取消置顶应成功")
	}
	if got, _ := again.ServerByID(srv.ID); !got.PinnedAt.IsZero() {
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

// serverOrder 取出服务器库的 ID 顺序（顺序类用例共用）。
func serverOrder(s *Store) []string {
	ids := make([]string, 0, len(s.Servers()))
	for _, srv := range s.Servers() {
		ids = append(ids, srv.ID)
	}
	return ids
}

// TestPinServerMovesToFront 验证置顶把服务器移到库首：其余服务器保持相对顺序，
// 且新置顶的仍在最前（最近置顶优先）；顺序随文件保存与恢复。
func TestPinServerMovesToFront(t *testing.T) {
	dir := t.TempDir()
	s, _ := Load(dir)
	s.AddServer(domain.Server{ID: "a", Name: "A"})
	s.AddServer(domain.Server{ID: "b", Name: "B"})
	s.AddServer(domain.Server{ID: "c", Name: "C"})

	if !s.PinServer("c") {
		t.Fatal("置顶应成功")
	}
	if got := serverOrder(s); !slices.Equal(got, []string{"c", "a", "b"}) {
		t.Errorf("置顶后顺序应为 c,a,b：%v", got)
	}
	if !s.PinServer("b") {
		t.Fatal("再次置顶应成功")
	}
	if got := serverOrder(s); !slices.Equal(got, []string{"b", "c", "a"}) {
		t.Errorf("最近置顶的应排在最前：%v", got)
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}

	again, _ := Load(dir)
	if got := serverOrder(again); !slices.Equal(got, []string{"b", "c", "a"}) {
		t.Errorf("顺序应随文件恢复：%v", got)
	}
}

// TestSetServerOrder 验证按 ID 序列重排服务器；非法序列被拒绝且不改动。
func TestSetServerOrder(t *testing.T) {
	s, _ := Load(t.TempDir())
	s.AddServer(domain.Server{ID: "a", Name: "A"})
	s.AddServer(domain.Server{ID: "b", Name: "B"})
	s.AddServer(domain.Server{ID: "c", Name: "C"})

	if !s.SetServerOrder([]string{"c", "b", "a"}) {
		t.Fatal("合法重排应成功")
	}
	if got := serverOrder(s); !slices.Equal(got, []string{"c", "b", "a"}) {
		t.Errorf("重排后顺序应为 c,b,a：%v", got)
	}
	if s.SetServerOrder([]string{"a", "b"}) {
		t.Error("数量不匹配应拒绝")
	}
	if s.SetServerOrder([]string{"a", "b", "x"}) {
		t.Error("未知 ID 应拒绝")
	}
	if got := serverOrder(s); !slices.Equal(got, []string{"c", "b", "a"}) {
		t.Errorf("失败的重排不应改变现有顺序：%v", got)
	}
}

// TestServerRefCount 验证服务器引用计数：跨多个项目引用正确、删除服务器时清理干净。
func TestServerRefCount(t *testing.T) {
	s, _ := Load(t.TempDir())
	srv := s.AddServer(domain.Server{ID: "srv1", Name: "web"})

	// 直接往文档里加两个项目（测试辅助，不走 UI Add）。
	p1 := domain.Project{ID: "p1", Name: "P1", Path: "/tmp/p1"}
	p2 := domain.Project{ID: "p2", Name: "P2", Path: "/tmp/p2"}
	s.doc.Projects = append(s.doc.Projects, p1, p2)

	// 空库不应有人引用。
	if n := s.ServerRefCount(srv.ID); n != 0 {
		t.Errorf("无引用时应为 0，得到 %d", n)
	}
	// p1 引用一次。
	s.doc.Projects[0].Servers = []domain.ProjectServer{{ServerID: srv.ID}}
	if n := s.ServerRefCount(srv.ID); n != 1 {
		t.Errorf("应被 1 个项目引用，得到 %d", n)
	}
	// p2 也引用一次，总数为 2。
	s.doc.Projects[1].Servers = []domain.ProjectServer{{ServerID: srv.ID}}
	if n := s.ServerRefCount(srv.ID); n != 2 {
		t.Errorf("应被 2 个项目引用，得到 %d", n)
	}
	// 删除服务器后引用一并清理。
	s.RemoveServer(srv.ID)
	if slices.ContainsFunc(s.doc.Projects[0].Servers, func(r domain.ProjectServer) bool { return r.ServerID == srv.ID }) {
		t.Error("删除服务器应清理 p1 的引用")
	}
	if slices.ContainsFunc(s.doc.Projects[1].Servers, func(r domain.ProjectServer) bool { return r.ServerID == srv.ID }) {
		t.Error("删除服务器应清理 p2 的引用")
	}
}
