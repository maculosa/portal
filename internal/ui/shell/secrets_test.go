package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	"errors"
	"slices"
	"strings"
	"testing"

	serverpkg "cc.banmao.portal/portal/internal/ui/shell/server"
)

// TestSaveServerWritesSecrets 验证保存把 SSH 与面板密码写入钥匙串：
// 没有密码的项不写，成功后清空草稿，其余字段照常落盘（地址补 scheme、类型转代码）。
func TestSaveServerWritesSecrets(t *testing.T) {
	secrets := &fakeSecrets{}
	app, s := testApp(t, config{secrets: secrets})

	d := app.serverCtl.DraftFor("new")
	d.Name, d.Host = "生产 web 1", "dev-box"
	d.Notes = "  面板到期 2026-12  "
	d.SSHPassword = "ssh-pwd"
	d.Panels = []serverpkg.PanelDraft{
		{ID: "p1", Kind: "宝塔", Label: "宝塔", URL: "1.2.3.4:8888/abc", Account: "admin", Password: "panel-pwd"},
		{ID: "p2", Kind: "1Panel"}, // 没有密码
	}
	app.serverCtl.Save(d)

	if len(s.Servers()) != 1 {
		t.Fatalf("应保存 1 台服务器：%+v", s.Servers())
	}
	sid := s.Servers()[0].ID
	want := []string{"server:" + sid + ":ssh=ssh-pwd", "server:" + sid + ":panel:p1=panel-pwd"}
	if !slices.Equal(secrets.sets, want) {
		t.Errorf("写入为 %q，期望 %q", secrets.sets, want)
	}
	if d.SSHPassword != "" || d.Panels[0].Password != "" {
		t.Errorf("写入成功后应清空密码草稿：%+v", d)
	}

	got, _ := s.ServerByID(sid)
	if got.Notes != "面板到期 2026-12" {
		t.Errorf("备注应去空白后落盘，得到 %q", got.Notes)
	}
	if len(got.Panels) != 2 || got.Panels[0].URL != "http://1.2.3.4:8888/abc" {
		t.Errorf("面板地址应补 scheme：%+v", got.Panels)
	}
	if got.Panels[0].Kind != domain.PanelKindBT || got.Panels[1].Kind != domain.PanelKind1Panel {
		t.Errorf("面板类型应转回代码：%+v", got.Panels)
	}
	if !slices.Contains(s.Servers()[0].Panels, domain.Panel{ID: "p2", Kind: domain.PanelKind1Panel}) {
		t.Errorf("第二个面板应原样落盘：%+v", got.Panels)
	}
}

// TestSaveServerNotesAndPanelsOnExisting 验证编辑已有服务器时备注与面板随保存落盘。
func TestSaveServerNotesAndPanelsOnExisting(t *testing.T) {
	app, s := testApp(t, config{})
	srv := s.AddServer(domain.Server{Name: "旧名", Host: "h"})
	sid := srv.ID

	d := app.serverCtl.DraftFor(sid)
	d.Notes = "备注一"
	// 地址两端带空白：保存时应去掉（已有 scheme 不补前缀）
	d.Panels = append(d.Panels, serverpkg.PanelDraft{ID: "p9", Kind: "其他", URL: " https://x:1/ent ", Password: "p"})
	app.serverCtl.Save(d)

	got, _ := s.ServerByID(sid)
	if got.Notes != "备注一" {
		t.Errorf("备注未落盘：%q", got.Notes)
	}
	if len(got.Panels) != 1 || got.Panels[0].Kind != domain.PanelKindOther || got.Panels[0].URL != "https://x:1/ent" {
		t.Errorf("面板未落盘：%+v", got.Panels)
	}
}

// TestSaveSecretsFailureKeepsDraft 验证钥匙串写入失败时保留草稿并提示，其余字段照常保存。
func TestSaveSecretsFailureKeepsDraft(t *testing.T) {
	secrets := &fakeSecrets{err: errors.New("钥匙串已锁定")}
	app, s := testApp(t, config{secrets: secrets})

	d := app.serverCtl.DraftFor("new")
	d.Name, d.Host, d.SSHPassword = "生产", "dev-box", "pwd"
	app.serverCtl.Save(d)

	if len(s.Servers()) != 1 {
		t.Fatalf("钥匙串失败不应阻断服务器保存：%+v", s.Servers())
	}
	if d.SSHPassword != "pwd" {
		t.Errorf("写入失败应保留密码草稿，得到 %q", d.SSHPassword)
	}
	if !strings.Contains(app.pending, "写入钥匙串失败") || !strings.Contains(app.pending, "钥匙串已锁定") {
		t.Errorf("应提示失败原因，得到 %q", app.pending)
	}
}

