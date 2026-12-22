// 文件：menu_test.go
// 功能：应用菜单的结构测试：视图子菜单项顺序与属性、全菜单不出现
//       RoleToggleDevTools，以及「开发者工具」加速键与平台能力的取值。
// 作者：Portal
// 日期：2026-12-07

package shell

import (
	"runtime"
	"testing"

	"github.com/egoist/mygo"
)

// collectMenuItems 递归收集菜单及其所有子菜单的项，便于整体扫描。
func collectMenuItems(items []*mygo.MenuItem, out *[]*mygo.MenuItem) {
	for _, it := range items {
		if it == nil {
			continue
		}
		*out = append(*out, it)
		collectMenuItems(it.Submenu, out)
	}
}

// TestMenuViewSubmenu 验证视图子菜单的结构与属性：刷新项目信息、分隔线、
// 开发者工具、分隔线、全屏；全菜单不得出现 RoleToggleDevTools，
// 「开发者工具」只出现一次。
func TestMenuViewSubmenu(t *testing.T) {
	app := &App{}
	menu := app.Menu()

	var view *mygo.MenuItem
	for _, it := range menu.Items() {
		if it.Label == "视图" {
			view = it
		}
	}
	if view == nil {
		t.Fatal("菜单中找不到「视图」")
	}
	sub := view.Submenu
	if len(sub) != 5 {
		t.Fatalf("视图子菜单应有 5 项，实际 %d 项", len(sub))
	}

	// 1. 刷新项目信息：保持原样。
	if sub[0].Label != "刷新项目信息" || sub[0].Accelerator != "CmdOrCtrl+R" ||
		sub[0].Click == nil || sub[0].Type != mygo.MenuItemNormal {
		t.Errorf("第 1 项应为「刷新项目信息」+ CmdOrCtrl+R，实际 %+v", sub[0])
	}
	// 2. 分隔线。
	if sub[1].Type != mygo.MenuItemSeparator {
		t.Errorf("第 2 项应为分隔线，实际 %q", sub[1].Type)
	}
	// 3. 开发者工具：自定义 Click、始终可用、无图标/副标题/徽标/勾选。
	dev := sub[2]
	if dev.Label != "开发者工具" {
		t.Errorf("第 3 项标签为 %q，期望「开发者工具」", dev.Label)
	}
	if dev.ID != "view.devtools" {
		t.Errorf("第 3 项 ID 为 %q，期望 view.devtools", dev.ID)
	}
	if dev.Role != "" {
		t.Errorf("第 3 项 Role 应为空，实际 %q", dev.Role)
	}
	if dev.Type != mygo.MenuItemNormal {
		t.Errorf("第 3 项类型为 %q，期望普通项", dev.Type)
	}
	if dev.Click == nil {
		t.Error("第 3 项应有自定义 Click")
	}
	if dev.Disabled || dev.Hidden {
		t.Errorf("第 3 项应始终可见可用，实际 Disabled=%v Hidden=%v", dev.Disabled, dev.Hidden)
	}
	if dev.Icon != nil || dev.Subtitle != "" || dev.Badge != "" || dev.Checked {
		t.Errorf("第 3 项不应有图标/副标题/徽标/勾选：%+v", dev)
	}
	if want := devToolsAccelerator(runtime.GOOS); dev.Accelerator != want {
		t.Errorf("第 3 项加速键为 %q，期望 %q", dev.Accelerator, want)
	}
	// 4. 分隔线。
	if sub[3].Type != mygo.MenuItemSeparator {
		t.Errorf("第 4 项应为分隔线，实际 %q", sub[3].Type)
	}
	// 5. 全屏：保持原有 Role。
	if sub[4].Role != mygo.RoleToggleFullScreen {
		t.Errorf("第 5 项应为全屏角色，实际 %q", sub[4].Role)
	}

	var all []*mygo.MenuItem
	collectMenuItems(menu.Items(), &all)
	devCount := 0
	for _, it := range all {
		if it.Role == mygo.RoleToggleDevTools {
			t.Errorf("菜单不应出现 RoleToggleDevTools 项：%+v", it)
		}
		if it.Label == "开发者工具" {
			devCount++
		}
	}
	if devCount != 1 {
		t.Errorf("「开发者工具」应只出现一次，实际 %d 次", devCount)
	}
}

// TestDevToolsAccelerator 验证加速键按平台二选一：macOS 用 ⌥⌘I，其它用 Ctrl+Shift+I。
func TestDevToolsAccelerator(t *testing.T) {
	cases := []struct {
		goos string
		want string
	}{
		{"darwin", "Alt+Cmd+I"},
		{"windows", "Ctrl+Shift+I"},
		{"linux", "Ctrl+Shift+I"},
	}
	for _, tc := range cases {
		if got := devToolsAccelerator(tc.goos); got != tc.want {
			t.Errorf("devToolsAccelerator(%q) = %q，期望 %q", tc.goos, got, tc.want)
		}
	}
}

// TestWebDevToolsOpensOnly 验证只有 Windows 的 DevTools 是「只开不关」。
func TestWebDevToolsOpensOnly(t *testing.T) {
	cases := []struct {
		goos string
		want bool
	}{
		{"windows", true},
		{"darwin", false},
		{"linux", false},
	}
	for _, tc := range cases {
		if got := webDevToolsOpensOnly(tc.goos); got != tc.want {
			t.Errorf("webDevToolsOpensOnly(%q) = %v，期望 %v", tc.goos, got, tc.want)
		}
	}
}
