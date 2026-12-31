// 文件：internal/storage/markdown_style_test.go
// 功能：验证 Markdown 预览显示设置的默认省略与落盘往返。
// 作者：Portal
// 日期：2026-12-30

package storage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cc.banmao.portal/portal/internal/domain"
)

// TestMarkdownStyleRoundTrip 验证 Markdown 显示设置可写入、落盘并在重载后原样读回。
func TestMarkdownStyleRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := s.Settings().Markdown; got != (domain.MarkdownStyle{}) {
		t.Fatalf("默认应为零值，得到 %+v", got)
	}
	want := domain.MarkdownStyle{
		Preset:     "github",
		LinkColor:  "#FF8800",
		FontSize:   15,
		LineHeight: 1.75,
		CodeTheme:  "contrast",
	}
	s.SetMarkdownStyle(want)
	if err := s.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
	again, err := Load(dir)
	if err != nil {
		t.Fatalf("重新 Load: %v", err)
	}
	if got := again.Settings().Markdown; got != want {
		t.Fatalf("重载后设置不一致：%+v，期望 %+v", got, want)
	}
}

// TestMarkdownStyleDefaultsOmitted 验证零值的 Markdown 设置不会在 portal.json 里写出多余字段，
// 旧文件缺少 markdown 字段时也能正常加载为零值。
func TestMarkdownStyleDefaultsOmitted(t *testing.T) {
	dir := t.TempDir()
	s, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if err := s.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, fileName))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"markdown"`) {
		t.Fatalf("默认设置不应写出 markdown 字段：%s", raw)
	}

	old := t.TempDir()
	oldPath := filepath.Join(old, fileName)
	if err := os.WriteFile(oldPath, []byte(`{"version":3,"settings":{"editor":"code"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(old)
	if err != nil {
		t.Fatalf("旧文件 Load: %v", err)
	}
	if loaded.Settings().Markdown != (domain.MarkdownStyle{}) {
		t.Fatalf("旧文件缺失 markdown 字段应按零值处理：%+v", loaded.Settings().Markdown)
	}
}
