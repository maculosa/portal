// 文件：internal/ui/onboardstate/controller_test.go
// 功能：验证引导控制器的步骤推进、重绘与窗口关闭委托。
// 作者：Portal
// 日期：2026-12-05

package onboardstate

import "testing"

// fakeWindow 记录控制器发起的窗口操作。
type fakeWindow struct {
	closes      int // Close 调用次数
	invalidates int // Invalidate 调用次数
}

func (w *fakeWindow) Close()      { w.closes++ }
func (w *fakeWindow) Invalidate() { w.invalidates++ }

// TestControllerStep 验证控制器持有步骤，并保留上一步 / 下一步边界。
func TestControllerStep(t *testing.T) {
	c := NewController()
	if c.Step() != 0 {
		t.Fatalf("初始步骤 = %d，期望 0", c.Step())
	}
	if got := c.Next(); got != 1 || c.Step() != 1 {
		t.Fatalf("Next = %d，当前步骤 = %d，期望 1", got, c.Step())
	}
	c.Prev()
	if c.Step() != 0 {
		t.Fatalf("Prev 后步骤 = %d，期望 0", c.Step())
	}
	c.Prev()
	if c.Step() != 0 {
		t.Fatalf("第一步继续 Prev 应保持 0，得到 %d", c.Step())
	}
	c.Reset()
	for i := 0; i < Steps; i++ {
		c.Next()
	}
	if !c.IsLast() || c.Step() != Steps-1 {
		t.Fatalf("多次 Next 后应停在最后一步，得到 %d", c.Step())
	}
	c.Reset()
	if c.IsLast() || c.Step() != 0 {
		t.Fatalf("Reset 后应回到第一步，得到 %d", c.Step())
	}
}

// TestControllerWindow 验证窗口引用只负责关闭与重绘，解绑后不再调用。
func TestControllerWindow(t *testing.T) {
	c := NewController()
	c.Close()
	c.Invalidate() // 未绑定窗口时不应 panic。

	w := &fakeWindow{}
	c.Bind(w)
	c.Invalidate()
	c.Close()
	if w.invalidates != 1 || w.closes != 1 {
		t.Fatalf("窗口调用 = invalidate %d、close %d，期望各 1", w.invalidates, w.closes)
	}
	c.Unbind()
	c.Invalidate()
	c.Close()
	if w.invalidates != 1 || w.closes != 1 {
		t.Fatalf("解绑后不应再调用窗口：invalidate %d、close %d", w.invalidates, w.closes)
	}
}
