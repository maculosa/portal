// 文件：lock.go
// 功能：Portal 数据目录的跨进程排他锁。App 长期持有，CLI 写操作在锁内重新加载并保存。
//       锁文件只是 OS 锁的载体；进程退出后由系统自动释放，不通过删除文件判断持锁状态。
// 作者：Portal
// 日期：2026-12-05

package storage

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	// dataLockFileName 是锁载体文件名；旧版 App 会忽略这个未知文件。
	dataLockFileName = "portal.json.lock"
	// lockRetryInterval 是等待其他进程释放锁时的重试间隔。
	lockRetryInterval = 100 * time.Millisecond
)

var (
	// ErrDataLocked 表示非阻塞获取时锁已被其他 App / CLI 持有。
	ErrDataLocked = errors.New("数据目录已被 Portal 或另一个 portalctl 占用")
	// ErrLockTimeout 表示在指定等待时间内仍未获得锁。
	ErrLockTimeout = errors.New("等待 Portal 数据锁超时")
	// ErrAppRunning 表示运行中的桌面 App 长期持有数据锁，CLI 写操作必须放弃。
	ErrAppRunning = errors.New("portal 正在运行，请先退出 Portal 后再执行 CLI 写操作")
)

// localLockGates 保存每个绝对数据目录的进程内令牌。
// 仅依赖 flock/LockFileEx 在同进程不同句柄上的行为会有平台差异，因此先过本地令牌。
var localLockGates sync.Map // map[string]chan struct{}

// DataLock 表示一次已获得的数据目录排他锁。
type DataLock struct {
	path       string        // 锁文件路径，仅用于错误信息
	dirKey     string        // 规范化后的数据目录，用于释放进程内令牌
	file       *os.File      // OS 锁载体
	gate       chan struct{} // 进程内令牌通道
	once       sync.Once     // 保证重复释放只执行一次
	releaseErr error         // 首次释放时的错误
}

// TryDataLock 非阻塞获取 dir 的排他锁。
//
// 参数：
//   - dir：已存在的数据目录。
//
// 返回：
//   - 成功获得的锁，调用方必须 Release；
//   - 锁被占用时返回 ErrDataLocked；目录或权限错误直接返回。
func TryDataLock(dir string) (*DataLock, error) {
	return acquireDataLock(context.Background(), dir, 0, true)
}

// TryDataLockForCLI 以 App 冲突立即失败的策略获取 CLI 写锁。
//
// 参数：
//   - ctx：取消等待；
//   - dir：数据目录；
//   - timeout：等待另一个 CLI 释放的最长时间。
//
// 返回：锁；若 App 正在运行返回 ErrAppRunning，其他 CLI 超时返回 ErrLockTimeout。
func TryDataLockForCLI(ctx context.Context, dir string, timeout time.Duration) (*DataLock, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if appIsRunning(dir) {
		return nil, fmt.Errorf("%w：%s", ErrAppRunning, dir)
	}
	return acquireDataLock(ctx, dir, timeout, false)
}

// AcquireDataLock 在 timeout 内等待并获取 dir 的排他锁。
//
// 参数：
//   - ctx：取消等待；取消时不持有任何锁；
//   - dir：已存在的数据目录；
//   - timeout：最长等待时间；0 表示只尝试一次，负数返回参数错误。
//
// 返回：成功获得的锁；超时返回 ErrLockTimeout，ctx 取消返回 ctx.Err。
func AcquireDataLock(ctx context.Context, dir string, timeout time.Duration) (*DataLock, error) {
	if timeout < 0 {
		return nil, fmt.Errorf("数据锁等待时间不能为负数：%s", timeout)
	}
	return acquireDataLock(ctx, dir, timeout, false)
}

// acquireDataLock 是本地令牌与 OS 文件锁的统一获取流程。
//
// 参数：
//   - ctx：等待取消信号；
//   - dir：数据目录；
//   - timeout：总等待时限；
//   - immediate：为 true 时只尝试一次，并把占用映射为 ErrDataLocked。
func acquireDataLock(ctx context.Context, dir string, timeout time.Duration, immediate bool) (*DataLock, error) {
	// 已取消的调用应始终报告 ctx.Err；否则 timeout=0 的快速路径可能先返回锁超时，
	// 导致 CLI 把 SIGTERM 误报为普通数据错误。
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	key, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("解析数据目录失败：%w", err)
	}
	gate := localGate(key)
	deadline := time.Now().Add(timeout)
	if err := waitLocalGate(ctx, gate, deadline, timeout, immediate); err != nil {
		return nil, err
	}

	path := filepath.Join(key, dataLockFileName)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		releaseLocalGate(key, gate)
		return nil, fmt.Errorf("打开数据锁失败 %s：%w", path, err)
	}

	for {
		locked, lockErr := tryLockFile(file)
		if lockErr != nil {
			_ = file.Close()
			releaseLocalGate(key, gate)
			return nil, fmt.Errorf("获取数据锁失败 %s：%w", path, lockErr)
		}
		if locked {
			return &DataLock{path: path, dirKey: key, file: file, gate: gate}, nil
		}
		if err := ctx.Err(); err != nil {
			_ = file.Close()
			releaseLocalGate(key, gate)
			return nil, err
		}
		if appIsRunning(key) {
			_ = file.Close()
			releaseLocalGate(key, gate)
			return nil, fmt.Errorf("%w：%s", ErrAppRunning, key)
		}
		if immediate || timeout == 0 || !time.Now().Before(deadline) {
			_ = file.Close()
			releaseLocalGate(key, gate)
			if immediate {
				return nil, fmt.Errorf("%w：%s", ErrDataLocked, key)
			}
			return nil, fmt.Errorf("%w：%s", ErrLockTimeout, key)
		}
		if err := waitRetry(ctx, deadline); err != nil {
			_ = file.Close()
			releaseLocalGate(key, gate)
			return nil, err
		}
	}
}

