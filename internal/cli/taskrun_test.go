// 文件：taskrun_test.go
// 功能：验证 task run 的参数解析、退出码、JSON 通道、数据锁与真实进程执行。
// 作者：Portal
// 日期：2026-12-05

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/service"
	"cc.banmao.portal/portal/internal/storage"
)

// TestParseTaskRunFlags 验证位置参数、选项顺序和非法等待/超时参数。
func TestParseTaskRunFlags(t *testing.T) {
	project, task, timeout, err := parseTaskRunFlags([]string{"demo", "build", "--timeout", "30s", "--wait"})
	if err != nil || project != "demo" || task != "build" || timeout != 30*time.Second {
		t.Fatalf("解析错误：%q %q %s %v", project, task, timeout, err)
	}
	project, task, timeout, err = parseTaskRunFlags([]string{"--timeout=1m", "p1", "t1"})
	if err != nil || project != "p1" || task != "t1" || timeout != time.Minute {
		t.Fatalf("选项前置解析错误：%q %q %s %v", project, task, timeout, err)
	}
	for _, args := range [][]string{
		{"only-project"},
		{"p1", "t1", "extra"},
		{"p1", "t1", "--timeout", "bad"},
		{"p1", "t1", "--timeout=-1s"},
		{"p1", "t1", "--wait=false"},
	} {
		if _, _, _, err := parseTaskRunFlags(args); err == nil {
			t.Fatalf("参数 %v 应报错", args)
		}
	}
}

// TestTaskRunCLIJSONAndExitCodes 验证成功、失败和超时的 stdout/stderr 与退出码。
func TestTaskRunCLIJSONAndExitCodes(t *testing.T) {
	dir := writeTaskRunCLIFixture(t)
	original := runTaskFunc
	defer func() { runTaskFunc = original }()

	t.Run("成功", func(t *testing.T) {
		runTaskFunc = cliTaskFunc(0, "real-time-log")
		stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
		code := Run([]string{"--data-dir", dir, "task", "run", "p1", "build", "--json"}, stdout, stderr)
		if code != 0 {
			t.Fatalf("code=%d stderr=%s", code, stderr.String())
		}
		var result service.TaskRunResult
		if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
			t.Fatalf("stdout 必须是单个 JSON 对象：%v\n%s", err, stdout.String())
		}
		if result.Code != 0 || result.Attempts != 1 {
			t.Fatalf("结果错误：%+v", result)
		}
		if !strings.Contains(stderr.String(), "real-time-log") {
			t.Fatalf("实时日志应写 stderr：%s", stderr.String())
		}
	})

	t.Run("失败退出码", func(t *testing.T) {
		runTaskFunc = cliTaskFunc(7, "")
		stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
		code := Run([]string{"--data-dir", dir, "task", "run", "p1", "build"}, stdout, stderr)
		if code != 7 {
			t.Fatalf("应返回任务退出码 7，得到 %d；stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "退出码 7") {
			t.Fatalf("文本摘要错误：%s", stdout.String())
		}
	})
}

