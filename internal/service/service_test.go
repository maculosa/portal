// 文件：service_test.go
// 功能：service 层各域用例的单元测试——TempDir 真 store + 假钥匙串，
//       覆盖 project / task / deploy / backup / update / vault 六个域。
// 作者：Portal
// 日期：2026-11-10

package service

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/platform/keychain"
	"cc.banmao.portal/portal/internal/storage"
)

// testParams 是测试用的低成本 Argon2 参数（避免单测耗时过长）。
var testParams = domain.KDFParams{Time: 1, MemoryKiB: 8 * 1024, Threads: 1}

// newCore 在临时目录上加载 store 并组装 Core。
func newCore(t *testing.T) *Core {
	t.Helper()
	s, err := storage.Load(t.TempDir())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return New(s)
}

// mkDir 建一个真实目录并返回路径。
func mkDir(t *testing.T, name string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), name)
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

// fakeKeychain 是内存版 SecretStore：模拟系统钥匙串的读写与删除。
type fakeKeychain struct {
	items     map[string]string // ref → 密码
	getErrs   map[string]error  // ref → Get 注入错误
	setErrs   map[string]error  // ref → Set 注入错误
	deleteErr map[string]error  // ref → Delete 注入错误
	deleted   []string          // 记录被删除的 ref
}

// Available 报告钥匙串可用。
func (f *fakeKeychain) Available() bool { return true }

// Set 写入 ref 对应的密码，可注入错误。
func (f *fakeKeychain) Set(ref, password string) error {
	if err := f.setErrs[ref]; err != nil {
		return err
	}
	if f.items == nil {
		f.items = map[string]string{}
	}
	f.items[ref] = password
	return nil
}

// Get 返回密码；不存在返回 ErrNoSecret，可注入错误。
func (f *fakeKeychain) Get(ref string) (string, error) {
	if err := f.getErrs[ref]; err != nil {
		return "", err
	}
	v, ok := f.items[ref]
	if !ok {
		return "", keychain.ErrNoSecret
	}
	return v, nil
}

// Has 报告 ref 是否存在。
func (f *fakeKeychain) Has(ref string) bool {
	_, ok := f.items[ref]
	return ok
}

// Delete 删除 ref；幂等，可注入错误。
func (f *fakeKeychain) Delete(ref string) error {
	if err := f.deleteErr[ref]; err != nil {
		return err
	}
	f.deleted = append(f.deleted, ref)
	delete(f.items, ref)
	return nil
}

// seed 预置一项密码。
func (f *fakeKeychain) seed(ref, password string) {
	if f.items == nil {
		f.items = map[string]string{}
	}
	f.items[ref] = password
}

// TestAddProject 校验 AddProject 的三条分支：成功、非目录、重复路径。
func TestAddProject(t *testing.T) {
	c := newCore(t)

	// 成功：目录被追加进清单。
	dir := mkDir(t, "demo")
	p, err := c.AddProject(dir)
	if err != nil {
		t.Fatalf("AddProject: %v", err)
	}
	if p.Name != "demo" || p.Path != filepath.Clean(dir) {
		t.Errorf("项目字段不符: %+v", p)
	}

	// 重复：返回存储层的重复错误。
	if _, err := c.AddProject(dir + string(filepath.Separator)); !errors.Is(err, storage.ErrDuplicatePath) {
		t.Errorf("重复添加应返回 ErrDuplicatePath，得到 %v", err)
	}

	// 非目录：文件路径被拒绝。
	file := filepath.Join(t.TempDir(), "a.txt")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := c.AddProject(file); !errors.Is(err, ErrNotDirectory) {
		t.Errorf("文件路径应返回 ErrNotDirectory，得到 %v", err)
	}
	// 不存在的路径同样拒绝。
	if _, err := c.AddProject(filepath.Join(t.TempDir(), "missing")); !errors.Is(err, ErrNotDirectory) {
		t.Errorf("不存在的路径应返回 ErrNotDirectory，得到 %v", err)
	}
}

