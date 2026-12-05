// 文件：lock_windows.go
// 功能：Windows 的 LockFileEx 排他锁实现；进程退出或句柄关闭后由系统释放。
// 作者：Portal
// 日期：2026-12-05

//go:build windows

package storage

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

// lockLength 是锁覆盖的字节范围；Portal 只使用第一个字节作为互斥标记。
const lockLength = 1

// tryLockFile 以立即返回方式尝试 LockFileEx 排他锁。
//
// 参数：
//   - file：已打开的锁文件。
//
// 返回：是否获得锁，以及除“锁已被占用”外的系统错误。
func tryLockFile(file *os.File) (locked bool, err error) {
	var overlapped windows.Overlapped
	flags := uint32(windows.LOCKFILE_EXCLUSIVE_LOCK | windows.LOCKFILE_FAIL_IMMEDIATELY)
	err = windows.LockFileEx(windows.Handle(file.Fd()), flags, 0, lockLength, 0, &overlapped)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) || errors.Is(err, windows.ERROR_IO_PENDING) {
		return false, nil
	}
	return false, err
}

// unlockFile 释放锁文件第一字节；必须复用加锁时的 OVERLAPPED 偏移语义。
//
// 参数：
//   - file：当前持有者的锁文件。
//
// 返回：UnlockFileEx 的系统错误。
func unlockFile(file *os.File) error {
	var overlapped windows.Overlapped
	return windows.UnlockFileEx(windows.Handle(file.Fd()), 0, lockLength, 0, &overlapped)
}