// TestTaskRunCLILockConflict 验证 App 持锁时不启动任务且返回 1。
func TestTaskRunCLILockConflict(t *testing.T) {
	dir := writeTaskRunCLIFixture(t)
	store, err := storage.LoadForApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.ReleaseLock()

	original := runTaskFunc
	called := false
	runTaskFunc = func(context.Context, *service.Core, service.TaskRunRequest, func(string)) (service.TaskRunResult, error) {
		called = true
		return service.TaskRunResult{}, nil
	}
	defer func() { runTaskFunc = original }()
	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
	code := Run([]string{"--data-dir", dir, "task", "run", "p1", "build"}, stdout, stderr)
	if code != 1 || !strings.Contains(stderr.String(), "请先退出 Portal") {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
	if called {
		t.Fatal("锁冲突时不应执行任务")
	}
}

// TestTaskRunCLILockWaitCancellation 验证等锁期间取消返回 130 且不启动任务。
func TestTaskRunCLILockWaitCancellation(t *testing.T) {
	dir := writeTaskRunCLIFixture(t)
	lock, err := storage.TryDataLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Release()

	original := runTaskFunc
	called := false
	runTaskFunc = func(context.Context, *service.Core, service.TaskRunRequest, func(string)) (service.TaskRunResult, error) {
		called = true
		return service.TaskRunResult{}, nil
	}
	defer func() { runTaskFunc = original }()

	for _, lockTimeout := range []string{"0", "60s"} {
		called = false
		ctx, cancel := context.WithCancel(context.Background())
		if lockTimeout == "0" {
			cancel()
		} else {
			go func() { time.Sleep(30 * time.Millisecond); cancel() }()
		}
		stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
		code := RunContext(ctx, []string{"--data-dir", dir, "--lock-timeout", lockTimeout, "task", "run", "p1", "build"}, stdout, stderr)
		cancel()
		if code != 130 || called {
			t.Fatalf("timeout=%s 等锁取消应返回 130 且不执行任务：code=%d called=%v stderr=%s", lockTimeout, code, called, stderr.String())
		}
		if stdout.Len() != 0 {
			t.Fatalf("任务未启动时不应输出结果：%s", stdout.String())
		}
	}
}

// TestTaskRunCLILockWaitDeadlineAndTimeout 区分调用方 deadline（1）与锁等待超时（1）。
func TestTaskRunCLILockWaitDeadlineAndTimeout(t *testing.T) {
	dir := writeTaskRunCLIFixture(t)
	lock, err := storage.TryDataLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Release()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	code := RunContext(ctx, []string{"--data-dir", dir, "--lock-timeout", "60s", "task", "run", "p1", "build"}, &bytes.Buffer{}, &bytes.Buffer{})
	if code != 1 {
		t.Fatalf("调用方 deadline 且无任务结果时应返回 1，得到 %d", code)
	}
	code = Run([]string{"--data-dir", dir, "--lock-timeout=20ms", "task", "run", "p1", "build"}, &bytes.Buffer{}, &bytes.Buffer{})
	if code != 1 {
		t.Fatalf("普通锁等待超时应返回 1，得到 %d", code)
	}
}

// TestTaskRunCLIRealProcess 用真实 shell 验证 stdout JSON 与失败退出码，不依赖外部程序。
func TestTaskRunCLIRealProcess(t *testing.T) {
	if os.PathSeparator == '\\' {
		t.Skip("测试脚本使用 /bin/sh，Windows 由交叉编译覆盖")
	}
	dir := t.TempDir()
	store, err := storage.LoadReadOnly(dir)
	if err != nil {
		t.Fatal(err)
	}
	project, err := store.Add(dir, "demo")
	if err != nil {
		t.Fatal(err)
	}
	store.Update(project.ID, func(project *domain.Project) {
		project.ID = "p1"
		project.Tasks = []domain.Task{{ID: "ok", Name: "ok", Command: "printf 'portal-cli-line\\n'"}}
	})
	if err := store.Save(); err != nil {
		t.Fatal(err)
	}
	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
	code := RunContext(context.Background(), []string{"--data-dir", dir, "--json", "task", "run", "p1", "ok"}, stdout, stderr)
	if code != 0 {
		t.Fatalf("真实任务失败 code=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "portal-cli-line") {
		t.Fatalf("真实输出未进入 stderr：%s", stderr.String())
	}
	var result map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatalf("stdout 不是纯 JSON：%v\n%s", err, stdout.String())
	}
}

// TestMapWriteExitCode 验证错误、取消、超时和越界退出码映射。
func TestMapWriteExitCode(t *testing.T) {
	if code := mapWriteExitCode(errors.New("locked"), service.TaskRunResult{}, false); code != 1 {
		t.Fatalf("运行错误应返回 1，得到 %d", code)
	}
	if code := mapWriteExitCode(nil, service.TaskRunResult{Code: 0}, true); code != 0 {
		t.Fatal("成功应返回 0")
	}
	if code := mapWriteExitCode(nil, service.TaskRunResult{Code: 124, TimedOut: true}, true); code != 124 {
		t.Fatal("超时应返回 124")
	}
	if code := mapWriteExitCode(nil, service.TaskRunResult{Code: 130, Canceled: true}, true); code != 130 {
		t.Fatal("取消应返回 130")
	}
	if code := mapWriteExitCode(nil, service.TaskRunResult{Code: 999}, true); code != 1 {
		t.Fatal("越界退出码应映射为 1")
	}
}

// cliTaskFunc 返回一个不启动进程的任务执行替代函数。
// StartedAt 非零用于告诉 CLI 已经产生任务结果，从而保留任务退出码。
//
// 参数：
//   - code：模拟任务退出码；
//   - output：需要写入实时日志通道的一行，空表示不输出。
//
// 返回：可替换 runTaskFunc 的函数。
func cliTaskFunc(code int, output string) func(context.Context, *service.Core,
	service.TaskRunRequest, func(string)) (service.TaskRunResult, error) {
	return func(_ context.Context, _ *service.Core, _ service.TaskRunRequest,
		onLine func(string)) (service.TaskRunResult, error) {
		if output != "" {
			onLine(output)
		}
		return service.TaskRunResult{Code: code, Status: "exited", Attempts: 1,
			StartedAt: time.Now(), EndedAt: time.Now()}, nil
	}
}

// writeTaskRunCLIFixture 创建包含一个任务的临时数据目录。
func writeTaskRunCLIFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	store, err := storage.LoadReadOnly(dir)
	if err != nil {
		t.Fatal(err)
	}
	project, err := store.Add(dir, "demo")
	if err != nil {
		t.Fatal(err)
	}
	store.Update(project.ID, func(project *domain.Project) {
		project.ID = "p1"
		project.Path = dir
		project.Tasks = []domain.Task{{ID: "task-1", Name: "build", Command: "echo ok"}}
	})
	if err := store.Save(); err != nil {
		t.Fatal(err)
	}
	return dir
}

// TestTaskRunCLIDoesNotRewriteMainJSON 验证任务结束只写 history，主数据文件内容保持不变。
func TestTaskRunCLIDoesNotRewriteMainJSON(t *testing.T) {
	dir := writeTaskRunCLIFixture(t)
	path := filepath.Join(dir, "portal.json")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	original := runTaskFunc
	runTaskFunc = cliTaskFunc(0, "")
	defer func() { runTaskFunc = original }()
	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
	if code := Run([]string{"--data-dir", dir, "task", "run", "p1", "build"}, stdout, stderr); code != 0 {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("task run 不应重写 portal.json")
	}
}
