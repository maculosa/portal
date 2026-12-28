// 文件：exclude_qa_test.go
// 功能：独立质量验收补充测试：相邻目录/前缀不误伤、WalkDir 跳过与后过滤一致性、根目录文件与大小写边界。
// 作者：石可验（QA）
// 日期：2026-12-28

package docs

import (
	"reflect"
	"testing"
)

func TestQAExcludeAdjacentPrefixAndFilterParity(t *testing.T) {
	dir := t.TempDir()
	for _, rel := range []string{
		"README.md",
		"docs/a.md",
		"docs/sub/b.md",
		"docs2/c.md",
		"a/b/d.md",
		"a/bc/e.md",
		"x/a/b/f.md",
		"x/docs/g.md",
	} {
		writeDoc(t, dir, rel, rel)
	}
	rules := []string{"docs", "a/b"}

	gotSkip, err := docReader{}.ListExcluding(dir, rules)
	if err != nil {
		t.Fatalf("ListExcluding: %v", err)
	}
	plain, err := docReader{}.List(dir)
	if err != nil {
		t.Fatal(err)
	}
	gotFilter := FilterExcluded(plain, rules)
	if !reflect.DeepEqual(gotSkip, gotFilter) {
		t.Fatalf("WalkDir SkipDir 与后过滤结果不一致：skip=%v filter=%v", relsOf(gotSkip), relsOf(gotFilter))
	}
	want := []string{"README.md", "a/bc/e.md", "docs2/c.md", "x/a/b/f.md"}
	if !reflect.DeepEqual(relsOf(gotSkip), want) {
		t.Fatalf("排除规则误伤相邻目录或漏排嵌套同名目录：got=%v want=%v", relsOf(gotSkip), want)
	}

	// 纯路径规则 docs/a 只排根下 docs/a，不误伤其他层级或前缀。
	if ExcludedRel("docs/a2", []string{"docs/a"}) || ExcludedRel("z/docs/a", []string{"docs/a"}) {
		t.Error("路径规则 docs/a 不应匹配前缀目录 docs/a2 或非根下 x/docs/a")
	}
	// 含点但非 .. 段的名称合法且精确匹配。
	norm, err := NormalizeExcludeRule("foo..bar")
	if err != nil || norm != "foo..bar" || !ExcludedRel("foo..bar", []string{norm}) {
		t.Fatalf("foo..bar 不应被当作 .. 拒绝：norm=%q err=%v", norm, err)
	}
}

func TestQAExcludeRootFilesCaseAndBackslash(t *testing.T) {
	// 根目录下的文件 Dir 为空串：纯目录规则与含斜杠规则都不应误伤根文件本身。
	rootFile := Doc{Rel: "README.md", Dir: ""}
	if ExcludedRel(docDir(rootFile), []string{"docs", "README.md", "./docs/"}) {
		t.Error("根目录文件不属于任何被排除子目录，不应被排除")
	}
	// 大小写敏感：Docs 规则不命中 docs 目录（与内置忽略目录大小写敏感一致）。
	if ExcludedRel("docs", []string{"Docs"}) {
		t.Error("大小写不同的目录名不应匹配（大小写敏感）")
	}
	// 反斜杠输入规则与反斜杠分隔的 relDir 均归一。
	norm, err := NormalizeExcludeRule(`.\a\b\`)
	if err != nil || norm != "a/b" {
		t.Fatalf(`NormalizeExcludeRule(".\a\b\") = %q, %v`, norm, err)
	}
	if !ExcludedRel(`x\a\b`, []string{norm}) && ExcludedRel(`x\a\b`, []string{"a/b"}) {
		t.Fatal("路径规则 a/b 只匹配根下路径，不应匹配 x/a/b")
	}
	if !ExcludedRel(`a\b\c`, []string{norm}) {
		t.Error("反斜杠 relDir 应归一为斜杠后命中 a/b")
	}
}
