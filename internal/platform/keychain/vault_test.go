package keychain

import (
	"cc.banmao.portal/portal/internal/domain"

	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// vaultTestParams 是测试用的低成本 Argon2id 参数：8 MiB / 1 次 / 1 线程。
var vaultTestParams = domain.KDFParams{Time: 1, MemoryKiB: 8 * 1024, Threads: 1}

const vaultTestMaster = "correct horse battery staple"

// newVaultForTest 在临时目录创建一个密码库并返回它。
func newVaultForTest(t *testing.T, entries map[string]string) (*Vault, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "vault.portalvault")
	v, err := CreateVault(path, vaultTestMaster, entries, vaultTestParams)
	if err != nil {
		t.Fatalf("CreateVault: %v", err)
	}
	return v, path
}

// readVaultFile 读取密码库文件的原始字节。
func readVaultFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// mutatedVault 把 src 复制一份、应用 mutate 后写到新的临时文件，返回路径。
func mutatedVault(t *testing.T, src []byte, mutate func([]byte)) string {
	t.Helper()
	data := append([]byte(nil), src...)
	mutate(data)
	return vaultFile(t, data)
}

// vaultFile 把 data 原样写到新的临时文件，返回路径。
func vaultFile(t *testing.T, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "vault.portalvault")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestVaultCreateOpenUnlock 验证创建、落盘格式、权限与重新打开后的解锁往返。
func TestVaultCreateOpenUnlock(t *testing.T) {
	const master = vaultTestMaster
	entries := map[string]string{
		"server:a:ssh":     "hunter2-ssh",
		"server:a:panel:p": "hunter2-panel",
		"account:b":        "hunter2-account",
	}
	v, path := newVaultForTest(t, entries)
	if v.Locked() {
		t.Fatal("CreateVault 返回的密码库应已解锁")
	}
	for ref, want := range entries {
		if got, err := v.Get(ref); err != nil || got != want {
			t.Fatalf("Get(%q) = %q, %v；期望 %q", ref, got, err, want)
		}
	}

	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := st.Mode().Perm(); perm != 0o600 {
		t.Errorf("文件权限为 %o，期望 600", perm)
	}

	data := readVaultFile(t, path)
	if !bytes.Equal(data[:8], []byte("PRTLVLT\x01")) {
		t.Errorf("magic 为 %q", data[:8])
	}
	if data[8] != 1 {
		t.Errorf("文件版本为 %d，期望 1", data[8])
	}
	if data[9] != 1 {
		t.Errorf("KDF id 为 %d，期望 1（Argon2id）", data[9])
	}
	if got := binary.LittleEndian.Uint32(data[10:14]); got != vaultTestParams.Time {
		t.Errorf("time 为 %d，期望 %d", got, vaultTestParams.Time)
	}
	if got := binary.LittleEndian.Uint32(data[14:18]); got != vaultTestParams.MemoryKiB {
		t.Errorf("memory 为 %d，期望 %d", got, vaultTestParams.MemoryKiB)
	}
	if data[18] != vaultTestParams.Threads {
		t.Errorf("threads 为 %d，期望 %d", data[18], vaultTestParams.Threads)
	}
	if data[19] != 0 {
		t.Errorf("保留字节为 %d，期望 0", data[19])
	}

	// 引用名与密码都应在密文里，磁盘上不应出现。
	for _, text := range []string{"hunter2-ssh", "hunter2-panel", "hunter2-account", "server:a:ssh", "account:b"} {
		if bytes.Contains(data, []byte(text)) {
			t.Errorf("密码库文件里出现了明文 %q", text)
		}
	}

	// 重新打开后是锁定态，解锁后可读。
	reopened, err := OpenVault(path)
	if err != nil {
		t.Fatalf("OpenVault: %v", err)
	}
	if !reopened.Locked() {
		t.Fatal("重新打开后应处于锁定态")
	}
	if _, err := reopened.Get("server:a:ssh"); !errors.Is(err, ErrVaultLocked) {
		t.Fatalf("锁定态 Get 应返回 ErrVaultLocked，得到 %v", err)
	}
	if err := reopened.Unlock(master); err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	if got, err := reopened.Get("account:b"); err != nil || got != "hunter2-account" {
		t.Fatalf("解锁后 Get = %q, %v", got, err)
	}
	if reopened.LastUse().IsZero() {
		t.Error("解锁后 LastUse 不应为零值")
	}

	if leftovers, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".vault-*.tmp")); len(leftovers) > 0 {
		t.Errorf("成功写入后残留临时文件：%v", leftovers)
	}
}

