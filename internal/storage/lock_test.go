// 文件：lock_test.go
// 功能：验证数据锁的同进程互斥、超时/取消、幂等释放、跨进程互斥与崩溃恢复。
// 作者：Portal
// 日期：2026-12-05

package storage

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestDataLockLocalMutex 验证同目录第二次非阻塞加锁失败，释放后可重新获取且重复释放安全。
func TestDataLockLocalMutex(t *testing.T) {
	dir := t.TempDir()
	first, err := TryDataLock(dir)
	if err != nil {
		t.Fatalf("首次加锁：%v", err)
	}
	if _, err := TryDataLock(dir); !errors.Is(err, ErrDataLocked) {
		t.Fatalf("第二次加锁应返回 ErrDataLocked，得到 %v", err)
	}
	if err := first.Release(); err != nil {
		t.Fatalf("释放：%v", err)
	}
	if err := first.Release(); err != nil {
		t.Fatalf("重复释放应安全：%v", err)
	}
	second, err := TryDataLock(dir)
	if err != nil {
		t.Fatalf("释放后重新加锁：%v", err)
	}
	if err := second.Release(); err != nil {
		t.Fatal(err)
	}
}

// TestDataLockWaitTimeoutAndCancel 验证有限等待、超时和 context 取消，且失败后不消耗锁令牌。
func TestDataLockWaitTimeoutAndCancel(t *testing.T) {
	dir := t.TempDir()
	held, err := TryDataLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Release()

	start := time.Now()
	_, err = AcquireDataLock(context.Background(), dir, 150*time.Millisecond)
	if !errors.Is(err, ErrLockTimeout) {
		t.Fatalf("等待应超时，得到 %v", err)
	}
	if elapsed := time.Since(start); elapsed < 100*time.Millisecond || elapsed > 2*time.Second {
		t.Fatalf("超时等待时长异常：%s", elapsed)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, timeout := range []time.Duration{0, time.Second} {
		if _, err := AcquireDataLock(ctx, dir, timeout); !errors.Is(err, context.Canceled) {
			t.Fatalf("预取消且 timeout=%s 应返回 context.Canceled，得到 %v", timeout, err)
		}
	}
	if _, err := TryDataLockForCLI(ctx, dir, 0); !errors.Is(err, context.Canceled) {
		t.Fatalf("CLI 零等待预取消也应保留 context.Canceled，得到 %v", err)
	}
	appLock, err := acquireAppLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := TryDataLockForCLI(ctx, dir, 0); !errors.Is(err, context.Canceled) {
		t.Fatalf("App 冲突与取消同时存在时应优先报告 context.Canceled，得到 %v", err)
	}
	_ = appLock.Release()
	if _, err := AcquireDataLock(context.Background(), dir, -time.Second); err == nil {
		t.Fatal("负 timeout 应报错")
	}

	// 等待失败不能污染进程内令牌：释放后立即可获取。
	if err := held.Release(); err != nil {
		t.Fatal(err)
	}
	acquired, err := AcquireDataLock(context.Background(), dir, 0)
	if err != nil {
		t.Fatalf("等待失败后令牌应保持完整：%v", err)
	}
	_ = acquired.Release()
}

// TestDataLockWaitUntilRelease 验证等待者在持有者释放后获得锁。
func TestDataLockWaitUntilRelease(t *testing.T) {
	dir := t.TempDir()
	held, err := TryDataLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(120 * time.Millisecond)
		_ = held.Release()
	}()
	acquired, err := AcquireDataLock(context.Background(), dir, 2*time.Second)
	if err != nil {
		t.Fatalf("释放后等待者应获得锁：%v", err)
	}
	_ = acquired.Release()
}

