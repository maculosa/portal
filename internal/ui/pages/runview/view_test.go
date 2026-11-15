// 文件：view_test.go
// 功能：运行视图纯函数的单元测试（耗时格式化）。
// 作者：Portal
// 日期：2026-11-15

package runview

import (
	"testing"
	"time"
)

// TestElapsedText 验证耗时文案的格式化。
func TestElapsedText(t *testing.T) {
	cases := []struct {
		in   int64 // 毫秒
		want string
	}{
		{400, "0.4s"},
		{12_000, "12s"},
		{200_500, "3m20s"},
	}
	for _, c := range cases {
		if got := ElapsedText(time.Duration(c.in) * time.Millisecond); got != c.want {
			t.Errorf("ElapsedText(%dms) = %q，期望 %q", c.in, got, c.want)
		}
	}
}