// TestVaultUnlockWrongMaster 验证错误主密码被拒绝，且密码库保持锁定、原文件可用。
func TestVaultUnlockWrongMaster(t *testing.T) {
	v, path := newVaultForTest(t, map[string]string{"k": "v"})
	v.Lock()

	if err := v.Unlock("wrong master"); !errors.Is(err, ErrVaultAuth) {
		t.Fatalf("错误主密码应返回 ErrVaultAuth，得到 %v", err)
	}
	if !v.Locked() {
		t.Fatal("解锁失败后应保持锁定")
	}
	if err := v.Unlock(vaultTestMaster); err != nil {
		t.Fatalf("正确主密码解锁失败：%v", err)
	}

	// 错误主密码不应破坏文件。
	again, err := OpenVault(path)
	if err != nil {
		t.Fatalf("OpenVault: %v", err)
	}
	if err := again.Unlock(vaultTestMaster); err != nil {
		t.Fatalf("重新解锁失败：%v", err)
	}
}

// TestVaultTamperHeader 验证头部字段被改动后要么格式错误、要么认证失败。
func TestVaultTamperHeader(t *testing.T) {
	_, path := newVaultForTest(t, map[string]string{"k": "v"})
	src := readVaultFile(t, path)

	formatCases := []struct {
		name   string
		offset int
		value  byte
	}{
		{"magic", 0, src[0] ^ 0xff},
		{"version", 8, 2},
		{"kdf", 9, 2},
		{"reserved", 19, 1},
	}
	for _, tc := range formatCases {
		t.Run(tc.name, func(t *testing.T) {
			p := mutatedVault(t, src, func(b []byte) { b[tc.offset] = tc.value })
			if _, err := OpenVault(p); !errors.Is(err, ErrVaultFormat) {
				t.Fatalf("应返回 ErrVaultFormat，得到 %v", err)
			}
		})
	}

	authCases := []struct {
		name   string
		mutate func([]byte)
	}{
		{"salt", func(b []byte) { b[20] ^= 0xff }},
		{"nonce", func(b []byte) { b[36] ^= 0xff }},
		{"params", func(b []byte) { binary.LittleEndian.PutUint32(b[10:14], 2) }},
		{"ciphertext", func(b []byte) { b[len(b)-1] ^= 0xff }},
	}
	for _, tc := range authCases {
		t.Run(tc.name, func(t *testing.T) {
			p := mutatedVault(t, src, tc.mutate)
			v, err := OpenVault(p)
			if err != nil {
				t.Fatalf("OpenVault: %v", err)
			}
			if err := v.Unlock(vaultTestMaster); !errors.Is(err, ErrVaultAuth) {
				t.Fatalf("应返回 ErrVaultAuth，得到 %v", err)
			}
			if !v.Locked() {
				t.Error("认证失败后应保持锁定")
			}
		})
	}
}

// TestVaultRejectsBadParamsOnRead 验证越界参数、截断与超长密文一律按格式错误拒绝。
func TestVaultRejectsBadParamsOnRead(t *testing.T) {
	_, path := newVaultForTest(t, map[string]string{"k": "v"})
	src := readVaultFile(t, path)

	cases := []struct {
		name   string
		mutate func([]byte) []byte
	}{
		{"time-zero", func(b []byte) []byte { binary.LittleEndian.PutUint32(b[10:14], 0); return b }},
		{"time-too-high", func(b []byte) []byte { binary.LittleEndian.PutUint32(b[10:14], 11); return b }},
		{"memory-zero", func(b []byte) []byte { binary.LittleEndian.PutUint32(b[14:18], 0); return b }},
		{"memory-too-low", func(b []byte) []byte { binary.LittleEndian.PutUint32(b[14:18], 8*1024-1); return b }},
		{"memory-too-high", func(b []byte) []byte { binary.LittleEndian.PutUint32(b[14:18], 1<<20+1); return b }},
		{"threads-zero", func(b []byte) []byte { b[18] = 0; return b }},
		{"threads-too-high", func(b []byte) []byte { b[18] = 17; return b }},
		{"truncated-header", func(b []byte) []byte { return b[:47] }},
		{"ciphertext-too-short", func(b []byte) []byte { return b[:48+15] }},
		{"ciphertext-too-long", func(b []byte) []byte {
			out := append([]byte(nil), b[:48]...)
			return append(out, make([]byte, vaultMaxCiphertext+1)...)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := vaultFile(t, tc.mutate(append([]byte(nil), src...)))
			if _, err := OpenVault(p); !errors.Is(err, ErrVaultFormat) {
				t.Fatalf("应返回 ErrVaultFormat，得到 %v", err)
			}
		})
	}
}

