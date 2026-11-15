package keychain

import (
	"errors"
	"runtime"
)

// ErrNoSecret 表示钥匙串里没有这一项。
var ErrNoSecret = errors.New("platform: secret not found")

// ErrUnsupported 表示当前平台的钥匙串不支持该操作。
var ErrUnsupported = errors.New("platform: secret store unsupported")

// SecretStore 读写系统钥匙串里的密码；Portal 自己的数据文件不落盘任何密码。
type SecretStore interface {
	// Available 报告当前平台是否支持钥匙串读写；不支持时其余方法返回 ErrUnsupported。
	Available() bool
	// Set 写入或更新 ref 对应的密码。
	Set(ref, password string) error
	// Get 返回 ref 对应的密码；没有这一项时返回 ErrNoSecret。
	Get(ref string) (string, error)
	// Has 报告 ref 对应的密码是否存在（不读取密码值，避免触发系统授权）。
	Has(ref string) bool
	// Delete 删除 ref 对应的密码；项不存在时返回 nil（幂等）。
	Delete(ref string) error
}

// NewSecrets 返回系统钥匙串实现（macOS 调用 security 命令，Linux 调用 secret-tool，
// Windows 使用 DPAPI 加密后落盘到用户配置目录）。
func NewSecrets() SecretStore { return newSecrets() }

// StoreName 返回当前平台「密码存放位置」的用户可见名称。
// macOS 与 Linux 使用系统钥匙串；Windows 没有钥匙串概念，使用 DPAPI 加密的凭据文件。
func StoreName() string {
	if runtime.GOOS == "windows" {
		return "系统凭据存储"
	}
	return "系统钥匙串"
}
