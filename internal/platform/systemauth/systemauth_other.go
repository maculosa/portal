//go:build !darwin

// 文件：systemauth_other.go
// 功能：非 macOS 平台的降级实现：电脑密码校验不受支持，隐藏书签门禁不可用。
// 作者：Portal
// 日期：2026-12-31

package systemauth

// unsupportedVerifier 在缺少系统认证接口的平台上恒返回不支持。
type unsupportedVerifier struct{}

// newPlatformVerifier 返回降级校验器。
func newPlatformVerifier() Verifier { return unsupportedVerifier{} }

// Verify 总是返回 ErrUnsupported，不接收任何密码。
func (unsupportedVerifier) Verify(string) error { return ErrUnsupported }

// Available 总是返回 false。
func (unsupportedVerifier) Available() bool { return false }