// TestVaultSetDeletePersist 验证写入 / 删除立即落盘，删除幂等。
func TestVaultSetDeletePersist(t *testing.T) {
	v, path := newVaultForTest(t, map[string]string{"server:a:ssh": "old"})

	if err := v.Set("server:a:ssh", "new"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if err := v.Set("account:b", "pw-b"); err != nil {
		t.Fatalf("Set: %v", err)
	}

	reopened, err := OpenVault(path)
	if err != nil {
		t.Fatalf("OpenVault: %v", err)
	}
	if err := reopened.Unlock(vaultTestMaster); err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	if got, err := reopened.Get("server:a:ssh"); err != nil || got != "new" {
		t.Fatalf("Set 后 Get = %q, %v", got, err)
	}
	if got, err := reopened.Get("account:b"); err != nil || got != "pw-b" {
		t.Fatalf("Set 后 Get = %q, %v", got, err)
	}

	if err := reopened.Delete("server:a:ssh"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if err := reopened.Delete("server:a:ssh"); err != nil {
		t.Fatalf("重复 Delete 应为空操作，得到 %v", err)
	}
	if reopened.Has("server:a:ssh") {
		t.Error("删除后 Has 应返回 false")
	}
	if _, err := reopened.Get("server:a:ssh"); !errors.Is(err, ErrNoSecret) {
		t.Fatalf("删除后 Get 应返回 ErrNoSecret，得到 %v", err)
	}

	// 删除已落盘。
	third, err := OpenVault(path)
	if err != nil {
		t.Fatalf("OpenVault: %v", err)
	}
	if err := third.Unlock(vaultTestMaster); err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	if third.Has("server:a:ssh") {
		t.Error("重新打开后已删除的项仍存在")
	}
}

// TestVaultLockBehavior 验证锁定后读写被拒绝、密钥与条目被丢弃，重新解锁可用。
func TestVaultLockBehavior(t *testing.T) {
	v, _ := newVaultForTest(t, map[string]string{"k": "v"})
	v.Lock()
	v.Lock() // 重复锁定不应 panic

	if !v.Locked() {
		t.Fatal("Lock 后应处于锁定态")
	}
	if v.key != nil {
		t.Error("锁定后应丢弃派生密钥")
	}
	if v.entries != nil {
		t.Error("锁定后应丢弃内存中的条目")
	}
	if _, err := v.Get("k"); !errors.Is(err, ErrVaultLocked) {
		t.Errorf("Get 应返回 ErrVaultLocked，得到 %v", err)
	}
	if v.Has("k") {
		t.Error("锁定态 Has 应返回 false")
	}
	if err := v.Set("k", "x"); !errors.Is(err, ErrVaultLocked) {
		t.Errorf("Set 应返回 ErrVaultLocked，得到 %v", err)
	}
	if err := v.Delete("k"); !errors.Is(err, ErrVaultLocked) {
		t.Errorf("Delete 应返回 ErrVaultLocked，得到 %v", err)
	}
	if err := v.Rekey("new"); !errors.Is(err, ErrVaultLocked) {
		t.Errorf("Rekey 应返回 ErrVaultLocked，得到 %v", err)
	}
	if err := v.Unlock(vaultTestMaster); err != nil {
		t.Fatalf("重新解锁失败：%v", err)
	}
	if got, err := v.Get("k"); err != nil || got != "v" {
		t.Fatalf("重新解锁后 Get = %q, %v", got, err)
	}
}

// TestVaultLastUse 验证解锁与读写会推进最近使用时间。
func TestVaultLastUse(t *testing.T) {
	v, _ := newVaultForTest(t, map[string]string{"k": "v"})
	last := v.LastUse()
	if last.IsZero() {
		t.Fatal("创建后 LastUse 不应为零值")
	}

	time.Sleep(2 * time.Millisecond)
	if _, err := v.Get("k"); err != nil {
		t.Fatal(err)
	}
	if !v.LastUse().After(last) {
		t.Error("Get 应推进 LastUse")
	}

	last = v.LastUse()
	time.Sleep(2 * time.Millisecond)
	v.Lock()
	if err := v.Unlock(vaultTestMaster); err != nil {
		t.Fatal(err)
	}
	if !v.LastUse().After(last) {
		t.Error("Unlock 应推进 LastUse")
	}
}

// TestVaultRekey 验证换主密码后旧密码失效、旧文件副本仍可用、salt / nonce 更新。
func TestVaultRekey(t *testing.T) {
	v, path := newVaultForTest(t, map[string]string{"k": "v"})
	oldData := readVaultFile(t, path)
	oldSalt := append([]byte(nil), oldData[20:36]...)
	oldNonce := append([]byte(nil), oldData[36:48]...)
	oldPath := filepath.Join(filepath.Dir(path), "old.portalvault")
	if err := os.WriteFile(oldPath, oldData, 0o600); err != nil {
		t.Fatal(err)
	}

	if err := v.Rekey("brand new master"); err != nil {
		t.Fatalf("Rekey: %v", err)
	}
	if v.Locked() {
		t.Error("Rekey 后应保持解锁")
	}
	newData := readVaultFile(t, path)
	if bytes.Equal(oldSalt, newData[20:36]) {
		t.Error("Rekey 后 salt 应变化")
	}
	if bytes.Equal(oldNonce, newData[36:48]) {
		t.Error("Rekey 后 nonce 应变化")
	}

	v.Lock()
	if err := v.Unlock(vaultTestMaster); !errors.Is(err, ErrVaultAuth) {
		t.Fatalf("旧主密码应失效，得到 %v", err)
	}
	if err := v.Unlock("brand new master"); err != nil {
		t.Fatalf("新主密码解锁失败：%v", err)
	}
	if got, err := v.Get("k"); err != nil || got != "v" {
		t.Fatalf("Rekey 后 Get = %q, %v", got, err)
	}

	// 旧文件与旧主密码仍能配对（备份语义）。
	old, err := OpenVault(oldPath)
	if err != nil {
		t.Fatalf("OpenVault(old): %v", err)
	}
	if err := old.Unlock(vaultTestMaster); err != nil {
		t.Fatalf("旧文件用旧主密码解锁失败：%v", err)
	}
	if got, err := old.Get("k"); err != nil || got != "v" {
		t.Fatalf("旧文件 Get = %q, %v", got, err)
	}
}

// TestVaultVerifyVault 验证备份字节的格式与主密码预检，不落盘。
func TestVaultVerifyVault(t *testing.T) {
	_, path := newVaultForTest(t, map[string]string{"k": "v"})
	data := readVaultFile(t, path)

	if err := VerifyVault(data, vaultTestMaster); err != nil {
		t.Fatalf("VerifyVault 正确密码失败：%v", err)
	}
	if err := VerifyVault(data, "wrong"); !errors.Is(err, ErrVaultAuth) {
		t.Fatalf("错误密码应返回 ErrVaultAuth，得到 %v", err)
	}
	if err := VerifyVault(nil, vaultTestMaster); !errors.Is(err, ErrVaultFormat) {
		t.Fatalf("空数据应返回 ErrVaultFormat，得到 %v", err)
	}
	if err := VerifyVault(data[:40], vaultTestMaster); !errors.Is(err, ErrVaultFormat) {
		t.Fatalf("截断数据应返回 ErrVaultFormat，得到 %v", err)
	}

	tampered := append([]byte(nil), data...)
	tampered[8] = 99
	if err := VerifyVault(tampered, vaultTestMaster); !errors.Is(err, ErrVaultFormat) {
		t.Fatalf("未知版本应返回 ErrVaultFormat，得到 %v", err)
	}
}

// TestVaultOpenMissingAndCreateInvalid 验证文件不存在与创建参数越界的错误。
func TestVaultOpenMissingAndCreateInvalid(t *testing.T) {
	if _, err := OpenVault(filepath.Join(t.TempDir(), "missing.portalvault")); !errors.Is(err, ErrVaultNotExist) {
		t.Fatalf("文件不存在应返回 ErrVaultNotExist，得到 %v", err)
	}

	bad := map[string]domain.KDFParams{
		"time-zero":        {Time: 0, MemoryKiB: 8 * 1024, Threads: 1},
		"time-too-high":    {Time: 11, MemoryKiB: 8 * 1024, Threads: 1},
		"memory-zero":      {Time: 1, MemoryKiB: 0, Threads: 1},
		"memory-too-low":   {Time: 1, MemoryKiB: 8*1024 - 1, Threads: 1},
		"memory-too-high":  {Time: 1, MemoryKiB: 1<<20 + 1, Threads: 1},
		"threads-zero":     {Time: 1, MemoryKiB: 8 * 1024, Threads: 0},
		"threads-too-high": {Time: 1, MemoryKiB: 8 * 1024, Threads: 17},
	}
	for name, params := range bad {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "vault.portalvault")
			if _, err := CreateVault(path, vaultTestMaster, nil, params); !errors.Is(err, ErrVaultFormat) {
				t.Fatalf("应返回 ErrVaultFormat，得到 %v", err)
			}
			if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("参数非法时不应创建文件")
			}
		})
	}

	// 空库合法。
	path := filepath.Join(t.TempDir(), "vault.portalvault")
	v, err := CreateVault(path, vaultTestMaster, nil, vaultTestParams)
	if err != nil {
		t.Fatalf("创建空库失败：%v", err)
	}
	if _, err := v.Get("nope"); !errors.Is(err, ErrNoSecret) {
		t.Fatalf("空库 Get 应返回 ErrNoSecret，得到 %v", err)
	}
}

