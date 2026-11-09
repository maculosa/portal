package platform

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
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
	for i := 0; i < DocScanLimit+10; i++ {
		writeDoc(t, dir, fmt.Sprintf("d%03d.md", i), "x")
	}
	docs, err := NewDocs().List(dir)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(docs) != DocScanLimit {
		t.Fatalf("应截断到 %d 个，得到 %d", DocScanLimit, len(docs))
	}
}

// TestDocsRead 验证读取内容与指纹，以及不存在与过大的错误。
func TestDocsRead(t *testing.T) {
	dir := t.TempDir()
	writeDoc(t, dir, "docs/a.md", "# 标题\n\n正文")
	docs := NewDocs()

	file, err := docs.Read(dir, "docs/a.md")
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if file.Content != "# 标题\n\n正文" {
		t.Errorf("内容为 %q", file.Content)
	}
	if file.Stamp.Size != int64(len(file.Content)) || file.Stamp.ModTime.IsZero() {
		t.Errorf("指纹异常：%+v", file.Stamp)
	}

	if _, err := docs.Read(dir, "nope.md"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("不存在的文件应返回 os.ErrNotExist，得到 %v", err)
	}

	// 超过上限的文件不读取
	big := strings.Repeat("x", docSizeLimit+1)
	writeDoc(t, dir, "big.md", big)
	if _, err := docs.Read(dir, "big.md"); !errors.Is(err, ErrDocTooLarge) {
		t.Errorf("过大文件应返回 ErrDocTooLarge，得到 %v", err)
	}
}

// TestDocsWrite 验证写回内容、刷新指纹、保持权限，以及超限拒绝。
func TestDocsWrite(t *testing.T) {
	dir := t.TempDir()
	writeDoc(t, dir, "notes.md", "旧内容")
	if err := os.Chmod(filepath.Join(dir, "notes.md"), 0o644); err != nil {
		t.Fatal(err)
	}
	docs := NewDocs()

	file, err := docs.Read(dir, "notes.md")
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	stamp, err := docs.Write(dir, "notes.md", "新内容", file.Stamp)
	if err != nil {
		t.Fatalf("Write: %v", err)
	}
	// 用写入返回的指纹可以连续保存，不会被当成冲突
	if _, err := docs.Write(dir, "notes.md", "再改一次", stamp); err != nil {
		t.Fatalf("连续写入失败：%v", err)
	}
	got, err := docs.Read(dir, "notes.md")
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if got.Content != "再改一次" {
		t.Errorf("内容为 %q", got.Content)
	}
	info, err := os.Stat(filepath.Join(dir, "notes.md"))
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o644 {
		t.Errorf("写入后权限应保持 0644，得到 %o", perm)
	}
	// 临时文件不残留
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".portal-doc-") {
			t.Errorf("不应残留临时文件：%s", e.Name())
		}
	}

	if _, err := docs.Write(dir, "notes.md", strings.Repeat("x", docSizeLimit+1), got.Stamp); !errors.Is(err, ErrDocTooLarge) {
		t.Errorf("超限内容应返回 ErrDocTooLarge，得到 %v", err)
	}
}

// TestDocsWriteConflict 验证外部改动后写入返回 ErrDocChanged 且不动磁盘，
// 强制写入则覆盖成功。
func TestDocsWriteConflict(t *testing.T) {
	dir := t.TempDir()
	writeDoc(t, dir, "notes.md", "我打开时的内容")
	docs := NewDocs()
	file, err := docs.Read(dir, "notes.md")
	if err != nil {
		t.Fatalf("Read: %v", err)
	}

	// 外部程序改动文件
	writeDoc(t, dir, "notes.md", "外部写入的更长的内容")
	if _, err := docs.Write(dir, "notes.md", "我的版本", file.Stamp); !errors.Is(err, ErrDocChanged) {
		t.Fatalf("应返回 ErrDocChanged，得到 %v", err)
	}
	got, err := docs.Read(dir, "notes.md")
	if err != nil {
		t.Fatal(err)
	}
	if got.Content != "外部写入的更长的内容" {
		t.Errorf("冲突时不应改动磁盘，实际为 %q", got.Content)
	}

	// 覆盖
	stamp, err := docs.WriteForce(dir, "notes.md", "我的版本")
	if err != nil {
		t.Fatalf("WriteForce: %v", err)
	}
	got, err = docs.Read(dir, "notes.md")
	if err != nil {
		t.Fatal(err)
	}
	if got.Content != "我的版本" || got.Stamp != stamp {
		t.Errorf("覆盖后内容为 %q，指纹 %+v（期望 %+v）", got.Content, got.Stamp, stamp)
	}

	// 文件被删掉后写入：Write 报不存在，WriteForce 重新创建
	if err := os.Remove(filepath.Join(dir, "notes.md")); err != nil {
		t.Fatal(err)
	}
	if _, err := docs.Write(dir, "notes.md", "x", stamp); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("文件已删除应返回 os.ErrNotExist，得到 %v", err)
	}
	if _, err := docs.WriteForce(dir, "notes.md", "重建"); err != nil {
		t.Fatalf("WriteForce 应能重建文件：%v", err)
	}
	if got, err := docs.Read(dir, "notes.md"); err != nil || got.Content != "重建" {
		t.Errorf("重建后内容为 %q，错误 %v", got.Content, err)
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
