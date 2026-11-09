//go:build darwin

package platform

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// writeFakeSecurity 在临时目录写入一个可执行的假 security 脚本，返回其路径。
func writeFakeSecurity(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "security")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// readLines 读取按行写出的文件内容。
func readLines(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimRight(string(data), "\n"), "\n")
}

// TestKeychainSetArgv 验证写入钥匙串的 argv（含 -U / -s / -a / -w）与密码透传。
func TestKeychainSetArgv(t *testing.T) {
	argsFile := filepath.Join(t.TempDir(), "args")
	fake := writeFakeSecurity(t, fmt.Sprintf("printf '%%s\\n' \"$@\" > %q\n", argsFile))
	k := &keychain{bin: fake}

	if !k.Available() {
		t.Fatal("macOS 上钥匙串应可用")
	}
	if err := k.Set("server:abc:ssh", "s3 cret"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	want := []string{"add-generic-password", "-U", "-s", "portal", "-a", "server:abc:ssh", "-w", "s3 cret"}
	if got := readLines(t, argsFile); !slices.Equal(got, want) {
		t.Errorf("argv 为 %q，期望 %q", got, want)
	}
}

// TestKeychainGet 验证读取命令的参数与结果（去掉 security 输出的末尾换行）。
func TestKeychainGet(t *testing.T) {
	argsFile := filepath.Join(t.TempDir(), "args")
	fake := writeFakeSecurity(t, fmt.Sprintf("printf '%%s\\n' \"$@\" > %q\nprintf 'hunter2\\n'\n", argsFile))
	k := &keychain{bin: fake}

	got, err := k.Get("server:abc:ssh")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got != "hunter2" {
		t.Errorf("密码为 %q，期望 hunter2", got)
	}
	want := []string{"find-generic-password", "-s", "portal", "-a", "server:abc:ssh", "-w"}
	if got := readLines(t, argsFile); !slices.Equal(got, want) {
		t.Errorf("argv 为 %q，期望 %q", got, want)
	}
}

// TestKeychainGetNotFound 验证退出码 44 映射为 ErrNoSecret。
func TestKeychainGetNotFound(t *testing.T) {
	fake := writeFakeSecurity(t,
		"echo 'security: SecKeychainSearchCopyNext: The specified item could not be found in the keychain.' 1>&2\nexit 44\n")
	k := &keychain{bin: fake}
	if _, err := k.Get("nope"); !errors.Is(err, ErrNoSecret) {
		t.Fatalf("应返回 ErrNoSecret，得到 %v", err)
	}
}

// TestKeychainDeleteArgv 验证删除命令的参数。
func TestKeychainDeleteArgv(t *testing.T) {
	argsFile := filepath.Join(t.TempDir(), "args")
	fake := writeFakeSecurity(t, fmt.Sprintf("printf '%%s\\n' \"$@\" > %q\n", argsFile))
	k := &keychain{bin: fake}

	if err := k.Delete("server:abc:panel:p1"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	want := []string{"delete-generic-password", "-s", "portal", "-a", "server:abc:panel:p1"}
	if got := readLines(t, argsFile); !slices.Equal(got, want) {
		t.Errorf("argv 为 %q，期望 %q", got, want)
	}
}

// TestKeychainDeleteNotFoundIsOK 验证删除不存在的项是空操作（幂等）。
func TestKeychainDeleteNotFoundIsOK(t *testing.T) {
	fake := writeFakeSecurity(t, "exit 44\n")
	k := &keychain{bin: fake}
	if err := k.Delete("nope"); err != nil {
		t.Errorf("删除不存在的项应返回 nil，得到 %v", err)
	}
}

// TestKeychainErrorPropagates 验证其他错误连同 stderr 向上传递，且不误判为未找到。
func TestKeychainErrorPropagates(t *testing.T) {
	fake := writeFakeSecurity(t, "echo '钥匙串已锁定' 1>&2\nexit 51\n")
	k := &keychain{bin: fake}

	err := k.Set("ref", "pwd")
	if err == nil || !strings.Contains(err.Error(), "钥匙串已锁定") {
		t.Errorf("错误应含 stderr 内容，得到 %v", err)
	}
	if errors.Is(err, ErrNoSecret) {
		t.Error("退出码 51 不应映射为 ErrNoSecret")
	}
}

// TestKeychainHasArgv 验证 Has 命令的参数（不带 -w，不读取密码值）。
func TestKeychainHasArgv(t *testing.T) {
	argsFile := filepath.Join(t.TempDir(), "args")
	fake := writeFakeSecurity(t, fmt.Sprintf("printf '%%s\\n' \"$@\" > %q\n", argsFile))
	k := &keychain{bin: fake}

	if !k.Has("server:abc:ssh") {
		t.Error("Has 应返回 true")
	}
	want := []string{"find-generic-password", "-s", "portal", "-a", "server:abc:ssh"}
	if got := readLines(t, argsFile); !slices.Equal(got, want) {
		t.Errorf("argv 为 %q，期望 %q", got, want)
	}
}

// TestKeychainHasNotFound 验证项不存在时 Has 返回 false。
func TestKeychainHasNotFound(t *testing.T) {
	fake := writeFakeSecurity(t,
		"echo 'security: SecKeychainSearchCopyNext: The specified item could not be found in the keychain.' 1>&2\nexit 44\n")
	k := &keychain{bin: fake}
	if k.Has("nope") {
		t.Error("项不存在时 Has 应返回 false")
	}
}
