package core

import (
	"context"
	"errors"
	"slices"
	"testing"
)

// TestOpenCommands 验证三种打开方式构造出的命令与参数。
func TestOpenCommands(t *testing.T) {
	const path = "/tmp/项目"
	cases := []struct {
		kind OpenKind
		want []string
	}{
		{KindFinder, []string{"open", path}},
		{KindTerminal, []string{"wezterm", "start", "--cwd", path}},
		{KindEditor, []string{"code", path}},
	}
	for _, tc := range cases {
		var got []string
		o := &opener{
			editor: "code",
			run: func(_ context.Context, name string, args ...string) ([]byte, error) {
				got = append([]string{name}, args...)
				return nil, nil
			},
		}
		if err := o.Open(tc.kind, path); err != nil {
			t.Fatalf("%s: Open: %v", tc.kind, err)
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: 命令为 %v，期望 %v", tc.kind, got, tc.want)
		}
	}
}

// TestOpenErrors 验证命令失败与未知打开方式都返回错误。
func TestOpenErrors(t *testing.T) {
	boom := errors.New("boom")
	o := &opener{
		editor: "code",
		run: func(context.Context, string, ...string) ([]byte, error) {
			return nil, boom
		},
	}
	if err := o.Open(KindFinder, "/tmp/x"); !errors.Is(err, boom) {
		t.Errorf("命令失败应向上传递错误，得到 %v", err)
	}
	if err := o.Open("其它", "/tmp/x"); err == nil {
		t.Error("未知打开方式应返回错误")
	}
}

// TestNewOpenerEditor 验证编辑器命令的默认值与自定义值。
func TestNewOpenerEditor(t *testing.T) {
	if got := NewOpener("").(*opener).editor; got != "code" {
		t.Errorf("空编辑器应回落为 code，得到 %q", got)
	}
	if got := NewOpener("cursor").(*opener).editor; got != "cursor" {
		t.Errorf("自定义编辑器命令应生效，得到 %q", got)
	}
}
