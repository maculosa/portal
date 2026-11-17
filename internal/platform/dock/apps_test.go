// 文件：apps_test.go
// 功能：终端 / 编辑器候选的公共测试辅助，以及与平台无关的解析测试。
// 作者：Portal
// 日期：2026-11-15

package dock

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"cc.banmao.portal/portal/internal/domain"
)

func customExecutable(t *testing.T, name string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 0\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAppFromPathExecutables(t *testing.T) {
	cases := []struct {
		kind AppKind
		file string
		name string
		open []string
		ssh  []string
	}{
		{AppEditor, "zed.exe", "Zed", []string{"{path}"}, nil},
		{AppEditor, "My.Editor.exe", "My.Editor", []string{"{path}"}, nil},
		{AppEditor, "My.Editor.tool", "My.Editor.tool", []string{"{path}"}, nil},
		{AppTerminal, "wezterm.exe", "WezTerm", []string{"start", "--cwd", "{path}"}, []string{"start", "--", "{command}"}},
		{AppTerminal, "kitty.exe", "kitty", []string{"--directory", "{path}"}, []string{"{command}"}},
		{AppTerminal, "ghostty.exe", "Ghostty", []string{"--working-directory={path}"}, []string{"-e", "{command}"}},
		{AppTerminal, "alacritty.exe", "Alacritty", []string{"--working-directory", "{path}"}, []string{"-e", "{command}"}},
		{AppTerminal, "Generic Terminal.exe", "Generic Terminal", []string{"--working-directory={path}"}, []string{"-e", "{command}"}},
	}
	for _, tc := range cases {
		t.Run(tc.file, func(t *testing.T) {
			path := customExecutable(t, tc.file)
			app, err := AppFromPath(tc.kind, path)
			if err != nil {
				t.Fatal(err)
			}
			if app.Name != tc.name || app.Path != path || app.ID != "" || app.Launcher != "" || !slices.Equal(app.OpenArgs, tc.open) || !slices.Equal(app.SSHArgs, tc.ssh) {
				t.Fatalf("app = %#v", app)
			}
		})
	}
}

func TestAppFromPathInvalid(t *testing.T) {
	bin := customExecutable(t, "existing.exe")
	t.Setenv("PATH", filepath.Dir(bin))
	for _, path := range []string{"", filepath.Base(bin), bin + "-missing", bin + "\x00", filepath.Dir(bin)} {
		for _, kind := range []AppKind{AppTerminal, AppEditor} {
			if _, err := AppFromPath(kind, path); err == nil {
				t.Errorf("%s accepted invalid selection %q", kind, path)
			}
		}
	}
	if _, err := AppFromPath("other", bin); err == nil {
		t.Error("invalid kind accepted")
	}
}

func TestAppFromPathPreservesSelectionAndDoesNotExecute(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix filename whitespace and symlinks")
	}
	bin := customExecutable(t, " Tool ;$&'\"\\\n ")
	marker := filepath.Join(filepath.Dir(bin), "executed")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\ntouch '"+marker+"'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(filepath.Dir(bin), " alias ")
	if err := os.Symlink(bin, alias); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{bin, alias} {
		app, err := AppFromPath(AppTerminal, path)
		if err != nil || app.Path != path {
			t.Fatalf("selection changed: %#v, %v", app, err)
		}
		again, err := ValidateCustomApp(AppTerminal, app)
		if err != nil || !reflect.DeepEqual(app, again) {
			t.Fatalf("saved selection changed: %#v, %v", again, err)
		}
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("selection ran executable: %v", err)
	}
	// Do not trim a missing absolute path and silently select its neighbour.
	if _, err := AppFromPath(AppEditor, bin+" "); err == nil {
		t.Error("missing whitespace-suffixed selection must fail")
	}
}

func TestValidateCustomAppInvalidLauncher(t *testing.T) {
	bin := customExecutable(t, "custom.exe")
	for _, launcher := range []string{"unknown", "macos-terminal", "windows-cmd", "macos-wezterm", "invalid\x00"} {
		for _, kind := range []AppKind{AppEditor, AppTerminal} {
			app := domain.ExternalApp{Name: "Custom", Path: bin, Launcher: launcher}
			if _, err := ValidateCustomApp(kind, app); err == nil {
				t.Errorf("%s accepted launcher %q for unrelated executable", kind, launcher)
			}
		}
	}
}