// TestRemoveProject 验证移除项目与历史清理的计数。
func TestRemoveProject(t *testing.T) {
	c := newCore(t)
	dir := mkDir(t, "gone")
	p, err := c.AddProject(dir)
	if err != nil {
		t.Fatalf("AddProject: %v", err)
	}

	c.store.AppendRun(domain.RunRecord{ProjectID: p.ID, TaskID: "t1", TaskName: "t", Status: "ok"})
	c.store.AppendDeploy(domain.DeployRecord{ProjectID: p.ID, ServerID: "s1", Status: "succeeded"})

	if runs := c.RemoveProjectRuns(p.ID); runs != 1 {
		t.Errorf("RemoveProjectRuns = %d，期望 1", runs)
	}
	if deps := c.RemoveProjectDeploys(p.ID); deps != 1 {
		t.Errorf("RemoveProjectDeploys = %d，期望 1", deps)
	}
	if !c.RemoveProject(p.ID) {
		t.Error("RemoveProject 应返回 true")
	}
	if c.RemoveProject(p.ID) {
		t.Error("重复移除应返回 false")
	}
	if _, ok := c.store.ByID(p.ID); ok {
		t.Error("移除后项目不应还在清单里")
	}
}

// TestTouchProject 验证记录最近打开时间：不存在的项目返回 false。
func TestTouchProject(t *testing.T) {
	c := newCore(t)
	dir := mkDir(t, "touch")
	p, err := c.AddProject(dir)
	if err != nil {
		t.Fatalf("AddProject: %v", err)
	}
	if !c.TouchProject(p.ID) {
		t.Error("存在的项目 TouchProject 应返回 true")
	}
	if c.TouchProject("missing") {
		t.Error("不存在的项目 TouchProject 应返回 false")
	}
	if p.LastOpenedAt.IsZero() {
		t.Error("TouchProject 后应记录打开时间")
	}
}

// TestPersistAndHistory 验证主数据与两类历史的落盘。
func TestPersistAndHistory(t *testing.T) {
	c := newCore(t)
	dir := mkDir(t, "save-me")
	if _, err := c.AddProject(dir); err != nil {
		t.Fatalf("AddProject: %v", err)
	}
	if err := c.Persist(); err != nil {
		t.Fatalf("Persist: %v", err)
	}
	if _, err := os.Stat(filepath.Join(c.Store().Dir(), "portal.json")); err != nil {
		t.Errorf("portal.json 应已写入: %v", err)
	}

	c.store.AppendRun(domain.RunRecord{ProjectID: "p1", TaskID: "t1", TaskName: "t", Status: "ok"})
	if err := c.SaveHistory(); err != nil {
		t.Errorf("SaveHistory: %v", err)
	}
	c.store.AppendDeploy(domain.DeployRecord{ProjectID: "p1", ServerID: "s1", Status: "failed"})
	if err := c.SaveDeployHistory(); err != nil {
		t.Errorf("SaveDeployHistory: %v", err)
	}
}

// TestTaskRunCleanup 验证按任务删除运行记录的两条路径。
func TestTaskRunCleanup(t *testing.T) {
	c := newCore(t)
	c.store.AppendRun(domain.RunRecord{ProjectID: "p", TaskID: "t1", TaskName: "a", Status: "ok"})
	c.store.AppendRun(domain.RunRecord{ProjectID: "p", TaskID: "t1", TaskName: "a", Status: "fail"})
	c.store.AppendRun(domain.RunRecord{ProjectID: "p", TaskID: "t2", TaskName: "b", Status: "ok"})

	if got := c.store.TaskRuns("p", "t1"); len(got) != 2 {
		t.Fatalf("准备数据失败: %d 条", len(got))
	}
	runID := c.store.TaskRuns("p", "t2")[0].ID
	if !c.DeleteRun("p", "t2", runID) {
		t.Error("DeleteRun 应返回 true")
	}
	if c.DeleteRun("p", "t2", runID) {
		t.Error("重复删除应返回 false")
	}
	if n := c.RemoveTaskRuns("p", "t1"); n != 2 {
		t.Errorf("RemoveTaskRuns = %d，期望 2", n)
	}
	if n := len(c.store.TaskRuns("p", "t1")); n != 0 {
		t.Errorf("清理后应无记录，得到 %d", n)
	}
}

