package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/storage"
)

// fakeFileSaver 记录「另存为」对话框的调用，并按脚本返回路径（空串模拟取消）。
type fakeFileSaver struct {
	path       string // 要返回的保存路径；空表示用户取消
	err        error  // 非空时模拟对话框失败
	titles     []string
	names      []string
	beforeSave func() // 可选：模拟对话框期间主线程发生的数据修改
}

// SaveFile 记录一次调用并返回预置结果。
func (f *fakeFileSaver) SaveFile(title, defaultName string) (string, error) {
	f.titles = append(f.titles, title)
	f.names = append(f.names, defaultName)
	if f.beforeSave != nil {
		f.beforeSave()
	}
	return f.path, f.err
}

// exportSettingsApp 构造带导出依赖注入的应用与驱动「设置窗口 · 备份与导出分类」的测试器。
func exportSettingsApp(t *testing.T, saver fileSaver, secrets *fakeSecrets) (*App, *storage.Store, *ui.Tester) {
	t.Helper()
	app, s := testApp(t, config{fileSaver: saver, secrets: secrets})
	app.appsCtl.Set(appCandidates())
	tt := ui.NewTester(app.settingsView, settingsWindowWidth, settingsWindowHeight)
	openSettingsSection(t, tt, "备份与导出")
	return app, s, tt
}

// TestSettingsExportSection 验证设置页「导出」分区的渲染：
// 三行（服务器 / 账号 / 任务历史）、包含密码开关（仅前两行）、导出按钮与条目数小字。
func TestSettingsExportSection(t *testing.T) {
	saver := &fakeFileSaver{}
	_, s, tt := exportSettingsApp(t, saver, &fakeSecrets{})
	s.AddServer(domain.Server{ID: storage.NewID(), Name: "生产", Host: "prod"})
	s.AddAccount(domain.Account{ID: storage.NewID(), Name: "前台"})
	tt.Frame() // 数据在测试器首帧之后写入，重绘一帧再断言

	for _, want := range []string{"导出", "包含密码", "共 1 台", "共 1 个", "还没有运行历史可导出"} {
		if !tt.HasText(want) {
			t.Errorf("设置页应显示 %q：%q", want, tt.Texts())
		}
	}
	if _, ok := tt.Find("导出服务器"); !ok {
		t.Errorf("导出服务器按钮缺失：%q", tt.Texts())
	}
	if _, ok := tt.Find("导出账号"); !ok {
		t.Errorf("导出账号按钮缺失：%q", tt.Texts())
	}
	if _, ok := tt.Find("导出任务历史"); !ok {
		t.Errorf("导出任务历史按钮缺失：%q", tt.Texts())
	}
	// 历史没有密码，不应出现「包含密码」开关。
	if tt.HasText("导出任务历史包含密码") {
		t.Errorf("历史导出不应有包含密码开关：%q", tt.Texts())
	}
	// 按钮文案不带省略符（验收后去掉）。
	if tt.HasText("导出…") {
		t.Errorf("导出按钮不应带省略符：%q", tt.Texts())
	}
}

// TestExportServersWithoutSecrets 验证默认（不含密码）导出服务器：
// 不二次确认、经注入的另存为写文件、文件可解析且无 secrets、提示含文件名。
func TestExportServersWithoutSecrets(t *testing.T) {
	out := filepath.Join(t.TempDir(), "portal-servers.json")
	saver := &fakeFileSaver{path: out}
	app, s, tt := exportSettingsApp(t, saver, &fakeSecrets{})
	s.AddServer(domain.Server{
		ID: storage.NewID(), Name: "生产", Host: "prod", Status: domain.ServerStatusRunning,
	})
	confirmed := false
	app.confirm = func(string, string) bool { confirmed = true; return false }

	if err := tt.Click("导出服务器"); err != nil {
		t.Fatalf("点击导出服务器：%v", err)
	}
	if confirmed {
		t.Error("不含密码不应二次确认")
	}
	if len(saver.titles) != 1 || saver.titles[0] != "导出服务器" {
		t.Fatalf("应打开一次「导出服务器」对话框：%q", saver.titles)
	}
	name := saver.names[0]
	if !strings.HasPrefix(name, "portal-servers-") || !strings.HasSuffix(name, ".json") {
		t.Errorf("默认文件名应为 portal-servers-<日期>.json：%q", name)
	}

	info, err := os.Stat(out)
	if err != nil {
		t.Fatalf("导出文件应已写出：%v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("导出文件权限应为 0600，得到 %v", perm)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("读取导出文件：%v", err)
	}
	var doc storage.ServersDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("导出 JSON 解析失败：%v", err)
	}
	if doc.Format != storage.ExportFormatServers || len(doc.Servers) != 1 || doc.Servers[0].Name != "生产" {
		t.Errorf("导出内容不符：%+v", doc)
	}
	if strings.Contains(string(data), "secrets") {
		t.Error("不含密码的导出文件不应出现 secrets")
	}
	if !tt.HasText("已导出 1 台服务器 → portal-servers.json") {
		t.Errorf("应有成功提示：%q", tt.Texts())
	}
	// 提示里的「打开所在文件夹」：点击后经访达打开导出文件所在目录。
	if !tt.HasText("打开所在文件夹") {
		t.Fatalf("成功提示应带「打开所在文件夹」按钮：%q", tt.Texts())
	}
	opener := app.opener.(*fakeOpener)
	if err := tt.Click("打开所在文件夹"); err != nil {
		t.Fatalf("点击打开所在文件夹：%v", err)
	}
	if want := "finder:" + filepath.Dir(out); !slices.Contains(opener.calls, want) {
		t.Errorf("应在文件管理器中打开导出目录：期望 %q，得到 %q", want, opener.calls)
	}
}

