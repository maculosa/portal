// 文件：state_test.go
// 功能：密码库状态包的纯函数测试：错误文案映射与自动锁定选项文案。
// 作者：Portal
// 日期：2026-11-15

package vaultstate

import (
	"errors"
	"testing"

	"cc.banmao.portal/portal/internal/platform/keychain"
)

// TestErrText 验证已知密码库错误映射为固定文案，未知错误原样返回。
func TestErrText(t *testing.T) {
	cases := map[error]string{
		keychain.ErrVaultAuth:          "主密码不正确或密码库文件已损坏",
		keychain.ErrVaultFormat:        "密码库文件格式不正确或版本不受支持",
		keychain.ErrVaultLocked:        "密码库已锁定，请先解锁",
		keychain.ErrVaultNotExist:      "密码库文件不存在",
		keychain.ErrVaultNotConfigured: "密码库尚未创建",
	}
	for err, want := range cases {
		if got := ErrText(err); got != want {
			t.Errorf("%v 的文案应为 %q，得到 %q", err, want, got)
		}
	}
	custom := errors.New("自定义错误")
	if got := ErrText(custom); got != "自定义错误" {
		t.Errorf("未知错误应原样返回，得到 %q", got)
	}
}

// TestAutoLockLabels 验证自动锁定选项文案与分钟数一一对应。
func TestAutoLockLabels(t *testing.T) {
	labels := AutoLockLabels()
	if len(labels) != len(AutoLockOptions) {
		t.Fatalf("选项数量应为 %d，得到 %d", len(AutoLockOptions), len(labels))
	}
	for i, minutes := range AutoLockOptions {
		if want := AutoLockLabel(minutes); labels[i] != want {
			t.Errorf("第 %d 项应为 %q，得到 %q", i, want, labels[i])
		}
	}
}