// TestDeployRecords 验证部署记录的追加、查询、删除与按引用清理。
func TestDeployRecords(t *testing.T) {
	c := newCore(t)
	rec := c.store.AppendDeploy(domain.DeployRecord{
		ProjectID: "p1", ServerID: "s1", ServerName: "prod",
		Status: domain.DeployStatusSucceeded, StartedAt: time.Now(),
	})
	c.AppendDeploy(domain.DeployRecord{ProjectID: "p1", ServerID: "s1", Status: "stopped"})

	got, ok := c.DeployRunByID("p1", "s1", rec.ID)
	if !ok || got.ServerName != "prod" {
		t.Fatalf("DeployRunByID: %+v ok=%v", got, ok)
	}
	if !c.DeleteDeployRun("p1", "s1", rec.ID) {
		t.Error("DeleteDeployRun 应返回 true")
	}
	if c.DeleteDeployRun("p1", "s1", rec.ID) {
		t.Error("重复删除应返回 false")
	}

	c.AppendDeploy(domain.DeployRecord{ProjectID: "p1", ServerID: "s2", Status: "failed"})
	c.AppendDeploy(domain.DeployRecord{ProjectID: "p1", ServerID: "s2", Status: "stopped"})
	if n := c.RemoveRefDeploys("p1", "s2"); n != 2 {
		t.Errorf("RemoveRefDeploys = %d，期望 2", n)
	}
}

// TestBackupRoundTrip 验证备份数据的构建与恢复。
func TestBackupRoundTrip(t *testing.T) {
	c := newCore(t)
	dir := mkDir(t, "backed-up")
	if _, err := c.AddProject(dir); err != nil {
		t.Fatalf("AddProject: %v", err)
	}
	c.store.SetVaultAutoLockMinutes(15)

	res, err := c.BackupData()
	if err != nil {
		t.Fatalf("BackupData: %v", err)
	}
	if res.Projects != 1 {
		t.Errorf("备份项目数 = %d，期望 1", res.Projects)
	}
	if len(res.Data) == 0 {
		t.Fatal("备份数据不应为空")
	}

	// MarkBackupAttempt 落一次成功记录。
	at := time.Date(2026, 11, 10, 8, 0, 0, 0, time.UTC)
	c.MarkBackupAttempt(at, true)
	if got := c.store.Settings().LastBackupAt; !got.Equal(at) {
		t.Errorf("LastBackupAt = %v，期望 %v", got, at)
	}

	// 恢复：清空库后用备份元数据还原。
	for _, p := range c.store.Projects() {
		c.RemoveProject(p.ID)
	}
	if len(c.store.Projects()) != 0 {
		t.Fatal("清空失败")
	}
	restored, err := c.RestoreStorage(res.Data, func(ref, password string) error { return nil })
	if err != nil {
		t.Fatalf("RestoreStorage: %v", err)
	}
	if restored.Projects != 1 {
		t.Errorf("恢复项目数 = %d，期望 1", restored.Projects)
	}
	if c.store.Settings().VaultAutoLockMinutes != 15 {
		t.Errorf("恢复后设置丢失: %d", c.store.Settings().VaultAutoLockMinutes)
	}
}

// TestVaultBackupBytes 验证密码库文件的读取分支：不存在 / 存在。
func TestVaultBackupBytes(t *testing.T) {
	c := newCore(t)

	data, ok, err := c.VaultBackupBytes()
	if err != nil || ok || data != nil {
		t.Fatalf("无密码库时应返回 (nil,false,nil)，得到 (%v,%v,%v)", data, ok, err)
	}

	if err := os.WriteFile(c.VaultPath(), []byte("cipher"), 0o600); err != nil {
		t.Fatal(err)
	}
	data, ok, err = c.VaultBackupBytes()
	if err != nil || !ok || string(data) != "cipher" {
		t.Fatalf("读取结果不符: (%q,%v,%v)", data, ok, err)
	}
}

// coreDirWithVault 建一个含真实密码库的临时 Core（供 InstallVaultFile 用例复用）。
func coreDirWithVault(t *testing.T) *Core {
	t.Helper()
	c := newCore(t)
	if _, err := keychain.CreateVault(c.VaultPath(), "master-pass", map[string]string{"ref/a": "pwd"}, testParams); err != nil {
		t.Fatalf("CreateVault: %v", err)
	}
	return c
}

