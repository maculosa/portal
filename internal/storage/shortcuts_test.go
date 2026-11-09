package storage

import "testing"

// TestShortcutRoundTrip 验证自定义快捷键的读取、写入与落盘（重载后仍在）。
func TestShortcutRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := s.ShortcutOf("task.new"); got != "" {
		t.Errorf("未自定义时应为空串（用默认键位），得到 %q", got)
	}
	s.SetShortcut("task.new", "cmd+shift+n")
	if got := s.ShortcutOf("task.new"); got != "cmd+shift+n" {
		t.Errorf("应记录自定义绑定，得到 %q", got)
	}
	if err := s.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}

	again, err := Load(dir)
	if err != nil {
		t.Fatalf("重新 Load: %v", err)
	}
	if got := again.ShortcutOf("task.new"); got != "cmd+shift+n" {
		t.Errorf("重载后应保留自定义绑定，得到 %q", got)
	}
	if got := again.ShortcutOf("task.run"); got != "" {
		t.Errorf("未改动的动作应仍为空串，得到 %q", got)
	}
}

// TestSetShortcutReset 验证空绑定即恢复默认：只删该项，全部清空后 map 归 nil。
func TestSetShortcutReset(t *testing.T) {
	s, _ := Load(t.TempDir())
	s.SetShortcut("task.new", "cmd+shift+n")
	s.SetShortcut("task.run", "cmd+shift+r")

	s.SetShortcut("task.new", "")
	if got := s.ShortcutOf("task.new"); got != "" {
		t.Errorf("恢复默认后应为空串，得到 %q", got)
	}
	if got := s.ShortcutOf("task.run"); got != "cmd+shift+r" {
		t.Errorf("其它动作的覆盖项应保留，得到 %q", got)
	}

	s.SetShortcut("task.run", "")
	if s.doc.Settings.Shortcuts != nil {
		t.Errorf("全部清空后 map 应为 nil（不在数据文件里留空对象），得到 %v", s.doc.Settings.Shortcuts)
	}
}