func TestValidateCustomAppDefaults(t *testing.T) {
	path := customExecutable(t, "Custom Tool ;$&().exe")
	for _, kind := range []AppKind{AppEditor, AppTerminal} {
		t.Run(string(kind), func(t *testing.T) {
			input := domain.ExternalApp{ID: "custom-1", Name: "  我的应用 \t", Path: "  " + path + " \n"}
			got, err := ValidateCustomApp(kind, input)
			if err != nil {
				t.Fatal(err)
			}
			want := domain.ExternalApp{ID: input.ID, Name: "我的应用", Path: path, OpenArgs: []string{"{path}"}}
			if kind == AppTerminal {
				want.OpenArgs = []string{"--working-directory={path}"}
				want.SSHArgs = []string{"-e", "{command}"}
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("ValidateCustomApp = %#v, want %#v", got, want)
			}
			if input.OpenArgs != nil || input.SSHArgs != nil || input.Name != "  我的应用 \t" {
				t.Fatal("validation changed its input")
			}
			again, err := ValidateCustomApp(kind, got)
			if err != nil || !reflect.DeepEqual(again, got) {
				t.Fatalf("normalized app is not stable: %#v, %v", again, err)
			}
		})
	}
}

func TestValidateCustomAppResolvesPath(t *testing.T) {
	path := customExecutable(t, "custom tool.exe")
	t.Setenv("PATH", filepath.Dir(path))
	homeEnv := "HOME"
	if runtime.GOOS == "windows" {
		homeEnv = "USERPROFILE"
	}
	t.Setenv(homeEnv, filepath.Dir(path))
	for _, input := range []string{filepath.Base(path), "~/" + filepath.Base(path), path} {
		got, err := ValidateCustomApp(AppEditor, domain.ExternalApp{Name: "应用", Path: input})
		if err != nil || got.Path != path {
			t.Errorf("resolve %q = %q, %v; want %q", input, got.Path, err, path)
		}
	}
	t.Setenv(homeEnv, "")
	if _, err := ValidateCustomApp(AppEditor, domain.ExternalApp{Name: "应用", Path: "~/custom tool.exe"}); err == nil {
		t.Error("missing home must fail")
	}
}

func TestValidateCustomAppInvalid(t *testing.T) {
	path := customExecutable(t, "custom.exe")
	cases := []struct {
		name string
		kind AppKind
		app  domain.ExternalApp
		want string
	}{
		{"kind", "other", domain.ExternalApp{Name: "应用", Path: path}, "应用类型"},
		{"empty name", AppEditor, domain.ExternalApp{Name: " \t", Path: path}, "应用名称"},
		{"reserved name", AppEditor, domain.ExternalApp{Name: " 自动 ", Path: path}, "不能为「自动」"},
		{"empty path", AppEditor, domain.ExternalApp{Name: "应用", Path: " \n"}, "应用路径"},
		{"NUL name", AppEditor, domain.ExternalApp{Name: "应\x00用", Path: path}, "NUL"},
		{"NUL ID", AppEditor, domain.ExternalApp{ID: "id\x00", Name: "应用", Path: path}, "NUL"},
		{"NUL path", AppEditor, domain.ExternalApp{Name: "应用", Path: path + "\x00"}, "NUL"},
		{"missing", AppEditor, domain.ExternalApp{Name: "应用", Path: path + "-missing"}, "无法访问应用"},
		{"editor directory", AppEditor, domain.ExternalApp{Name: "应用", Path: filepath.Dir(path)}, "可执行文件"},
		{"terminal directory", AppTerminal, domain.ExternalApp{Name: "应用", Path: filepath.Dir(path)}, "命令行可执行文件"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ValidateCustomApp(tc.kind, tc.app); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %v, want %q", err, tc.want)
			}
		})
	}
	t.Setenv("PATH", t.TempDir())
	if _, err := ValidateCustomApp(AppEditor, domain.ExternalApp{Name: "应用", Path: "portal-missing-custom-app"}); err == nil {
		t.Error("missing PATH command must fail")
	}
}

func TestValidateCustomAppTemplates(t *testing.T) {
	path := customExecutable(t, "custom.exe")
	cases := []struct {
		name string
		open []string
		ssh  []string
		want string
	}{
		{"empty defaults", []string{}, []string{}, ""},
		{"literal arguments", []string{"", " flag ;$& \"\\\n", "--dir={path}", "{path}"}, []string{"start", "--", "{command}", ""}, ""},
		{"missing path", []string{"--new-window"}, nil, "必须包含 {path}"},
		{"unknown open placeholder", []string{"{path}", "{file}"}, nil, "占位符"},
		{"command in open", []string{"{path}", "{command}"}, nil, "占位符"},
		{"open NUL", []string{"{path}\x00"}, nil, "NUL"},
		{"unclosed placeholder", []string{"{path}", "{file"}, nil, "占位符"},
		{"extra closing brace", []string{"{path}}"}, nil, "占位符"},
		{"missing command", nil, []string{"-e"}, "仅包含一个独立的 {command}"},
		{"duplicate command", nil, []string{"{command}", "{command}"}, "仅包含一个独立的 {command}"},
		{"embedded command", nil, []string{"--command={command}"}, "单独作为一项"},
		{"quoted command", nil, []string{"\"{command}\""}, "单独作为一项"},
		{"shell command", nil, []string{"ssh {command}"}, "单独作为一项"},
		{"unknown SSH placeholder", nil, []string{"{command}", "{host}"}, "占位符"},
		{"path in SSH", nil, []string{"--dir={path}", "{command}"}, "占位符"},
		{"SSH NUL", nil, []string{"-e\x00", "{command}"}, "NUL"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			input := domain.ExternalApp{Name: "应用", Path: path, OpenArgs: tc.open, SSHArgs: tc.ssh}
			got, err := ValidateCustomApp(AppTerminal, input)
			if tc.want != "" {
				if err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Errorf("error = %v, want %q", err, tc.want)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(tc.open) > 0 && !slices.Equal(got.OpenArgs, tc.open) {
				t.Errorf("OpenArgs changed: %q", got.OpenArgs)
			}
			if len(tc.ssh) > 0 && !slices.Equal(got.SSHArgs, tc.ssh) {
				t.Errorf("SSHArgs changed: %q", got.SSHArgs)
			}
		})
	}
}

