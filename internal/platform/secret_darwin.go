//go:build darwin

package platform

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// keychainService 是钥匙串项的服务名；ref 作为 account 区分每一条凭据。
const keychainService = "portal"

// errSecItemNotFound 是 security 在「项不存在」时的退出码。
const errSecItemNotFound = 44

// keychain 是 SecretStore 的 macOS 实现：调用系统 security 命令。
type keychain struct {
	bin string // security 可执行文件路径；空表示 /usr/bin/security（测试注入假脚本）
}

// newSecrets 返回 macOS 上的钥匙串实现。
func newSecrets() SecretStore { return &keychain{} }

// Available 见 SecretStore 接口说明。
func (k *keychain) Available() bool { return true }

// Set 见 SecretStore 接口说明：密码经 -w 传入（写入瞬间会出现在本机进程参数里，
// 这是 security 命令行的固有行为，设计已确认接受）。
func (k *keychain) Set(ref, password string) error {
	_, err := k.run("add-generic-password", "-U", "-s", keychainService, "-a", ref, "-w", password)
	return err
}

// Get 见 SecretStore 接口说明：security 输出的末尾换行会被去掉。
func (k *keychain) Get(ref string) (string, error) {
	out, err := k.run("find-generic-password", "-s", keychainService, "-a", ref, "-w")
	if err != nil {
		if isNotFound(err) {
			return "", ErrNoSecret
		}
		return "", err
	}
	return strings.TrimRight(string(out), "\r\n"), nil
}

// Has 见 SecretStore 接口说明：只用 find 查询元数据（不带 -w），不读取密码值，
// 因此不会触发系统授权弹窗；项不存在时返回 false。
func (k *keychain) Has(ref string) bool {
	_, err := k.run("find-generic-password", "-s", keychainService, "-a", ref)
	return err == nil
}

// Delete 见 SecretStore 接口说明。
func (k *keychain) Delete(ref string) error {
	if _, err := k.run("delete-generic-password", "-s", keychainService, "-a", ref); err != nil && !isNotFound(err) {
		return err
	}
	return nil
}

// securityPath 返回 security 可执行文件路径。
func (k *keychain) securityPath() string {
	if k.bin == "" {
		return "/usr/bin/security"
	}
	return k.bin
}

// run 执行一条 security 子命令并返回标准输出；失败时把 stderr 并入错误。
func (k *keychain) run(args ...string) ([]byte, error) {
	cmd := exec.Command(k.securityPath(), args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err == nil {
		return out, nil
	}
	if msg := strings.TrimSpace(stderr.String()); msg != "" {
		return nil, fmt.Errorf("security: %w: %s", err, msg)
	}
	return nil, fmt.Errorf("security: %w", err)
}

// isNotFound 报告错误是否为钥匙串里没有这一项（errSecItemNotFound）。
func isNotFound(err error) bool {
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == errSecItemNotFound {
		return true
	}
	return strings.Contains(err.Error(), "could not be found")
}
