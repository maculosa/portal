//go:build windows

// 文件：apps_windows_test.go
// 功能：Windows 外部应用打开命令构造的单元测试。
// 作者：Portal
// 日期：2026-11-15

package dock

import (
	"encoding/base64"
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/platform/remote"
)

func decodePowerShell(t *testing.T, encoded string) string {
	t.Helper()
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(data)%2 != 0 {
		t.Fatalf("invalid encoded command %q: %v", encoded, err)
	}
	units := make([]uint16, len(data)/2)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(data[2*i:])
	}
	return string(utf16.Decode(units))
}

func TestSelectedWindowsTerminalProfiles(t *testing.T) {
	cases := []struct{ file, name, launcher string }{
		{"pwsh.exe", "PowerShell 7", "windows-pwsh"},
		{"PowerShell.EXE", "Windows PowerShell", "windows-powershell"},
		{"cmd.exe", "命令提示符", "windows-cmd"},
		{"wt.exe", "Windows Terminal", "windows-wt"},
	}
	for _, tc := range cases {
		t.Run(tc.file, func(t *testing.T) {
			bin := customExecutable(t, tc.file)
			app, err := AppFromPath(AppTerminal, bin)
			if err != nil || app.Name != tc.name || app.Path != bin || app.Launcher != tc.launcher {
				t.Fatalf("app = %#v, %v", app, err)
			}
			if _, err := ValidateCustomApp(AppEditor, app); err == nil {
				t.Error("terminal launcher accepted for editor")
			}
			bad := app
			bad.Launcher = "windows-unknown"
			if _, err := ValidateCustomApp(AppTerminal, bad); err == nil {
				t.Error("unknown stored launcher accepted")
			}
			bad = app
			bad.Launcher = ""
			if got, err := ValidateCustomApp(AppTerminal, bad); err != nil || got.Launcher != tc.launcher {
				t.Errorf("profile removal bypassed validation: %#v, %v", got, err)
			}
			bad.OpenArgs = []string{"-Command", "{path}"}
			if _, err := ValidateCustomApp(AppTerminal, bad); err == nil {
				t.Error("unchecked interpreter template accepted")
			}
			choice := AppChoice{Custom: &app, bin: "must-not-run"}
			var got []string
			launch := func(name string, args ...string) error { got = append([]string{name}, args...); return nil }
			o := &opener{chooser: chooserOf(choice, choice), launch: launch}
			dir := `C:\selected folder\a'b`
			if err := o.Open(KindTerminal, dir); err != nil {
				t.Fatal(err)
			}
			switch tc.launcher {
			case "windows-pwsh", "windows-powershell":
				if len(got) != 5 || !slices.Equal(got[:4], []string{bin, "-NoProfile", "-NoExit", "-EncodedCommand"}) || decodePowerShell(t, got[4]) != "Set-Location -LiteralPath 'C:\\selected folder\\a''b'" {
					t.Errorf("PowerShell directory = %q", got)
				}
			case "windows-cmd":
				if want := []string{bin, "/D", "/V:OFF", "/K", "cd", "/d", dir}; !slices.Equal(got, want) {
					t.Errorf("cmd directory = %q", got)
				}
			case "windows-wt":
				if want := []string{bin, "-d", dir}; !slices.Equal(got, want) {
					t.Errorf("wt directory = %q", got)
				}
			}
			term := &sshTerminal{chooser: chooserOf(choice, choice), launch: launch}
			if err := term.OpenSSH(remote.RemoteTarget{Host: "server", User: "deploy", Port: 2222}); err != nil {
				t.Fatal(err)
			}
			switch tc.launcher {
			case "windows-pwsh", "windows-powershell":
				if got[0] != bin || decodePowerShell(t, got[4]) != "& 'ssh' '-p' '2222' '--' 'deploy@server'" {
					t.Errorf("PowerShell SSH = %q", got)
				}
			case "windows-cmd":
				if want := []string{bin, "/D", "/V:OFF", "/K", "ssh -p 2222 -- deploy@server"}; !slices.Equal(got, want) {
					t.Errorf("cmd SSH = %q", got)
				}
			case "windows-wt":
				if want := []string{bin, "new-tab", "--", "ssh", "-p", "2222", "--", "deploy@server"}; !slices.Equal(got, want) {
					t.Errorf("wt SSH = %q", got)
				}
			}
		})
	}
}

