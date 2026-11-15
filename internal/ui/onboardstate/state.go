// 文件：internal/ui/onboardstate/state.go
// 功能：首次使用引导窗口的常量与步骤推进逻辑；不持有界面、不读写存储。
// 作者：Portal
// 日期：2026-11-15

package onboardstate

// 引导窗口尺寸与步骤数。
const (
	WindowWidth  = 860 // 引导窗口宽度（DIP）
	WindowHeight = 600 // 引导窗口高度（DIP）
	Steps        = 5   // 引导步骤总数
	// 两栏布局：左侧插图区 + 右侧内容区。
	LeftWidth  = 380 // 左侧插图区宽度
	RightWidth = 442 // 860 - 左栏 380 - 左右边距(14*2) - 栏间缝(10)
)

// Next 返回下一步的序号；已在最后一步时保持不变。
//
// 参数：
//   - step：当前步骤（0 起始）。
//
// 返回：推进后的步骤序号。
func Next(step int) int {
	if step >= Steps-1 {
		return step
	}
	return step + 1
}

// Prev 返回上一步的序号；已在第一步时保持不变。
//
// 参数：
//   - step：当前步骤（0 起始）。
//
// 返回：回退后的步骤序号。
func Prev(step int) int {
	if step <= 0 {
		return 0
	}
	return step - 1
}

// IsLast 报告当前是否处于最后一步。
//
// 参数：
//   - step：当前步骤（0 起始）。
//
// 返回：最后一步时为 true。
func IsLast(step int) bool { return step >= Steps-1 }
