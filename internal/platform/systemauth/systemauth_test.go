// 文件：systemauth_test.go
// 功能：验证电脑密码校验的公共规则与平台实现（用注入命令替换真实 dscl）。
// 作者：Portal
// 日期：2026-12-31

package systemauth

import (
	"context"
	"errors"
	"os"
	"runtime"
	"testing"
)

// TestNormalizePassword 验证空密码与 NUL 密码被拒绝，正常密码放行。
func TestNormalizePassword(t *testing.T) {
	if err := normalizePassword(""); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("空密码应返回 ErrWrongPassword，得到 %v", err)
	}
	if err := normalizePassword("a\x00b"); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("含 NUL 应返回 ErrWrongPassword，得到 %v", err)
	}
	if err := normalizePassword("secret"); err != nil {
		t.Fatalf("普通密码应通过，得到 %v", err)
	}
}

// TestDarwinVerifier 验证 macOS 实现的退出码映射与空密码短路。
func TestDarwinVerifier(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("仅 macOS 实现可注入命令")
	}
	var calls int
	var gotArgs []string
	v := &darwinVerifier{
		username: func() string { return "tester" },
		run: func(_ context.Context, name string, args ...string) (int, error) {
			calls++
			gotArgs = append([]string{name}, args...)
			switch args[len(args)-1] {
			case "right":
				return 0, nil
			case "wrong":
				return dsclAuthFailedExit, nil
			default:
				return -1, errors.New("boom")
			}
		},
	}
	if err := v.Verify("right"); err != nil {
		t.Fatalf("正确密码应通过，得到 %v", err)
	}
	if gotArgs[0] != dsclPath || gotArgs[2] != "-authonly" || gotArgs[3] != "tester" {
		t.Fatalf("命令参数不符：%q", gotArgs)
	}
	if err := v.Verify("wrong"); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("错误密码应返回 ErrWrongPassword，得到 %v", err)
	}
	if err := v.Verify("other"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("命令异常应返回 ErrUnavailable，得到 %v", err)
	}
	before := calls
	if err := v.Verify(""); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("空密码应拒绝，得到 %v", err)
	}
	if calls != before {
		t.Fatalf("空密码不应调用系统命令")
	}
	if !v.Available() {
		if _, err := os.Stat(dsclPath); err == nil {
			t.Fatalf("dscl 存在时 Available 应为 true")
		}
	}
}

// TestDarwinVerifyUnavailableWithoutUser 验证取不到账户名时归为不可用。
func TestDarwinVerifyUnavailableWithoutUser(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("仅 macOS 实现")
	}
	v := &darwinVerifier{username: func() string { return "" }, run: func(context.Context, string, ...string) (int, error) {
		t.Fatalf("无账户名时不应执行命令")
		return 0, nil
	}}
	if err := v.Verify("secret"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("无账户名应返回 ErrUnavailable，得到 %v", err)
	}
	if v.Available() {
		t.Fatalf("无账户名时 Available 应为 false")
	}
}

// TestNewVerifier 验证工厂返回的校验器行为与平台一致。
func TestNewVerifier(t *testing.T) {
	v := NewVerifier()
	if v == nil {
		t.Fatal("NewVerifier 不应返回 nil")
	}
	if runtime.GOOS != "darwin" {
		if v.Available() {
			t.Fatalf("非 macOS 平台不应可用")
		}
		if err := v.Verify("secret"); !errors.Is(err, ErrUnsupported) {
			t.Fatalf("非 macOS 平台应返回 ErrUnsupported，得到 %v", err)
		}
	}
}
