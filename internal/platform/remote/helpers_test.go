//go:build unix

// 文件：helpers_test.go
// 功能：platform 包测试共用的结果收集结构（remote / sync 用例使用）。
// 作者：Portal
// 日期：2026-11-10

package remote

import (
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// taskResult 是一次运行收集到的输出与退出结果。
type taskResult struct {
	lines   []string
	code    int
	stopped bool
}

// waitForPid 轮询文件内容，等待其中出现一个正整数进程号并返回它。
//
// 参数：
//   - t：测试对象，超时直接失败；
//   - path：写入进程号的文件路径；
//   - timeout：最长等待时间。
//
// 返回：读到的进程号。
func waitForPid(t *testing.T, path string, timeout time.Duration) int {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if data, err := os.ReadFile(path); err == nil {
			if pid, err := strconv.Atoi(strings.TrimSpace(string(data))); err == nil && pid > 0 {
				return pid
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("未等到 %s 中的进程号", path)
	return 0
}

// waitProcessExit 轮询等待进程退出。
//
// 参数：
//   - pid：进程号；
//   - timeout：最长等待时间。
//
// 返回：超时仍未退出时返回 syscall.ESRCH。
func waitProcessExit(pid int, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if !processAlive(pid) {
			return nil
		}
		time.Sleep(20 * time.Millisecond)
	}
	return syscall.ESRCH
}

// processAlive 报告进程是否仍以非僵尸状态存在。
//
// 参数：
//   - pid：进程号。
//
// 返回：仍在运行时为 true。
func processAlive(pid int) bool {
	if err := syscall.Kill(pid, 0); err != nil {
		return false // ESRCH：已消失
	}
	// 还留着僵尸进程时视作已结束（父进程已死，等待系统回收）。
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return true
	}
	return !strings.Contains(string(data), ") Z ")
}
