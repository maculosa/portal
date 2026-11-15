//go:build windows

// 文件：secret_windows_test.go
// 功能：Windows DPAPI 凭据存储的单元测试（往返读写、删除幂等与文件名脱敏）。
// 作者：Portal
// 日期：2026-11-15

package keychain

import (
	"errors"
	"strings"
	"testing"
)

// TestWindowsSecretsRoundTrip 验证写入、读取、判断存在与删除的完整链路。
func TestWindowsSecretsRoundTrip(t *testing.T) {
	k := &keychain{dir: t.TempDir()}
	if !k.Available() {
		t.Fatal("临时目录可用时应报告可用")
	}

	const ref = "server:one"
	const password = "p@ss-中文-123"

	if err := k.Set(ref, password); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if !k.Has(ref) {
		t.Fatal("写入后 Has 应为 true")
	}
	got, err := k.Get(ref)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got != password {
		t.Fatalf("Get = %q，期望 %q", got, password)
	}

	if err := k.Delete(ref); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if k.Has(ref) {
		t.Fatal("删除后 Has 应为 false")
	}
	if _, err := k.Get(ref); !errors.Is(err, ErrNoSecret) {
		t.Fatalf("删除后 Get 应返回 ErrNoSecret，实际 %v", err)
	}
	if err := k.Delete(ref); err != nil {
		t.Fatalf("重复删除应幂等，实际 %v", err)
	}
}

// TestWindowsSecretsPathHidesRef 验证凭据文件名不含引用名原文。
func TestWindowsSecretsPathHidesRef(t *testing.T) {
	k := &keychain{dir: t.TempDir()}
	path := k.path("server:secret-name")
	if strings.Contains(path, "secret-name") {
		t.Errorf("文件名不应包含引用名原文：%s", path)
	}
	if !strings.HasSuffix(path, secretFileExt) {
		t.Errorf("文件名应以 %s 结尾：%s", secretFileExt, path)
	}
}