// Release 释放 OS 锁、关闭文件并唤醒同进程等待者；重复调用是安全的。
//
// 返回：首次解锁或关闭文件的错误；重复调用返回首次错误。
func (l *DataLock) Release() error {
	if l == nil {
		return nil
	}
	l.once.Do(func() {
		var errs []error
		if err := unlockFile(l.file); err != nil {
			errs = append(errs, err)
		}
		if err := l.file.Close(); err != nil {
			errs = append(errs, err)
		}
		releaseLocalGate(l.dirKey, l.gate)
		l.releaseErr = errors.Join(errs...)
	})
	return l.releaseErr
}

// localGate 返回指定目录的进程内令牌通道。
//
// 参数：
//   - key：规范化后的绝对数据目录。
//
// 返回：容量为 1 的通道；初始含一个令牌，接收表示加锁，发送表示释放。
func localGate(key string) chan struct{} {
	value, _ := localLockGates.LoadOrStore(key, func() chan struct{} {
		gate := make(chan struct{}, 1)
		gate <- struct{}{}
		return gate
	}())
	return value.(chan struct{})
}

// waitLocalGate 等待同进程令牌，并遵守同一个 deadline / 取消信号。
func waitLocalGate(ctx context.Context, gate chan struct{}, deadline time.Time,
	timeout time.Duration, immediate bool) error {

	if immediate || timeout == 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		select {
		case <-gate:
			return nil
		default:
			if immediate {
				return fmt.Errorf("%w（进程内）", ErrDataLocked)
			}
			return ErrLockTimeout
		}
	}
	timer := time.NewTimer(time.Until(deadline))
	defer timer.Stop()
	select {
	case <-gate:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		if err := ctx.Err(); err != nil {
			return err
		}
		return ErrLockTimeout
	}
}

// releaseLocalGate 把令牌放回通道；重复释放由 DataLock.once 阻止。
func releaseLocalGate(key string, gate chan struct{}) {
	_ = key // key 保留用于日志扩展；通道本身已足够定位等待者。
	gate <- struct{}{}
}

// waitRetry 在两次非阻塞 OS 加锁尝试之间等待，并在 deadline 或 ctx 取消时结束。
func waitRetry(ctx context.Context, deadline time.Time) error {
	wait := lockRetryInterval
	if remaining := time.Until(deadline); remaining < wait {
		wait = remaining
	}
	if wait <= 0 {
		return ErrLockTimeout
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// LoadForApp 获取 App 生命周期排他锁后加载数据。
//
// 与 Load 的区别：锁在加载前获得，并保存在 Store 中，直到 ReleaseLock。
// 锁被运行中的 App 或 CLI 持有时立即返回 ErrDataLocked；加载失败会释放锁。
//
// 参数：
//   - dir：Portal 数据目录。
//
// 返回：持锁的 Store；目录创建、加锁或读取失败时返回错误。
func LoadForApp(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("创建数据目录失败：%w", err)
	}
	appLock, err := acquireAppLock(dir)
	if err != nil {
		return nil, err
	}
	lock, err := TryDataLock(dir)
	if err != nil {
		_ = appLock.Release()
		return nil, err
	}
	store, err := Load(dir)
	if err != nil {
		_ = lock.Release()
		_ = appLock.Release()
		return nil, err
	}
	store.dataLock = lock
	store.appLock = appLock
	return store, nil
}

// ReleaseLock 释放 Store 持有的 App 数据锁；普通 Load / LoadReadOnly 没有锁，调用为空操作。
//
// 返回：底层解锁或文件关闭错误；重复调用安全。
func (s *Store) ReleaseLock() error {
	if s == nil {
		return nil
	}
	dataErr := s.dataLock.Release()
	appErr := s.appLock.Release()
	return errors.Join(dataErr, appErr)
}
