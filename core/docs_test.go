package core

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// writeDoc 在 dir 下按相对路径写文件，自动创建父目录。
func writeDoc(t *testing.T, dir, rel, content string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// relsOf 取出扫描结果里的相对路径列表。
func relsOf(docs []Doc) []string {
	out := make([]string, 0, len(docs))
	for _, d := range docs {
		out = append(out, d.Rel)
	}
	return out
}

// TestDocsListScansMarkdown 验证递归扫描：只收 Markdown、按路径升序、目录分组信息正确。
func TestDocsListScansMarkdown(t *testing.T) {
	dir := t.TempDir()
	writeDoc(t, dir, "README.md", "# 根")
	writeDoc(t, dir, "docs/phase1.md", "# 一")
	writeDoc(t, dir, "docs/sub/notes.markdown", "# 二")
	writeDoc(t, dir, "docs/UPPER.MD", "# 三")
	writeDoc(t, dir, "main.go", "package main")
	writeDoc(t, dir, "docs/data.json", "{}")

	docs, err := NewDocs().List(dir)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	want := []string{"README.md", "docs/UPPER.MD", "docs/phase1.md", "docs/sub/notes.markdown"}
	if got := relsOf(docs); !reflect.DeepEqual(got, want) {
		t.Fatalf("扫描结果为 %v，期望 %v", got, want)
	}
	if docs[0].Dir != "" || docs[0].Name != "README.md" {
		t.Errorf("根目录文件的分组信息异常：%+v", docs[0])
	}
	if docs[1].Dir != "docs" || docs[3].Dir != "docs/sub" {
		t.Errorf("子目录文件的分组信息异常：%+v %+v", docs[1], docs[3])
	}
	if docs[0].Size == 0 || docs[0].ModTime.IsZero() {
		t.Errorf("应带上大小与修改时间：%+v", docs[0])
	}
}

// TestDocsListSkipsIgnoredDirs 验证隐藏目录与常见依赖/构建目录被跳过。
func TestDocsListSkipsIgnoredDirs(t *testing.T) {
	dir := t.TempDir()
	writeDoc(t, dir, "README.md", "# 根")
	writeDoc(t, dir, ".git/COMMIT_EDITMSG.md", "x")
	writeDoc(t, dir, ".github/pull_request_template.md", "x")
	writeDoc(t, dir, "node_modules/pkg/readme.md", "x")
	writeDoc(t, dir, "vendor/lib/doc.md", "x")
	writeDoc(t, dir, "dist/out.md", "x")
	writeDoc(t, dir, "build/out.md", "x")
	writeDoc(t, dir, "target/doc.md", "x")
	writeDoc(t, dir, "__pycache__/x.md", "x")
	writeDoc(t, dir, "docs/keep.md", "x")

	docs, err := NewDocs().List(dir)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	want := []string{"README.md", "docs/keep.md"}
	if got := relsOf(docs); !reflect.DeepEqual(got, want) {
		t.Fatalf("扫描结果为 %v，期望 %v（应跳过隐藏与忽略目录）", got, want)
	}
}

// TestDocsListMissingRoot 验证根目录不存在时返回错误。
func TestDocsListMissingRoot(t *testing.T) {
	if _, err := NewDocs().List(filepath.Join(t.TempDir(), "没有这个目录")); err == nil {
		t.Fatal("根目录不存在应返回错误")
	}
}

// TestDocsListLimit 验证达到扫描上限即截断（返回数量等于上限）。
func TestDocsListLimit(t *testing.T) {
	if testing.Short() {
		t.Skip("需要写入 2000 个文件")
	}
	dir := t.TempDir()
	for i := 0; i < docScanLimit+10; i++ {
		writeDoc(t, dir, fmt.Sprintf("d%03d.md", i), "x")
	}
	docs, err := NewDocs().List(dir)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(docs) != docScanLimit {
		t.Fatalf("应截断到 %d 个，得到 %d", docScanLimit, len(docs))
	}
}

// TestDocsListSkipsSymlinks 验证符号链接（含指向目录的）不被跟随。
func TestDocsListSkipsSymlinks(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	writeDoc(t, outside, "secret.md", "# 外部")
	writeDoc(t, dir, "README.md", "# 根")
	if err := os.Symlink(outside, filepath.Join(dir, "linked")); err != nil {
		t.Skipf("无法创建符号链接：%v", err)
	}
	if err := os.Symlink(filepath.Join(outside, "secret.md"), filepath.Join(dir, "linked.md")); err != nil {
		t.Skipf("无法创建符号链接：%v", err)
	}

	docs, err := NewDocs().List(dir)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if got := relsOf(docs); !reflect.DeepEqual(got, []string{"README.md"}) {
		t.Fatalf("扫描结果为 %v，期望只列出 README.md", got)
	}
}
