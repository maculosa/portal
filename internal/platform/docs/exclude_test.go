// 文件：internal/platform/docs/exclude_test.go
// 功能：文档额外排除目录规则规范化、匹配、ListExcluding 配额与 FilterExcluded 后过滤测试。
// 作者：Portal
// 日期：2026-12-28

package docs

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestNormalizeExcludeRule(t *testing.T) {
	okCases := map[string]string{
		" tmp ":         "tmp",
		`docs\草稿\`:      "docs/草稿",
		"./docs/draft/": "docs/draft",
		".\\./x\\y/":    "x/y",
		"node_modules":  "node_modules",
		"./docs/":       "docs",
		"a//b":          "a/b",
		"./a//./b/":     "a/b",
		`a\./b`:         "a/b",
	}
	for in, want := range okCases {
		got, err := NormalizeExcludeRule(in)
		if err != nil || got != want {
			t.Errorf("NormalizeExcludeRule(%q) = (%q, %v), want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "  ", ".", "./", "/", "/tmp", "/abs/dir", "..", "../x", "a/../b", "a/.."} {
		if got, err := NormalizeExcludeRule(bad); err == nil {
			t.Errorf("非法规则 %q 应报错，得到 %q", bad, got)
		}
	}

	norms, err := NormalizeExcludeRules([]string{" tmp ", "./tmp/", "docs/a", `docs\a`})
	if err != nil || !reflect.DeepEqual(norms, []string{"tmp", "docs/a"}) {
		t.Fatalf("NormalizeExcludeRules 去重结果异常：%v %v", norms, err)
	}
	if _, err := NormalizeExcludeRules([]string{"ok", "../bad"}); err == nil {
		t.Fatal("任一规则非法时批量规范化应报错")
	}
}

func TestExcludedRel(t *testing.T) {
	rules := []string{"tmp", "docs/draft"}
	cases := map[string]bool{
		"":               false,
		".":              false,
		"tmp":            true,
		"a/b/tmp":        true,
		"mytmp":          false,
		"docs/draft":     true,
		"docs/draft/sub": true,
		"docs":           false,
		"docs/draftish":  false,
		"docs/x/draft":   false, // docs/draft 是相对路径规则，只在根下匹配
	}
	for dir, want := range cases {
		if got := ExcludedRel(dir, rules); got != want {
			t.Errorf("ExcludedRel(%q) = %v, want %v", dir, got, want)
		}
	}
	if !ExcludedRel("docs/keep", []string{"docs"}) || !ExcludedRel("a/docs", []string{"docs"}) {
		t.Error("不含斜杠的规则 docs 应匹配任意层级的 docs 目录及其内容")
	}
	if !ExcludedRel("x/docs/y", []string{mustNorm(t, "./docs/")}) {
		t.Error("./docs/ 应归一为纯名称 docs 并匹配任意层级")
	}
	if !ExcludedRel("a/b/sub", []string{mustNorm(t, "a//./b")}) || ExcludedRel("x/a/b", []string{"a/b"}) {
		t.Error("a//./b 归一为相对路径 a/b 后只应排除根下 a/b 及其下级")
	}
	if ExcludedRel("tmp", []string{"../bad"}) {
		t.Error("非法规则不应命中任何目录")
	}
}

func TestListExcludingAndFilter(t *testing.T) {
	dir := t.TempDir()
	writeDoc(t, dir, "README.md", "根")
	writeDoc(t, dir, "tmp/a.md", "tmp根层")
	writeDoc(t, dir, "docs/tmp/b.md", "tmp嵌套")
	writeDoc(t, dir, "docs/draft/c.md", "草稿")
	writeDoc(t, dir, "docs/keep/d.md", "保留")
	writeDoc(t, dir, "node_modules/e.md", "内置忽略")

	got, err := docReader{}.ListExcluding(dir, []string{"tmp", "docs/draft"})
	if err != nil {
		t.Fatalf("ListExcluding: %v", err)
	}
	if want := []string{"README.md", "docs/keep/d.md"}; !reflect.DeepEqual(relsOf(got), want) {
		t.Fatalf("ListExcluding 结果 %v, want %v", relsOf(got), want)
	}

	// List 与 ListExcluding(nil) 一致，内置忽略仍生效。
	listPlain, err := NewDocs().List(dir)
	if err != nil {
		t.Fatal(err)
	}
	listExNil, err := docReader{}.ListExcluding(dir, nil)
	if err != nil || !reflect.DeepEqual(listPlain, listExNil) {
		t.Fatalf("List 应与 ListExcluding(nil) 一致：%v %v", listPlain, err)
	}
	if len(listPlain) != 5 {
		t.Errorf("不排除额外目录时应为 5 个文档，得到 %d", len(listPlain))
	}

	// FilterExcluded 与 ListExcluding 规则一致，兼容只填 Rel 的 Doc。
	fakeList := []Doc{
		{Rel: "README.md"},
		{Rel: "a/tmp/x.md"},
		{Rel: "docs/draft/y.md", Dir: "docs/draft"},
		{Rel: "docs/keep/z.md", Dir: "docs/keep"},
	}
	filtered := FilterExcluded(fakeList, []string{"tmp", "docs/draft"})
	if !reflect.DeepEqual(relsOf(filtered), []string{"README.md", "docs/keep/z.md"}) {
		t.Fatalf("FilterExcluded 结果异常：%v", relsOf(filtered))
	}
	if got := FilterExcluded(nil, []string{"tmp"}); len(got) != 0 {
		t.Errorf("空列表过滤仍应为空：%v", got)
	}
}

func TestListExcludingSkipsQuota(t *testing.T) {
	dir := t.TempDir()
	// 在按字典序排最前的被排除目录里写满 DocScanLimit 个文件；若未真正 SkipDir，正常文件会被挤出上限。
	exDir := filepath.Join(dir, "000-excluded")
	if err := os.MkdirAll(exDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < DocScanLimit; i++ {
		name := filepath.Join(exDir, fmt.Sprintf("f%04d.md", i))
		if err := os.WriteFile(name, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for i, rel := range []string{"keep/a.md", "keep/b.md", "keep/c.md"} {
		_ = i
		writeDoc(t, dir, rel, "保留")
	}
	got, err := docReader{}.ListExcluding(dir, []string{"000-excluded"})
	if err != nil {
		t.Fatalf("ListExcluding: %v", err)
	}
	if want := []string{"keep/a.md", "keep/b.md", "keep/c.md"}; !reflect.DeepEqual(relsOf(got), want) {
		t.Fatalf("被排除目录不应占用 DocScanLimit 配额，得到 %v", relsOf(got))
	}
	// ListWithExcludes 走生产实现的扩展接口时结果一致。
	viaHelper, err := ListWithExcludes(NewDocs(), dir, []string{"000-excluded"})
	if err != nil || !reflect.DeepEqual(viaHelper, got) {
		t.Fatalf("ListWithExcludes 扩展接口路径不一致：%v %v", viaHelper, err)
	}
}

type listOnlyReader struct {
	DocReader
	calls int
}

func (l *listOnlyReader) List(root string) ([]Doc, error) {
	l.calls++
	return l.DocReader.List(root)
}

func TestListWithExcludesFallback(t *testing.T) {
	dir := t.TempDir()
	writeDoc(t, dir, "keep/a.md", "a")
	writeDoc(t, dir, "skip/b.md", "b")
	base := NewDocs()
	fallback := &listOnlyReader{DocReader: base}
	got, err := ListWithExcludes(fallback, dir, []string{"skip"})
	if err != nil || fallback.calls != 1 {
		t.Fatalf("应回退调用 List：calls=%d err=%v", fallback.calls, err)
	}
	if !reflect.DeepEqual(relsOf(got), []string{"keep/a.md"}) {
		t.Fatalf("后过滤结果不对：%v", relsOf(got))
	}
}

// mustNorm 返回规范化后的规则，失败时终止测试。
func mustNorm(t *testing.T, raw string) string {
	t.Helper()
	got, err := NormalizeExcludeRule(raw)
	if err != nil {
		t.Fatalf("NormalizeExcludeRule(%q): %v", raw, err)
	}
	return got
}