func TestValidateCustomAppNotExecutable(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix executable permission")
	}
	path := customExecutable(t, "custom")
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ValidateCustomApp(AppEditor, domain.ExternalApp{Name: "应用", Path: path}); err == nil || !strings.Contains(err.Error(), "执行权限") {
		t.Errorf("error = %v, want execution permission error", err)
	}
}

func TestValidateCustomAppBundle(t *testing.T) {
	bundle := filepath.Join(t.TempDir(), "Custom Editor.app")
	if err := os.Mkdir(bundle, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []AppKind{AppEditor, AppTerminal} {
		app, err := ValidateCustomApp(kind, domain.ExternalApp{Name: "应用", Path: bundle})
		if runtime.GOOS == "darwin" && kind == AppEditor {
			if err != nil || app.Path != bundle {
				t.Errorf("bundle = %#v, %v", app, err)
			}
		} else if err == nil {
			t.Errorf("%s on %s must reject bundles", kind, runtime.GOOS)
		}
	}
}

// fakeChooser 是返回固定选择的 AppChooser，供 opener / sshTerminal 测试共用。
type fakeChooser struct{ terminal, editor AppChoice }

// Terminal 返回固定的终端选择。
func (f fakeChooser) Terminal() AppChoice { return f.terminal }

// Editor 返回固定的编辑器选择。
func (f fakeChooser) Editor() AppChoice { return f.editor }

// chooserOf 构造固定选择的 AppChooser。
func chooserOf(term, editor AppChoice) AppChooser {
	return fakeChooser{terminal: term, editor: editor}
}

// probeWith 构造注入固定环境的探测依赖：clis 是 PATH 里可用的命令，
// apps 是存在的系统应用路径集合（仅 macOS 使用）。
func probeWith(clis map[string]string, apps map[string]bool) appProbe {
	return appProbe{
		look: func(name string) (string, error) {
			if path, ok := clis[name]; ok {
				return path, nil
			}
			return "", errors.New("not found")
		},
		stat: func(path string) (os.FileInfo, error) {
			if apps[path] {
				return nil, nil // 只看 err，FileInfo 用不上
			}
			return nil, errors.New("missing")
		},
	}
}

// appIDs 提取候选的 ID 序列，便于断言顺序。
func appIDs(list []AppChoice) []string {
	ids := make([]string, 0, len(list))
	for _, choice := range list {
		ids = append(ids, choice.ID)
	}
	return ids
}

// TestResolveApp 验证按 ID 解析：命中取该项，空 / 未命中回落第一项。
func TestResolveApp(t *testing.T) {
	list := []AppChoice{
		{ID: "wezterm", Name: "WezTerm"},
		{ID: "iterm2", Name: "iTerm2"},
	}
	if got := ResolveApp("iterm2", list); got.ID != "iterm2" {
		t.Errorf("命中项应为 iterm2，得到 %q", got.ID)
	}
	if got := ResolveApp("", list); got.ID != "wezterm" {
		t.Errorf("空值应回落第一项，得到 %q", got.ID)
	}
	if got := ResolveApp("不存在的", list); got.ID != "wezterm" {
		t.Errorf("未命中应回落第一项，得到 %q", got.ID)
	}
	if got := ResolveApp("wezterm", nil); got.ID != "" {
		t.Errorf("空候选应返回零值，得到 %q", got.ID)
	}
}

// TestAppIDs 验证候选 ID 提取保持顺序。
func TestAppIDs(t *testing.T) {
	list := []AppChoice{{ID: "a"}, {ID: "b"}}
	if got := appIDs(list); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("appIDs = %v", got)
	}
}

// TestFileManagerLabels 验证文件管理器文案随平台切换。
func TestFileManagerLabels(t *testing.T) {
	wantName := "文件管理器"
	if runtime.GOOS == "darwin" {
		wantName = "访达"
	}
	if got := FileManagerName(); got != wantName {
		t.Errorf("FileManagerName = %q，期望 %q", got, wantName)
	}
	if got, want := RevealInFileManagerLabel(), "在"+wantName+"中显示"; got != want {
		t.Errorf("RevealInFileManagerLabel = %q，期望 %q", got, want)
	}
}