// TestSaveServerCleansRemovedPanelSecret 验证草稿里删掉的面板在保存后清理钥匙串项。
func TestSaveServerCleansRemovedPanelSecret(t *testing.T) {
	secrets := &fakeSecrets{}
	app, s := testApp(t, config{secrets: secrets})
	srv := s.AddServer(domain.Server{Name: "机", Host: "h", Panels: []domain.Panel{
		{ID: "p1", Kind: domain.PanelKindBT}, {ID: "p2", Kind: domain.PanelKindOther},
	}})
	sid := srv.ID

	d := app.serverCtl.DraftFor(sid)
	d.Panels = slices.DeleteFunc(d.Panels, func(p serverpkg.PanelDraft) bool { return p.ID == "p1" })
	app.serverCtl.Save(d)

	if want := []string{"server:" + sid + ":panel:p1"}; !slices.Equal(secrets.deletes, want) {
		t.Errorf("清理为 %q，期望 %q", secrets.deletes, want)
	}
	got, _ := s.ServerByID(sid)
	if len(got.Panels) != 1 || got.Panels[0].ID != "p2" {
		t.Errorf("记录里应只剩 p2：%+v", got.Panels)
	}
}

// TestRemoveServerCleansSecrets 验证删除服务器清理 SSH 与全部面板的钥匙串项。
func TestRemoveServerCleansSecrets(t *testing.T) {
	secrets := &fakeSecrets{}
	app, s := testApp(t, config{secrets: secrets})
	srv := s.AddServer(domain.Server{Name: "机", Host: "h", Panels: []domain.Panel{
		{ID: "p1", Kind: domain.PanelKindBT}, {ID: "p2", Kind: domain.PanelKindOther},
	}})
	sid := srv.ID
	app.serverCtl.Remove(sid)

	want := []string{"server:" + sid + ":ssh", "server:" + sid + ":panel:p1", "server:" + sid + ":panel:p2"}
	if !slices.Equal(secrets.deletes, want) {
		t.Errorf("清理为 %q，期望 %q", secrets.deletes, want)
	}
}

// TestClearSecret 验证清除是幂等的删除并给出提示。
func TestClearSecret(t *testing.T) {
	secrets := &fakeSecrets{}
	app, _ := testApp(t, config{secrets: secrets})

	app.clearSecret("server:s1:ssh", sshSecretWhat)
	if want := []string{"server:s1:ssh"}; !slices.Equal(secrets.deletes, want) {
		t.Errorf("删除为 %q，期望 %q", secrets.deletes, want)
	}
	if !strings.Contains(app.pending, "已清除：SSH 密码") {
		t.Errorf("应有清除提示，得到 %q", app.pending)
	}
}

// TestServerDraftLoadsNotesAndPanels 验证草稿装载备注与面板：类型代码转显示名，未知代码回落。
func TestServerDraftLoadsNotesAndPanels(t *testing.T) {
	app, s := testApp(t, config{})
	srv := s.AddServer(domain.Server{Name: "机", Host: "h", Notes: "备注", Panels: []domain.Panel{
		{ID: "p1", Kind: domain.PanelKind1Panel, Label: "面板一", URL: "http://a", Account: "u"},
		{ID: "p2", Kind: "unknown-code"},
	}})

	d := app.serverCtl.DraftFor(srv.ID)
	if d.Notes != "备注" {
		t.Errorf("备注未装载：%q", d.Notes)
	}
	if len(d.Panels) != 2 {
		t.Fatalf("面板未装载：%+v", d.Panels)
	}
	if p := d.Panels[0]; p.Kind != "1Panel" || p.Label != "面板一" || p.URL != "http://a" || p.Account != "u" {
		t.Errorf("第一个面板装载不符：%+v", p)
	}
	if d.Panels[1].Kind != "其他" {
		t.Errorf("未知类型应回落为「其他」，得到 %q", d.Panels[1].Kind)
	}
}
