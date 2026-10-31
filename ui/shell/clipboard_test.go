package shell

import (
	"sync"
	"testing"
	"time"
)

// fakeClipboard 是内存版剪贴板：记录当前文本与写入 / 清除次数，
// 供剪贴板守卫与复制流程的单元测试使用（不碰系统剪贴板）。
type fakeClipboard struct {
	mu     sync.Mutex
	text   string
	writes int
	clears int
}

// ReadText 返回当前文本。
func (f *fakeClipboard) ReadText() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.text
}

// WriteText 覆盖当前文本。
func (f *fakeClipboard) WriteText(text string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.text = text
	f.writes++
}

// Clear 清空文本。
func (f *fakeClipboard) Clear() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.text = ""
	f.clears++
}

// newGuardForTest 构造使用假剪贴板与长定时器的守卫；用例直接调用 expire，
// 不真正等待 30 秒。定时器在用例结束时清掉，避免遗留回调。
func newGuardForTest(t *testing.T) (*clipboardGuard, *fakeClipboard) {
	t.Helper()
	fc := &fakeClipboard{}
	g := newClipboardGuard(fc)
	g.after = time.Hour
	t.Cleanup(g.clearNow)
	return g, fc
}

// TestClipboardGuardExpiresUnchanged 验证到期时，内容仍是本次复制的文本则清空。
func TestClipboardGuardExpiresUnchanged(t *testing.T) {
	g, fc := newGuardForTest(t)
	g.copy("s3cret")
	if got := fc.ReadText(); got != "s3cret" {
		t.Fatalf("复制后剪贴板应为 s3cret，得到 %q", got)
	}

	seq := g.seq
	g.expire(seq)
	if got := fc.ReadText(); got != "" {
		t.Errorf("到期后应清空剪贴板，得到 %q", got)
	}
	if g.text != "" {
		t.Errorf("到期后不应再记录文本，得到 %q", g.text)
	}
}

// TestClipboardGuardKeepsUserContent 验证用户改过剪贴板后，到期不清除用户的内容。
func TestClipboardGuardKeepsUserContent(t *testing.T) {
	g, fc := newGuardForTest(t)
	g.copy("s3cret")
	fc.WriteText("用户新内容")

	g.expire(g.seq)
	if got := fc.ReadText(); got != "用户新内容" {
		t.Errorf("用户改过剪贴板后不应清除，得到 %q", got)
	}
	if g.text != "" {
		t.Errorf("内容已被用户替换，应停止跟踪，得到 %q", g.text)
	}
}

// TestClipboardGuardNewCopyResets 验证新复制替换旧记录：旧序号到期不生效，
// 新序号到期才清除。
func TestClipboardGuardNewCopyResets(t *testing.T) {
	g, fc := newGuardForTest(t)
	g.copy("first")
	first := g.seq
	g.copy("second")
	second := g.seq
	if first == second {
		t.Fatalf("每次复制应递增序号：%d → %d", first, second)
	}

	g.expire(first)
	if got := fc.ReadText(); got != "second" {
		t.Errorf("旧的到期回调不应清掉新内容，得到 %q", got)
	}
	g.expire(second)
	if got := fc.ReadText(); got != "" {
		t.Errorf("新序号到期应清空，得到 %q", got)
	}
}

// TestClipboardGuardClearNow 验证立即清除：内容仍是本次复制时清空，
// 被用户改过则保持原样；没有记录时不碰剪贴板。
func TestClipboardGuardClearNow(t *testing.T) {
	g, fc := newGuardForTest(t)

	g.copy("s3cret")
	g.clearNow()
	if got := fc.ReadText(); got != "" {
		t.Errorf("立即清除应清空本次复制的内容，得到 %q", got)
	}

	g.copy("s3cret")
	fc.WriteText("用户新内容")
	g.clearNow()
	if got := fc.ReadText(); got != "用户新内容" {
		t.Errorf("用户改过剪贴板时不应清除，得到 %q", got)
	}

	// 从未复制过：即便剪贴板里有内容也不动。
	g.clearNow()
	fc.WriteText("既有内容")
	g.clearNow()
	if got := fc.ReadText(); got != "既有内容" {
		t.Errorf("没有记录时不应碰剪贴板，得到 %q", got)
	}
}

// TestClipboardGuardStaleExpireAfterClear 验证立即清除后，旧的到期回调失效。
func TestClipboardGuardStaleExpireAfterClear(t *testing.T) {
	g, fc := newGuardForTest(t)
	g.copy("s3cret")
	seq := g.seq
	g.clearNow()
	fc.WriteText("之后的内容")

	g.expire(seq)
	if got := fc.ReadText(); got != "之后的内容" {
		t.Errorf("清除后的旧回调不应再碰剪贴板，得到 %q", got)
	}
}
