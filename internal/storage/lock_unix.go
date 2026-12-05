// 文件：lock_unix.go
// 功能：darwin/linux 等 Unix 平台的非阻塞 flock 实现；进程退出由内核自动释放。
// 作者：Portal
// 日期：2026-12-05

//go:build unix

package storage

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

// tryLockFile 尝试对文件加排他锁，不阻塞调用协程。
//
// 参数：
//   - file：已以读写方式打开的锁文件。
//
// 返回：
//   - locked 为 true 表示加锁成功；
//   - locked 为 false 表示其他进程持有锁；
//   - err 表示除 EWOULDBLOCK/EAGAIN 外的系统错误。
func tryLockFile(file *os.File) (locked bool, err error) {
	err = unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, unix.EWOULDBLOCK) || errors.Is(err, unix.EAGAIN) {
		return false, nil
	}
	return false, err
}

// unlockFile 释放 flock；关闭文件也会释放，这里显式解锁便于及时唤醒等待者。
//
// 参数：
//   - file：当前持有者的锁文件。
//
// 返回：系统解锁错误；文件已关闭等重复操作错误由上层忽略。
func unlockFile(file *os.File) error {
	return unix.Flock(int(file.Fd()), unix.LOCK_UN)
}