// TestLoadForAppRejectsLockedDirectory 验证 App 加载遇锁失败，释放后可正常加载并释放 Store 锁。
func TestLoadForAppRejectsLockedDirectory(t *testing.T) {
	dir := t.TempDir()
	held, err := TryDataLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	appLock, err := acquireAppLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	if store, err := LoadForApp(dir); !errors.Is(err, ErrDataLocked) || store != nil {
		t.Fatalf("持锁目录应拒绝 App 加载：%+v, %v", store, err)
	}
	_ = appLock.Release()
	_ = held.Release()
	store, err := LoadForApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := TryDataLockForCLI(context.Background(), dir, time.Second); !errors.Is(err, ErrAppRunning) {
		t.Fatalf("App 存活时 CLI 应立即得到 ErrAppRunning，得到 %v", err)
	}
	if err := store.ReleaseLock(); err != nil {
		t.Fatal(err)
	}
	if err := store.ReleaseLock(); err != nil {
		t.Fatalf("Store 重复释放应安全：%v", err)
	}
	cliLock, err := TryDataLockForCLI(context.Background(), dir, time.Second)
	if err != nil {
		t.Fatalf("App 退出后 CLI 应可加锁：%v", err)
	}
	_ = cliLock.Release()
}

// TestDataLockCrossProcess 启动真实子进程持锁，验证跨进程互斥和进程退出后自动恢复。
func TestDataLockCrossProcess(t *testing.T) {
	dir := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=TestDataLockHelperProcess", "--", dir)
	cmd.Env = append(os.Environ(), "PORTAL_LOCK_HELPER=1")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()

	buffer := make([]byte, 8)
	if _, err := stdout.Read(buffer); err != nil {
		t.Fatalf("等待子进程加锁：%v", err)
	}
	if _, err := TryDataLock(dir); !errors.Is(err, ErrDataLocked) {
		t.Fatalf("其他进程持锁时应返回 ErrDataLocked，得到 %v", err)
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := AcquireDataLock(canceled, dir, 0); !errors.Is(err, context.Canceled) {
		t.Fatalf("跨进程持锁且零等待预取消应优先返回 context.Canceled，得到 %v", err)
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()

	deadline := time.Now().Add(2 * time.Second)
	for {
		lock, err := TryDataLock(dir)
		if err == nil {
			_ = lock.Release()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("子进程退出后 OS 锁未释放：%v", err)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// TestDataLockHelperProcess 是跨进程测试的持锁辅助进程；通过 stdout 告知父进程已就绪。
func TestDataLockHelperProcess(t *testing.T) {
	if os.Getenv("PORTAL_LOCK_HELPER") != "1" {
		t.Skip("仅由 TestDataLockCrossProcess 启动")
	}
	args := strings.Split(strings.Join(os.Args, " "), " -- ")
	if len(args) != 2 {
		t.Fatalf("缺少数据目录参数：%v", os.Args)
	}
	lock, err := TryDataLock(args[1])
	if err != nil {
		fmt.Fprint(os.Stderr, err)
		os.Exit(2)
	}
	defer lock.Release()
	fmt.Fprint(os.Stdout, "locked")
	time.Sleep(30 * time.Second)
}

// TestLockedWritersReloadBeforeSave 模拟两个串行写者在锁内重新加载，验证不会丢失前一个项目。
func TestLockedWritersReloadBeforeSave(t *testing.T) {
	dir := t.TempDir()
	firstLock, err := AcquireDataLock(context.Background(), dir, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	first, err := LoadReadOnly(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := first.Add(t.TempDir(), "first"); err != nil {
		t.Fatal(err)
	}
	if err := first.Save(); err != nil {
		t.Fatal(err)
	}
	if err := firstLock.Release(); err != nil {
		t.Fatal(err)
	}

	secondLock, err := AcquireDataLock(context.Background(), dir, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer secondLock.Release()
	second, err := LoadReadOnly(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(second.Projects()) != 1 || second.Projects()[0].Name != "first" {
		t.Fatalf("第二个写者必须在锁内重新加载，才能看到第一个项目：%+v", second.Projects())
	}
	if _, err := second.Add(t.TempDir(), "second"); err != nil {
		t.Fatal(err)
	}
	if err := second.Save(); err != nil {
		t.Fatal(err)
	}
	reloaded, err := LoadReadOnly(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(reloaded.Projects()) != 2 {
		t.Fatalf("两次写入都应保留，得到 %d 个项目", len(reloaded.Projects()))
	}
}

// TestDataLockPathIsInsideDataDir 验证锁文件名固定且不会落到其他目录。
func TestDataLockPathIsInsideDataDir(t *testing.T) {
	dir := t.TempDir()
	lock, err := TryDataLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Release()
	if filepath.Dir(lock.path) != dir || filepath.Base(lock.path) != dataLockFileName {
		t.Fatalf("锁路径错误：%s", lock.path)
	}
}
