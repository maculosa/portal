//go:build darwin

// 文件：systemauth_darwin.go
// 功能：macOS 的电脑密码校验实现，调用 dscl 本地目录服务的 -authonly 认证。
// 作者：Portal
// 日期：2026-12-31

package systemauth

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"os/user"
	"time"
)

const (
	// dsclPath 是 macOS 本地账户认证常用命令路径。
	dsclPath = "/usr/bin/dscl"
	// verifyTimeout 是单次认证的命令超时：避免异常时界面长时间卡住。
	verifyTimeout = 8 * time.Second
	// dsclAuthFailedExit 是 dscl -authonly 密码错误时的退出码。
	dsclAuthFailedExit = 10
)

// darwinVerifier 通过 dscl -authonly 校验密码；run 与 username 可在测试中注入。
type darwinVerifier struct {
	username func() string
	run      func(ctx context.Context, name string, args ...string) (int, error)
}

// newPlatformVerifier 返回 macOS 的校验器。
func newPlatformVerifier() Verifier {
	return &darwinVerifier{username: currentUsername, run: runExitCode}
}

// Verify 以 dscl . -authonly <user> <password> 校验本机账户密码。
// dscl 退出码 0 表示通过；退出码 10（eDSAuthFailed）归为 ErrWrongPassword；
// 其他错误归为 ErrUnavailable，均不泄露系统输出与密码。
func (v *darwinVerifier) Verify(password string) error {
	if err := normalizePassword(password); err != nil {
		return err
	}
	if v.username() == "" {
		return ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(context.Background(), verifyTimeout)
	defer cancel()
	code, err := v.run(ctx, dsclPath, ".", "-authonly", v.username(), password)
	switch {
	case err == nil && code == 0:
		return nil
	case err == nil && code == dsclAuthFailedExit:
		return ErrWrongPassword
	case errors.Is(err, context.DeadlineExceeded):
		return ErrUnavailable
	default:
		return ErrUnavailable
	}
}

// Available 报告 macOS 上 dscl 是否可用。
func (v *darwinVerifier) Available() bool {
	if v.username() == "" {
		return false
	}
	_, err := os.Stat(dsclPath)
	return err == nil
}

// runExitCode 执行命令并返回退出码；命令正常结束时 err 为 nil。
// 非零退出的命令错误不视为执行错误：退出码从 ExitError 提取。
func runExitCode(ctx context.Context, name string, args ...string) (int, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = nil
	cmd.Stdout = nil
	cmd.Stderr = nil
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return exitErr.ExitCode(), nil
		}
		return -1, err
	}
	return 0, nil
}

// currentUsername 返回当前登录账户名；取不到时退回环境变量 USER。
func currentUsername() string {
	if u, err := user.Current(); err == nil && u.Username != "" {
		return u.Username
	}
	return os.Getenv("USER")
}