// TestInstallVaultFileReplacesCurrent 验证：另一份密码库字节能替换当前库，
// 且当前库先被另存为 .pre-restore.bak。
func TestInstallVaultFileReplacesCurrent(t *testing.T) {
	c := coreDirWithVault(t)
	backup, ok, err := c.VaultBackupBytes()
	if err != nil || !ok {
		t.Fatalf("读取密码库: ok=%v err=%v", ok, err)
	}

	// 换到新目录，模拟「从备份恢复到干净环境」。
	other, err := storage.Load(t.TempDir())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	c2 := New(other)
	v, err := c2.InstallVaultFile(backup)
	if err != nil {
		t.Fatalf("InstallVaultFile: %v", err)
	}
	if v == nil {
		t.Fatal("InstallVaultFile 应返回新打开的密码库")
	}
	if err := v.Unlock("master-pass"); err != nil {
		t.Errorf("用备份主密码解锁失败: %v", err)
	}

	// 再恢复一次：当前库应先被另存为 .pre-restore.bak。
	if _, err := c2.InstallVaultFile(backup); err != nil {
		t.Fatalf("二次 InstallVaultFile: %v", err)
	}
	if _, err := os.Stat(c2.VaultPath() + ".pre-restore.bak"); err != nil {
		t.Errorf("应生成 pre-restore 备份: %v", err)
	}
}

// TestOpenVaultMissing 验证文件不存在时报 keychain.ErrVaultNotExist。
func TestOpenVaultMissing(t *testing.T) {
	c := newCore(t)
	if _, err := c.OpenVault(); !errors.Is(err, keychain.ErrVaultNotExist) {
		t.Errorf("OpenVault 应返回 ErrVaultNotExist，得到 %v", err)
	}
}

// TestAutoLockMinutes 验证默认值与显式设置。
func TestAutoLockMinutes(t *testing.T) {
	c := newCore(t)
	if got := c.AutoLockMinutes(); got != 5 {
		t.Errorf("默认自动锁定 = %d，期望 5", got)
	}
	c.store.SetVaultAutoLockMinutes(15)
	if got := c.AutoLockMinutes(); got != 15 {
		t.Errorf("设置后自动锁定 = %d，期望 15", got)
	}
}

// TestUpdateCheck 验证检查更新入口的注入、可用性与执行。
func TestUpdateCheck(t *testing.T) {
	c := newCore(t)
	if c.UpdateCheckable() {
		t.Error("未注入时应报告不可用")
	}
	c.CheckForUpdate() // 空操作，不应 panic

	called := 0
	c.SetUpdateCheck(func() { called++ })
	if !c.UpdateCheckable() {
		t.Error("注入后应报告可用")
	}
	c.CheckForUpdate()
	c.CheckForUpdate()
	if called != 2 {
		t.Errorf("调用次数 = %d，期望 2", called)
	}
}

// TestCreateVaultWithMigration 验证创建密码库并迁移钥匙串密码的全流程。
func TestCreateVaultWithMigration(t *testing.T) {
	c := newCore(t)
	k := &fakeKeychain{}
	k.seed("ref/a", "pwd-a")
	k.seed("ref/b", "pwd-b")
	k.seed("ref/gone", "")
	delete(k.items, "ref/gone") // 模拟不存在的项：Get 返回 ErrNoSecret 而不计失败
	k.getErrs = map[string]error{"ref/b": errors.New("读取被拒")}

	res, err := c.CreateVaultWithMigration("master-pass", testParams, k, []string{"ref/a", "ref/b", "ref/gone"})
	if err != nil {
		t.Fatalf("CreateVaultWithMigration: %v", err)
	}
	if res.Vault == nil {
		t.Fatal("应返回新密码库")
	}
	if res.Migrated != 1 || res.ReadFailed != 1 {
		t.Errorf("迁移统计 = migrated:%d readFailed:%d，期望 1/1", res.Migrated, res.ReadFailed)
	}
	// 迁移成功的项应从钥匙串清理。
	if k.Has("ref/a") {
		t.Error("已迁移的 ref/a 应从钥匙串删除")
	}
	// 读取失败的项应保留。
	if !k.Has("ref/b") {
		t.Error("读取失败的 ref/b 应留在钥匙串")
	}
	// 新库能用主密码打开并看到迁移的密码。
	v, err := c.OpenVault()
	if err != nil {
		t.Fatalf("OpenVault: %v", err)
	}
	if err := v.Unlock("master-pass"); err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	if got, err := v.Get("ref/a"); err != nil || got != "pwd-a" {
		t.Errorf("库内密码 = %q err=%v，期望 pwd-a", got, err)
	}
}

