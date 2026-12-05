// 文件：applock.go
// 功能：独立的 App 存活锁。CLI 用它区分“桌面 App 长期运行”与“另一个 CLI 短暂写锁”，
//       不读取被 OS 锁定的文件内容，因此在 Unix 与 Windows 上行为一致。
// 作者：Portal
// 日期：2026-12-05

package storage

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const appLockFileName = "portal.app.lock"

// AppLock 表示桌面 App 生命周期内持有的存活锁。
type AppLock struct {
	file *os.File // OS 锁载体
}

// acquireAppLock 非阻塞获取 App 存活锁。
//
// 参数：
//   - dir：数据目录。
//
// 返回：锁；已有 App 运行时返回 ErrDataLocked，其他 I/O 错误原样包装。
func acquireAppLock(dir string) (*AppLock, error) {
	path := filepath.Join(dir, appLockFileName)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("打开 App 锁失败：%w", err)
	}
	locked, err := tryLockFile(file)
	if err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("获取 App 锁失败：%w", err)
	}
	if !locked {
		_ = file.Close()
		return nil, fmt.Errorf("%w：%s", ErrDataLocked, path)
	}
	return &AppLock{file: file}, nil
}

// Release 释放 App 存活锁；重复调用安全。
//
// 返回：解锁或关闭文件错误；空接收者返回 nil。
func (l *AppLock) Release() error {
	if l == nil || l.file == nil {
		return nil
	}
	var errs []error
	errs = append(errs, unlockFile(l.file), l.file.Close())
	l.file = nil
	return errors.Join(errs...)
}

// appIsRunning 非阻塞探测 App 存活锁。
//
// 参数：
//   - dir：数据目录。
//
// 返回：App 锁被占用时为 true；锁文件不存在、可获取或发生其他错误时为 false。
// 其他 I/O 错误会在随后获取数据锁时再次暴露，这里不把探测误判为 App 运行。
func appIsRunning(dir string) bool {
	path := filepath.Join(dir, appLockFileName)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return false
	}
	locked, err := tryLockFile(file)
	if err != nil {
		_ = file.Close()
		return false
	}
	if locked {
		_ = unlockFile(file)
		_ = file.Close()
		return false
	}
	_ = file.Close()
	return true
}
