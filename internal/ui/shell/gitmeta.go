// 文件：gitmeta.go
// 功能：时间格式的展示文案：相对时间与绝对时间。分支 / 提交的业务归纳在
//       ui/pages/git/meta.go，这里只保留被文档页、Git 页共用的时间格式。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"fmt"
	"time"
)

// relativeTime 把时间显示为相对当前的中文描述；零值返回空串。
func relativeTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	switch d := time.Since(t); {
	case d < time.Minute:
		return "刚刚"
	case d < time.Hour:
		return fmt.Sprintf("%d 分钟前", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%d 小时前", int(d.Hours()))
	case d < 30*24*time.Hour:
		return fmt.Sprintf("%d 天前", int(d.Hours()/24))
	default:
		return t.Format("2006-01-02")
	}
}

// absoluteTime 返回详情面板使用的绝对时间。
func absoluteTime(t time.Time) string {
	if t.IsZero() {
		return "时间未知"
	}
	return t.Format("2006-01-02 15:04:05")
}
