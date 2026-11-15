// 文件：internal/ui/pages/onboard/types.go
// 功能：引导视图的按钮描述类型。
// 作者：Portal
// 日期：2026-11-15

package onboard

import (
	"github.com/egoist/mygo/ui"
)

// Button 描述引导视图上的一个「图标 + 文字」按钮。
type Button struct {
	Icon    *ui.SVG // 左侧图标，必填
	Text    string  // 可见文字
	Label   string  // 无障碍名，空时用 Text
	Meaning string  // 气泡里的含义说明，空时用 Text
	Primary bool    // 是否主色按钮
}
