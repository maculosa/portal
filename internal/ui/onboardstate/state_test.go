// 文件：internal/ui/onboardstate/state_test.go
// 功能：引导步骤推进的纯函数测试。
// 作者：Portal
// 日期：2026-11-15

package onboardstate

import "testing"

// TestNextPrev 验证步骤推进 / 回退的边界。
func TestNextPrev(t *testing.T) {
	if got := Next(0); got != 1 {
		t.Errorf("Next(0) = %d，期望 1", got)
	}
	if got := Next(Steps - 1); got != Steps-1 {
		t.Errorf("最后一步 Next 应保持不变，得到 %d", got)
	}
	if got := Prev(1); got != 0 {
		t.Errorf("Prev(1) = %d，期望 0", got)
	}
	if got := Prev(0); got != 0 {
		t.Errorf("第一步 Prev 应保持不变，得到 %d", got)
	}
}

// TestIsLast 验证最后一步判断。
func TestIsLast(t *testing.T) {
	if IsLast(0) {
		t.Error("第一步不应是最后一步")
	}
	if !IsLast(Steps - 1) {
		t.Error("最后一步应被识别")
	}
	if !IsLast(Steps + 3) {
		t.Error("越界值也应按最后一步处理")
	}
}
