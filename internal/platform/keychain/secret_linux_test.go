//go:build linux

// 文件：secret_linux_test.go
// 功能：验证 secret-tool 实现的命令参数、标准输入与错误映射。
// 作者：Portal
// 日期：2026-11-15

package keychain

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// writeFakeSecretTool 在临时目录写入可执行的假 secret-tool 脚本，返回其路径。
func writeFakeSecretTool(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "secret-tool")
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

// TestSecretToolSetArgv 验证写入命令的 argv，以及密码经标准输入传入。
func TestSecretToolSetArgv(t *testing.T) {
	dir := t.TempDir()
	argsFile := filepath.Join(dir, "args")
	stdinFile := filepath.Join(dir, "stdin")
	fake := writeFakeSecretTool(t, fmt.Sprintf(
		"printf '%%s\\n' \"$@\" > %q\ncat > %q\n", argsFile, stdinFile))
	k := &keychain{bin: fake}

	if !k.Available() {
		t.Fatal("注入了 secret-tool 时应可用")
	}
	if err := k.Set("server:abc:ssh", "s3 cret"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	want := []string{"store", "--label=Portal", "service", "portal", "account", "server:abc:ssh"}
	if got := readLines(t, argsFile); !slices.Equal(got, want) {
		t.Errorf("argv 为 %q，期望 %q", got, want)
	}
	if got := strings.TrimRight(readFile(t, stdinFile), "\n"); got != "s3 cret" {
		t.Errorf("标准输入为 %q，期望密码", got)
	}
}

// TestSecretToolGet 验证读取命令的参数与结果（去掉末尾换行）。
func TestSecretToolGet(t *testing.T) {
	argsFile := filepath.Join(t.TempDir(), "args")
	fake := writeFakeSecretTool(t, fmt.Sprintf("printf '%%s\\n' \"$@\" > %q\nprintf 'hunter2\\n'\n", argsFile))
	k := &keychain{bin: fake}

	got, err := k.Get("server:abc:ssh")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got != "hunter2" {
		t.Errorf("密码为 %q，期望 hunter2", got)
	}
	want := []string{"lookup", "service", "portal", "account", "server:abc:ssh"}
	if got := readLines(t, argsFile); !slices.Equal(got, want) {
		t.Errorf("argv 为 %q，期望 %q", got, want)
	}
}

// TestSecretToolGetNotFound 验证退出码 1 映射为 ErrNoSecret。
func TestSecretToolGetNotFound(t *testing.T) {
	k := &keychain{bin: writeFakeSecretTool(t, "exit 1\n")}
	if _, err := k.Get("nope"); !errors.Is(err, ErrNoSecret) {
		t.Fatalf("应返回 ErrNoSecret，得到 %v", err)
	}
}

// TestSecretToolHas 验证存在性判断。
func TestSecretToolHas(t *testing.T) {
	k := &keychain{bin: writeFakeSecretTool(t, "printf 'pwd\\n'\n")}
	if !k.Has("ref") {
		t.Error("有密码时 Has 应返回 true")
	}

	missing := &keychain{bin: writeFakeSecretTool(t, "exit 1\n")}
	if missing.Has("ref") {
		t.Error("无密码时 Has 应返回 false")
	}
}

// TestSecretToolDeleteArgv 验证删除命令的参数。
func TestSecretToolDeleteArgv(t *testing.T) {
	argsFile := filepath.Join(t.TempDir(), "args")
	fake := writeFakeSecretTool(t, fmt.Sprintf("printf '%%s\\n' \"$@\" > %q\n", argsFile))
	k := &keychain{bin: fake}

	if err := k.Delete("server:abc:panel:p1"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	want := []string{"clear", "service", "portal", "account", "server:abc:panel:p1"}
	if got := readLines(t, argsFile); !slices.Equal(got, want) {
		t.Errorf("argv 为 %q，期望 %q", got, want)
	}
}

// TestSecretToolDeleteNotFoundIsOK 验证删除不存在的项是空操作（幂等）。
func TestSecretToolDeleteNotFoundIsOK(t *testing.T) {
	k := &keychain{bin: writeFakeSecretTool(t, "exit 1\n")}
	if err := k.Delete("nope"); err != nil {
		t.Errorf("删除不存在的项应返回 nil，得到 %v", err)
	}
}

// TestSecretToolErrorPropagates 验证其他错误连同 stderr 向上传递，且不误判为未找到。
func TestSecretToolErrorPropagates(t *testing.T) {
	fake := writeFakeSecretTool(t, "echo '钥匙环已锁定' 1>&2\nexit 2\n")
	k := &keychain{bin: fake}

	err := k.Set("ref", "pwd")
	if err == nil || !strings.Contains(err.Error(), "钥匙环已锁定") {
		t.Errorf("错误应含 stderr 内容，得到 %v", err)
	}
	if errors.Is(err, ErrNoSecret) {
		t.Error("退出码 2 不应映射为 ErrNoSecret")
	}
}

// readFile 读取文件内容（测试辅助）。
func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
