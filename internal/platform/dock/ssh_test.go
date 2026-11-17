// 文件：ssh_test.go
// 功能：验证「在终端中打开 ssh 会话」按当前终端选择构造命令（平台无关部分）。
// 作者：Portal
// 日期：2026-11-10

package dock

import (
	"slices"
	"testing"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/platform/remote"
)

func TestCustomSSHTerminalArgv(t *testing.T) {
	bin := customExecutable(t, "Custom Terminal ;$&().exe")
	const host = "server alias ';$(touch nope)&`id`\"\\\n{command}"
	cases := []struct {
		name   string
		args   []string
		target remote.RemoteTarget
		want   []string
	}{
		{"default", nil, remote.RemoteTarget{Host: "server", Dir: "/remote/not-a-local-cwd"},
			[]string{bin, "-e", "ssh", "--", "server"}},
		{"default port", nil, remote.RemoteTarget{Host: "10.0.0.8", User: "deploy", Port: 2222},
			[]string{bin, "-e", "ssh", "-p", "2222", "--", "deploy@10.0.0.8"}},
		{"custom flags and literal host", []string{"start", "--title=a b;$(id)&", "--", "{command}"},
			remote.RemoteTarget{Host: host, User: "deploy", Port: 2200},
			[]string{bin, "start", "--title=a b;$(id)&", "--", "ssh", "-p", "2200", "--", "deploy@" + host}},
		{"vector in middle", []string{"-e", "{command}", "", "literal ;$&"}, remote.RemoteTarget{Host: host},
			[]string{bin, "-e", "ssh", "--", host, "", "literal ;$&"}},
		{"host is not an option", nil, remote.RemoteTarget{Host: "-oProxyCommand=unexpected"},
			[]string{bin, "-e", "ssh", "--", "-oProxyCommand=unexpected"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app := domain.ExternalApp{Name: "终端", Path: bin, SSHArgs: slices.Clone(tc.args)}
			var got []string
			term := &sshTerminal{
				chooser: chooserOf(AppChoice{ID: "wezterm", bin: "must-not-run", Custom: &app}, AppChoice{}),
				launch: func(name string, args ...string) error {
					got = append([]string{name}, args...)
					return nil
				},
			}
			if err := term.OpenSSH(tc.target); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("argv = %q, want %q", got, tc.want)
			}
			if !slices.Equal(app.SSHArgs, tc.args) {
				t.Errorf("launch modified the saved template: %q", app.SSHArgs)
			}
		})
	}
}

func TestCustomSSHTerminalRejectsInvalidTemplate(t *testing.T) {
	bin := customExecutable(t, "custom.exe")
	for _, args := range [][]string{
		{"-e"}, {"{command}", "{command}"}, {"--command={command}"}, {"{command}", "{host}"}, {"\x00", "{command}"},
	} {
		app := domain.ExternalApp{Name: "终端", Path: bin, SSHArgs: args}
		term := &sshTerminal{
			chooser: chooserOf(AppChoice{ID: "wezterm", bin: "must-not-run", Custom: &app}, AppChoice{}),
			launch: func(string, ...string) error {
				t.Fatal("invalid SSH template must not launch")
				return nil
			},
		}
		if err := term.OpenSSH(remote.RemoteTarget{Host: "server"}); err == nil {
			t.Errorf("invalid SSH template accepted: %q", args)
		}
	}
}

// TestSSHTerminalArgv 验证 CLI 型终端（wezterm）构造的命令。
func TestSSHTerminalArgv(t *testing.T) {
	var got []string
	term := &sshTerminal{
		chooser: chooserOf(AppChoice{ID: "wezterm", bin: "wezterm"}, AppChoice{}),
		launch: func(name string, args ...string) error {
			got = append([]string{name}, args...)
			return nil
		},
	}
	if err := term.OpenSSH(remote.RemoteTarget{Host: "10.0.0.8", Port: 2222, User: "deploy"}); err != nil {
		t.Fatalf("OpenSSH: %v", err)
	}
	want := []string{"wezterm", "start", "--", "ssh", "-p", "2222", "deploy@10.0.0.8"}
	if !slices.Equal(got, want) {
		t.Errorf("参数为 %q，期望 %q", got, want)
	}
}
