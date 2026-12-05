// 文件：write.go
// 功能：portalctl 写操作的公共参数与锁内加载流程。
//       写命令在 OS 数据锁内重新读取最新数据，禁止与运行中的 App 并发修改。
// 作者：Portal
// 日期：2026-12-05

package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"cc.banmao.portal/portal/internal/service"
	"cc.banmao.portal/portal/internal/storage"
)

// defaultLockTimeout 是等待另一个 CLI 短暂写锁的默认时长。
const defaultLockTimeout = 10 * time.Second

// withLockedCore 在数据锁内重新加载最新 Store 并执行 fn。
//
// 参数：
//   - ctx：取消锁等待；
//   - dir：已验证的数据目录；
//   - timeout：等待其他 CLI 的最长时间；
//   - fn：锁内执行的用例；返回的 error 会原样传给调用方。
//
// 返回：fn 的错误，或加锁/加载/释放错误。App 运行时返回 storage.ErrAppRunning。
func withLockedCore(ctx context.Context, dir string, timeout time.Duration,
	fn func(*service.Core) error) (returnErr error) {

	lock, err := storage.TryDataLockForCLI(ctx, dir, timeout)
	if err != nil {
		return err
	}
	defer func() {
		if err := lock.Release(); err != nil {
			returnErr = errors.Join(returnErr, fmt.Errorf("释放数据锁失败：%w", err))
		}
	}()

	store, err := storage.Load(dir)
	if err != nil {
		return err
	}
	return fn(service.New(store))
}

// runTaskFunc 执行一次任务；测试可替换它注入同步结果，生产使用 service 的系统 Runner。
var runTaskFunc = func(ctx context.Context, core *service.Core, request service.TaskRunRequest,
	onLine func(string)) (service.TaskRunResult, error) {
	return core.RunLocalTask(ctx, request, onLine)
}

// executeTaskRun 在写锁内执行任务，并把实时输出写到 stderr。
//
// 参数：
//   - ctx：取消任务；
//   - options：命令参数；
//   - stdout：最终结果输出；
//   - stderr：实时日志与错误输出。
//
// 返回：任务结果、是否已产生结果、执行/输出错误。
func executeTaskRun(ctx context.Context, options commandOptions, stdout, stderr io.Writer) (service.TaskRunResult, bool, error) {
	dir, err := resolveDataDir(options.globals.dataDir)
	if err != nil {
		return service.TaskRunResult{}, false, err
	}
	var result service.TaskRunResult
	ran := false
	err = withLockedCore(ctx, dir, options.globals.lockTimeout, func(core *service.Core) error {
		var runErr error
		result, runErr = runTaskFunc(ctx, core, service.TaskRunRequest{
			ProjectRef: options.projectArg,
			TaskRef:    options.taskArg,
			Timeout:    options.timeout,
		}, func(line string) {
			_, _ = fmt.Fprintln(stderr, line)
		})
		ran = !result.StartedAt.IsZero()
		if runErr != nil {
			return runErr
		}
		return printTaskResult(stdout, options.globals.json, result)
	})
	if isAppRunningError(err) {
		err = fmt.Errorf("%w（数据目录：%s）", err, dir)
	}
	return result, ran, err
}

// mapWriteExitCode 把执行错误和任务结果映射为进程退出码。
//
// 参数：
//   - err：命令执行错误；
//   - result：任务结果，可能为零值；
//   - ran：是否已经产生任务结果。
//
// 返回：0 成功；1 数据/锁/保存错误；124 超时；130 取消；其余为任务退出码。
func mapWriteExitCode(err error, result service.TaskRunResult, ran bool) int {
	if err != nil {
		return exitFailure
	}
	if !ran {
		return exitOK
	}
	if result.TimedOut {
		return service.TaskCodeTimeout
	}
	if result.Canceled {
		return service.TaskCodeCanceled
	}
	if result.Code == 0 {
		return exitOK
	}
	if result.Code > 0 && result.Code <= 255 {
		return result.Code
	}
	return exitFailure
}

// printTaskResult 输出任务最终摘要或单个 JSON 对象。
//
// 参数：
//   - stdout：结果输出；
//   - asJSON：是否输出 JSON；
//   - result：任务结果。
//
// 返回：写入错误。
func printTaskResult(stdout io.Writer, asJSON bool, result service.TaskRunResult) error {
	if asJSON {
		encoder := newJSONEncoder(stdout)
		if err := encoder.Encode(result); err != nil {
			return fmt.Errorf("写入 JSON 结果失败：%w", err)
		}
		return nil
	}
	_, err := fmt.Fprintf(stdout, "任务 %s/%s %s，退出码 %d，尝试 %d 次，耗时 %s\n",
		result.ProjectName, result.TaskName, result.Status, result.Code, result.Attempts,
		result.EndedAt.Sub(result.StartedAt).Round(time.Millisecond))
	return err
}

// isAppRunningError 判断错误链是否包含 App 运行锁冲突。
//
// 参数：
//   - err：待检查错误。
//
// 返回：包含 storage.ErrAppRunning 时为 true。
func isAppRunningError(err error) bool { return errors.Is(err, storage.ErrAppRunning) }
