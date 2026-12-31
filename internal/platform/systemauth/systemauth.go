// 文件：systemauth.go
// 功能：定义操作系统账户密码校验能力（隐藏书签的电脑密码门禁）的公共契约与错误。
//
//	实际校验按平台实现：macOS 走 dscl 本地账户认证，其余平台一律降级为不支持。
//
// 作者：Portal
// 日期：2026-12-31
package systemauth

import (
	"errors"
	"strings"
)

// 校验结果错误。错误信息只使用固定文案，不拼接密码或系统输出。
var (
	// ErrWrongPassword 表示输入的密码与该电脑当前登录账户的密码不一致。
	ErrWrongPassword = errors.New("platform: 电脑密码不正确")
	// ErrUnsupported 表示当前平台不支持校验电脑密码（门禁降级为不可用）。
	ErrUnsupported = errors.New("platform: 当前平台不支持校验电脑密码")
	// ErrUnavailable 表示校验所需的系统能力暂不可用（如账户名取不到、命令不存在）。
	ErrUnavailable = errors.New("platform: 暂时无法校验电脑密码")
)

// Verifier 是电脑密码校验器：验证输入密码能否解锁当前登录账户。
type Verifier interface {
	// Verify 校验 password 是否等于当前登录账户的密码。
	// 空密码直接返回 ErrWrongPassword，不调用系统命令。
	Verify(password string) error
	// Available 报告当前环境是否支持校验（false 时界面应提示不支持）。
	Available() bool
}

// NewVerifier 返回当前平台的电脑密码校验器。
//
// 返回：macOS 为系统认证实现；其他平台为恒返回 ErrUnsupported 的降级实现。
func NewVerifier() Verifier {
	return newPlatformVerifier()
}

// normalizePassword 拒绝空密码与含 NUL 的输入：二者都不可能成为有效密码。
// dscl 以参数方式接收密码，NUL 无法传入命令行。
func normalizePassword(password string) error {
	if password == "" || strings.ContainsRune(password, 0) {
		return ErrWrongPassword
	}
	return nil
}