// TestVaultAtomicWriteCleanup 验证失败写入不残留临时文件，且不改变内存状态。
func TestVaultAtomicWriteCleanup(t *testing.T) {
	t.Run("rename-failure", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(dir, "vault.portalvault")
		if err := os.Mkdir(target, 0o700); err != nil {
			t.Fatal(err)
		}
		if _, err := CreateVault(target, vaultTestMaster, nil, vaultTestParams); err == nil {
			t.Fatal("目标为目录时创建应失败")
		}
		if leftovers, _ := filepath.Glob(filepath.Join(dir, ".vault-*.tmp")); len(leftovers) > 0 {
			t.Errorf("失败后残留临时文件：%v", leftovers)
		}
	})

	t.Run("write-failure-keeps-state", func(t *testing.T) {
		v, path := newVaultForTest(t, map[string]string{"k": "v"})
		dir := filepath.Dir(path)
		if err := os.Chmod(dir, 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })

		if err := v.Set("new", "pw"); err == nil {
			t.Fatal("目录不可写时 Set 应失败")
		}
		if _, err := v.Get("new"); !errors.Is(err, ErrNoSecret) {
			t.Errorf("写入失败后内存不应出现新条目，得到 %v", err)
		}

		if err := os.Chmod(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if leftovers, _ := filepath.Glob(filepath.Join(dir, ".vault-*.tmp")); len(leftovers) > 0 {
			t.Errorf("失败后残留临时文件：%v", leftovers)
		}
	})
}

// TestVaultConcurrentAccess 验证多协程读写不会数据竞争（配合 -race）。
func TestVaultConcurrentAccess(t *testing.T) {
	v, _ := newVaultForTest(t, map[string]string{"k": "v"})

	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				if got, err := v.Get("k"); err != nil || got != "v" {
					errs <- fmt.Errorf("Get = %q, %v", got, err)
					return
				}
				if !v.Has("k") {
					errs <- errors.New("Has 返回 false")
					return
				}
			}
		}()
	}
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if err := v.Set(fmt.Sprintf("w:%d", i), "pw"); err != nil {
				errs <- fmt.Errorf("Set: %w", err)
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}