func TestSelectedWindowsShellSpecialCharacters(t *testing.T) {
	for _, name := range []string{"pwsh.exe", "powershell.exe", "cmd.exe", "wt.exe"} {
		t.Run(name, func(t *testing.T) {
			app, err := AppFromPath(AppTerminal, customExecutable(t, name))
			if err != nil {
				t.Fatal(err)
			}
			choice := AppChoice{Custom: &app}
			var got []string
			launch := func(name string, args ...string) error { got = append([]string{name}, args...); return nil }
			o := &opener{chooser: chooserOf(choice, choice), launch: launch}
			term := &sshTerminal{chooser: chooserOf(choice, choice), launch: launch}
			if name == "pwsh.exe" || name == "powershell.exe" {
				dir := "C:\\项目 '\"&;$(whoami)`%PATH%!\\\n"
				if err := o.Open(KindTerminal, dir); err != nil {
					t.Fatal(err)
				}
				if script := decodePowerShell(t, got[4]); script != psSetLocation(dir) {
					t.Errorf("directory escaped incorrectly: %q", script)
				}
				host := "-oProxyCommand=bad '\"&;$(whoami)`%PATH%!\\\n"
				if err := term.OpenSSH(remote.RemoteTarget{Host: host}); err != nil {
					t.Fatal(err)
				}
				want := "& 'ssh' '--' '" + strings.ReplaceAll(host, "'", "''") + "'"
				if script := decodePowerShell(t, got[4]); script != want {
					t.Errorf("SSH escaped incorrectly: %q", script)
				}
				return
			}
			chars := []string{";"}
			if name == "cmd.exe" {
				chars = []string{"&", "|", "<", ">", "%", "!", "^", "\"", "\r", "\n"}
			}
			for _, char := range chars {
				got = nil
				if err := o.Open(KindTerminal, `C:\folder`+char+"evil"); err == nil || got != nil {
					t.Errorf("shell directory injection not rejected: %q, %v", char, err)
				}
				if err := term.OpenSSH(remote.RemoteTarget{Host: "server" + char + "evil"}); err == nil || got != nil {
					t.Errorf("shell SSH injection not rejected: %q, %v", char, err)
				}
			}
		})
	}
}

func TestValidateCustomAppWindowsResolvedPath(t *testing.T) {
	t.Setenv("PATHEXT", ".EXE;.CMD;.BAT")
	path := customExecutable(t, "custom.exe")
	t.Setenv("PATH", filepath.Dir(path))
	app, err := ValidateCustomApp(AppEditor, domain.ExternalApp{Name: "应用", Path: "custom"})
	if err != nil || app.Path != path {
		t.Fatalf("resolved path = %q, %v; want %q", app.Path, err, path)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".exe", []byte("replacement"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := ValidateCustomApp(AppEditor, app); err == nil {
		t.Error("missing saved executable must not resolve to another extension")
	}
}

func TestValidateCustomAppRejectsBatch(t *testing.T) {
	t.Setenv("PATHEXT", ".EXE;.CMD;.BAT")
	for _, ext := range []string{".cmd", ".BAT"} {
		t.Run(ext, func(t *testing.T) {
			path := customExecutable(t, "custom tool"+ext)
			t.Setenv("PATH", filepath.Dir(path))
			for _, kind := range []AppKind{AppEditor, AppTerminal} {
				for _, input := range []string{path, filepath.Base(path), "custom tool"} {
					_, err := ValidateCustomApp(kind, domain.ExternalApp{Name: "应用", Path: input})
					if err == nil || !strings.Contains(err.Error(), "不支持 .cmd 或 .bat") {
						t.Errorf("%s %q: error = %v", kind, input, err)
					}
				}
			}
		})
	}
}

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