// TestExportServersUsesSnapshotBeforeSave 验证快照在打开保存对话框前取得：
// 即使对话框期间服务器被修改，导出仍反映用户点击「导出」时的数据。
func TestExportServersUsesSnapshotBeforeSave(t *testing.T) {
	out := filepath.Join(t.TempDir(), "portal-servers.json")
	saver := &fakeFileSaver{path: out}
	_, s, tt := exportSettingsApp(t, saver, &fakeSecrets{})
	s.AddServer(domain.Server{
		ID: storage.NewID(), Name: "导出时的名称", Host: "prod",
		Panels: []domain.Panel{{ID: "p1", Label: "旧面板"}}, Tags: []string{"旧标签"},
	})
	saver.beforeSave = func() {
		s.Servers()[0].Name = "对话框后的名称"
		s.Servers()[0].Panels[0].Label = "新面板"
		s.Servers()[0].Tags[0] = "新标签"
	}

	if err := tt.Click("导出服务器"); err != nil {
		t.Fatalf("点击导出服务器：%v", err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("读取导出文件：%v", err)
	}
	var doc storage.ServersDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("解析导出 JSON：%v", err)
	}
	got := doc.Servers[0]
	if got.Name != "导出时的名称" || got.Panels[0].Label != "旧面板" || got.Tags[0] != "旧标签" {
		t.Errorf("导出未使用点击时的快照：%+v", got)
	}
}

// TestExportAccountSecretsConfirm 验证含密码导出账号：
// 勾选「包含密码」后先二次确认；取消不落盘，确认后文件含明文密码。
func TestExportAccountSecretsConfirm(t *testing.T) {
	out := filepath.Join(t.TempDir(), "portal-accounts.json")
	saver := &fakeFileSaver{path: out}
	secrets := &fakeSecrets{}
	app, s, tt := exportSettingsApp(t, saver, secrets)
	cred := domain.Credential{ID: storage.NewID(), Account: "admin"}
	s.AddAccount(domain.Account{ID: storage.NewID(), Name: "前台", Credentials: []domain.Credential{cred}})
	secrets.seed(cred.SecretRefName(), "pwd-1")

	allow := false
	var message string
	app.confirm = func(_, m string) bool { message = m; return allow }

	if err := tt.Click("导出账号包含密码"); err != nil {
		t.Fatalf("勾选包含密码：%v", err)
	}
	if !app.formsCtl.ExportAccountsSecrets {
		t.Fatal("勾选后开关应打开")
	}
	if err := tt.Click("导出账号"); err != nil {
		t.Fatalf("点击导出账号：%v", err)
	}
	if !strings.Contains(message, "明文") {
		t.Errorf("确认文案应说明明文密码：%q", message)
	}
	if len(saver.titles) != 0 {
		t.Fatalf("取消确认后不应打开另存为：%q", saver.titles)
	}
	if _, err := os.Stat(out); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("取消确认后不应写出文件：%v", err)
	}

	allow = true
	if err := tt.Click("导出账号"); err != nil {
		t.Fatalf("再次点击导出账号：%v", err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("确认后应写出文件：%v", err)
	}
	var doc storage.AccountsDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("导出 JSON 解析失败：%v", err)
	}
	if !doc.IncludeSecrets || len(doc.Accounts) != 1 ||
		len(doc.Accounts[0].Credentials) != 1 || doc.Accounts[0].Credentials[0].Password != "pwd-1" {
		t.Errorf("导出内容应含明文密码：%+v", doc)
	}
	if !tt.HasText("已导出 1 个账号 → portal-accounts.json") {
		t.Errorf("应有成功提示：%q", tt.Texts())
	}
}

// TestExportSecretsMissingHint 验证含密码导出时钥匙串里没有密码：
// 导出继续（留空）并在提示里说明缺失数量。
func TestExportSecretsMissingHint(t *testing.T) {
	out := filepath.Join(t.TempDir(), "portal-servers.json")
	saver := &fakeFileSaver{path: out}
	app, s, tt := exportSettingsApp(t, saver, &fakeSecrets{})
	srv := domain.Server{ID: storage.NewID(), Name: "生产", Host: "prod"}
	s.AddServer(srv)
	app.confirm = func(string, string) bool { return true }

	if err := tt.Click("导出服务器包含密码"); err != nil {
		t.Fatalf("勾选包含密码：%v", err)
	}
	if err := tt.Click("导出服务器"); err != nil {
		t.Fatalf("点击导出服务器：%v", err)
	}
	if !tt.HasText("（1 项密码未读到，已留空）") {
		t.Errorf("应提示缺失密码：%q", tt.Texts())
	}
}

