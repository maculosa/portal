//go:build !darwin && !linux && !windows

package keychain

// keychain 在不支持的平台上直接报错，保证其他平台仍能编译与启动。
type keychain struct{}

// newSecrets 返回不支持的钥匙串实现。
func newSecrets() SecretStore { return &keychain{} }

// Available 见 SecretStore 接口说明。
func (k *keychain) Available() bool { return false }

// Set 在不支持的平台上返回 ErrUnsupported。
func (k *keychain) Set(string, string) error { return ErrUnsupported }

// Get 在不支持的平台上返回 ErrUnsupported。
func (k *keychain) Get(string) (string, error) { return "", ErrUnsupported }

// Has 在不支持的平台上返回 false。
func (k *keychain) Has(string) bool { return false }

// Delete 在不支持的平台上返回 ErrUnsupported。
func (k *keychain) Delete(string) error { return ErrUnsupported }
