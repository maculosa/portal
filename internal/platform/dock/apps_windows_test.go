//go:build windows

// 文件：apps_windows_test.go
// 功能：Windows 外部应用打开命令构造的单元测试。
// 作者：Portal
// 日期：2026-11-15

package dock

import "testing"

// TestQuoteWindowsArg 验证命令行参数的引号与转义规则。
func TestQuoteWindowsArg(t *testing.T) {
	cases := []struct{ in, want string }{
		{"abc", "abc"},
		{"a b", `"a b"`},
		{"", `""`},
		{`a"b`, `"a\"b"`},
	}
	for _, tc := range cases {
		if got := quoteWindowsArg(tc.in); got != tc.want {
			t.Errorf("quoteWindowsArg(%q) = %q，期望 %q", tc.in, got, tc.want)
		}
	}
}

// TestNeedsCmdWrap 验证批处理入口需要经 cmd.exe 解释。
func TestNeedsCmdWrap(t *testing.T) {
	cases := []struct {
		path string
		want bool
	}{
		{`C:\tools\code.cmd`, true},
		{`C:\tools\build.BAT`, true},
		{`C:\tools\code.exe`, false},
		{`C:\tools\notepad`, false},
	}
	for _, tc := range cases {
		if got := needsCmdWrap(tc.path); got != tc.want {
			t.Errorf("needsCmdWrap(%q) = %v，期望 %v", tc.path, got, tc.want)
		}
	}
}

// TestPSSetLocation 验证 PowerShell 切目录命令对单引号的转义。
func TestPSSetLocation(t *testing.T) {
	got := psSetLocation(`C:\a b'c`)
	want := `Set-Location -LiteralPath 'C:\a b''c'`
	if got != want {
		t.Errorf("psSetLocation = %q，期望 %q", got, want)
	}
}