// TestExportSaveCancelled 验证用户在另存为对话框取消：静默结束，不写文件也无提示。
func TestExportSaveCancelled(t *testing.T) {
	saver := &fakeFileSaver{} // path 为空：用户取消
	_, s, tt := exportSettingsApp(t, saver, &fakeSecrets{})
	s.AddServer(domain.Server{ID: storage.NewID(), Name: "生产", Host: "prod"})

	if err := tt.Click("导出服务器"); err != nil {
		t.Fatalf("点击导出服务器：%v", err)
	}
	if len(saver.titles) != 1 {
		t.Errorf("应打开一次另存为：%q", saver.titles)
	}
	if tt.HasText("已导出") || tt.HasText("导出失败") {
		t.Errorf("取消保存应静默：%q", tt.Texts())
	}
}

// TestExportSaveDialogError 验证另存为对话框本身失败：给出导出失败提示。
func TestExportSaveDialogError(t *testing.T) {
	saver := &fakeFileSaver{err: errors.New("panel broken")}
	_, s, tt := exportSettingsApp(t, saver, &fakeSecrets{})
	s.AddServer(domain.Server{ID: storage.NewID(), Name: "生产", Host: "prod"})

	if err := tt.Click("导出服务器"); err != nil {
		t.Fatalf("点击导出服务器：%v", err)
	}
	if !tt.HasText("导出失败：panel broken") {
		t.Errorf("应提示导出失败：%q", tt.Texts())
	}
}

// TestExportEmptyLibrary 验证空库：各行按钮禁用（点击不产生动作）并显示空库提示。
func TestExportEmptyLibrary(t *testing.T) {
	saver := &fakeFileSaver{path: filepath.Join(t.TempDir(), "out.json")}
	app, _, tt := exportSettingsApp(t, saver, &fakeSecrets{})

	if !tt.HasText("还没有服务器可导出") || !tt.HasText("还没有账号可导出") ||
		!tt.HasText("还没有运行历史可导出") {
		t.Errorf("空库应显示各行提示：%q", tt.Texts())
	}
	if err := tt.Click("导出服务器"); err != nil {
		t.Fatalf("点击导出服务器：%v", err)
	}
	if err := tt.Click("导出账号"); err != nil {
		t.Fatalf("点击导出账号：%v", err)
	}
	if err := tt.Click("导出任务历史"); err != nil {
		t.Fatalf("点击导出任务历史：%v", err)
	}
	if len(saver.titles) != 0 {
		t.Errorf("禁用时点击不应打开另存为：%q", saver.titles)
	}

	// 动作内的兜底：直接调用也只会提示，不弹对话框。
	app.exportLibrary(app.exportKinds()[0], false)
	if len(saver.titles) != 0 {
		t.Errorf("空库兜底不应打开另存为：%q", saver.titles)
	}
}

// TestExportTaskHistory 验证导出任务历史：无密码不二次确认、文件名与内容正确、
// 提示里有条数与「打开所在文件夹」。
func TestExportTaskHistory(t *testing.T) {
	out := filepath.Join(t.TempDir(), "portal-history.json")
	saver := &fakeFileSaver{path: out}
	app, s, tt := exportSettingsApp(t, saver, &fakeSecrets{})
	s.AppendRun(domain.RunRecord{
		ProjectID: "p1", TaskID: "t1", TaskName: "构建", Command: "make build",
		StartedAt: time.Now(), EndedAt: time.Now(), Status: domain.RunStatusExited,
		Lines: []string{"step 1", "step 2"},
	})
	confirmed := false
	app.confirm = func(string, string) bool { confirmed = true; return false }
	tt.Frame() // 记录在首帧之后写入，重绘后再断言与点击

	if err := tt.Click("导出任务历史"); err != nil {
		t.Fatalf("点击导出任务历史：%v", err)
	}
	if confirmed {
		t.Error("历史不含密码，不应二次确认")
	}
	if len(saver.titles) != 1 || saver.titles[0] != "导出任务历史" {
		t.Fatalf("应打开一次「导出任务历史」对话框：%q", saver.titles)
	}
	if name := saver.names[0]; !strings.HasPrefix(name, "portal-history-") || !strings.HasSuffix(name, ".json") {
		t.Errorf("默认文件名应为 portal-history-<日期>.json：%q", name)
	}

	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("导出文件应已写出：%v", err)
	}
	var doc storage.HistoryExport
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("导出 JSON 解析失败：%v", err)
	}
	if doc.Format != storage.ExportFormatHistory || len(doc.Runs) != 1 ||
		doc.Runs[0].Command != "make build" {
		t.Errorf("导出内容不符：%+v", doc)
	}
	if !tt.HasText("已导出 1 条运行记录 → portal-history.json") {
		t.Errorf("应有成功提示：%q", tt.Texts())
	}
	if !tt.HasText("打开所在文件夹") {
		t.Errorf("成功提示应带「打开所在文件夹」按钮：%q", tt.Texts())
	}
}
