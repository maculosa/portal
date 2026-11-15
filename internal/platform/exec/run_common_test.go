// 文件：run_common_test.go
// 功能：任务执行链路的跨平台单元测试（输出清洗与退出结果归纳）。
// 作者：Portal
// 日期：2026-11-15

package exec

import (
	"errors"
	"testing"
)

// TestCleanLine 验证输出清洗：ANSI 剥离与 \r 覆盖。
func TestCleanLine(t *testing.T) {
	cases := []struct{ in, want string }{
		{"\x1b[32mok\x1b[0m\n", "ok"},
		{"progress 10%\rprogress 100%\r\n", "progress 100%"},
		{"plain text\n", "plain text"},
		{"\x1b]8;;https://example.com\x07link\x1b]8;;\x07\n", "link"},
		{"", ""},
	}
	for _, tc := range cases {
		if got := cleanLine(tc.in); got != tc.want {
			t.Errorf("cleanLine(%q) = %q，期望 %q", tc.in, got, tc.want)
		}
	}
}

// TestExitResult 验证退出结果归纳：主动停止优先于退出码，普通错误归为 -1。
func TestExitResult(t *testing.T) {
	cases := []struct {
		name        string
		err         error
		stopped     bool
		wantCode    int
		wantStopped bool
	}{
		{"正常结束", nil, false, 0, false},
		{"主动停止", errors.New("killed"), true, -1, true},
		{"启动失败", errors.New("boom"), false, -1, false},
	}
	for _, tc := range cases {
		code, stopped := exitResult(tc.err, tc.stopped)
		if code != tc.wantCode || stopped != tc.wantStopped {
			t.Errorf("%s：exitResult = (%d, %v)，期望 (%d, %v)",
				tc.name, code, stopped, tc.wantCode, tc.wantStopped)
		}
	}
}