// TestRekeyVault 验证改密：直接改、锁定态带旧密码改、托管同步失败降级。
func TestRekeyVault(t *testing.T) {
	c := newCore(t)
	k := &fakeKeychain{}

	// 场景一：解锁态直接改密，托管成功。
	v, err := keychain.CreateVault(c.VaultPath(), "old-pass", nil, testParams)
	if err != nil {
		t.Fatalf("CreateVault: %v", err)
	}
	failed, err := c.RekeyVault(v, "", "new-pass", false, true, k)
	if err != nil || failed {
		t.Fatalf("RekeyVault: failed=%v err=%v", failed, err)
	}
	if got := k.items[keychain.VaultMasterRef]; got != "new-pass" {
		t.Errorf("托管项 = %q，期望 new-pass", got)
	}
	if err := v.Unlock("new-pass"); err != nil {
		t.Errorf("新密码解锁失败: %v", err)
	}

	// 场景二：锁定态用旧密码改密。
	v2, err := keychain.CreateVault(c.VaultPath()+".2", "secret", nil, testParams)
	if err != nil {
		t.Fatalf("CreateVault: %v", err)
	}
	v2.Lock()
	if _, err := c.RekeyVault(v2, "wrong", "next", true, false, nil); !errors.Is(err, keychain.ErrVaultAuth) {
		t.Errorf("旧密码错误应返回 ErrVaultAuth，得到 %v", err)
	}
	if _, err := c.RekeyVault(v2, "secret", "next", true, false, nil); err != nil {
		t.Errorf("正确旧密码改密失败: %v", err)
	}

	// 场景三：托管写入失败 → 删除托管项并报告 custodyFailed。
	k3 := &fakeKeychain{setErrs: map[string]error{keychain.VaultMasterRef: errors.New("钥匙串拒绝")}}
	v3, err := keychain.CreateVault(c.VaultPath()+".3", "pass-3", nil, testParams)
	if err != nil {
		t.Fatalf("CreateVault: %v", err)
	}
	failed, err = c.RekeyVault(v3, "", "next-3", false, true, k3)
	if err != nil {
		t.Fatalf("RekeyVault: %v", err)
	}
	if !failed {
		t.Error("托管写入失败应报告 custodyFailed")
	}
	if k3.Has(keychain.VaultMasterRef) {
		t.Error("托管失败时应清理钥匙串里的托管项")
	}
}

// TestDeleteVaultFile 验证删除密码库文件与托管项清理。
func TestDeleteVaultFile(t *testing.T) {
	c := newCore(t)
	k := &fakeKeychain{}
	k.seed(keychain.VaultMasterRef, "master")
	if _, err := keychain.CreateVault(c.VaultPath(), "master", nil, testParams); err != nil {
		t.Fatalf("CreateVault: %v", err)
	}

	cleanup, err := c.DeleteVaultFile(k)
	if err != nil {
		t.Fatalf("DeleteVaultFile: %v", err)
	}
	if cleanup != nil {
		t.Errorf("清理不应失败: %v", cleanup)
	}
	if _, err := os.Stat(c.VaultPath()); !errors.Is(err, os.ErrNotExist) {
		t.Error("密码库文件应已删除")
	}
	if k.Has(keychain.VaultMasterRef) {
		t.Error("钥匙串托管项应已清理")
	}

	// 文件不存在时是空操作（幂等）。
	if _, err := c.DeleteVaultFile(k); err != nil {
		t.Errorf("重复删除应幂等: %v", err)
	}
}
