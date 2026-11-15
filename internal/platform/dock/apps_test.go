// 文件：apps_test.go
// 功能：终端 / 编辑器候选的公共测试辅助，以及与平台无关的解析测试。
// 作者：Portal
// 日期：2026-11-15

package dock

import (
	"errors"
	"os"
	"runtime"
	"slices"
	"testing"
)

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
