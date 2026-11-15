// 文件：history_test.go
// 功能：任务运行历史纯函数的单元测试。
// 作者：Portal
// 日期：2026-11-15

package tasks

import (
	"testing"

	"cc.banmao.portal/portal/internal/domain"
)

// TestAttemptText 验证历史记录里的尝试序号文案。
func TestAttemptText(t *testing.T) {
	if got := attemptText(domain.RunRecord{Attempt: 1}); got != "" {
		t.Errorf("首次运行不应显示尝试序号，实际 %q", got)
	}
	if got := attemptText(domain.RunRecord{Attempt: 3}); got != "第 3 次尝试" {
		t.Errorf("重试序号文案异常：%q", got)
	}
}
