//go:build linux

// 文件：secret_linux.go
// 功能：Linux 上的密码存储实现，调用 libsecret 的 secret-tool 读写系统钥匙串。
// 作者：Portal
// 日期：2026-11-15

package keychain

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// secretTool 是 libsecret 提供的命令行工具（Debian/Ubuntu 包名 libsecret-tools）。
const secretTool = "secret-tool"

// secretService 是钥匙串项的服务名；ref 作为 account 区分每一条凭据。
const secretService = "portal"

// keychain 是 SecretStore 的 Linux 实现：调用 secret-tool 访问 Secret Service
// （GNOME Keyring / KWallet 等）。bin 为空表示从 PATH 查找，测试注入假脚本。
type keychain struct {
	bin string
}

// newSecrets 返回 Linux 上的钥匙串实现。
func newSecrets() SecretStore { return &keychain{} }

// Available 报告 secret-tool 是否存在；缺失时密码功能回退到内置密码库。
func (k *keychain) Available() bool {
	if k.bin != "" {
		return true
	}
	_, err := exec.LookPath(secretTool)
	return err == nil
}

// Set 见 SecretStore 接口说明：密码经标准输入传给 secret-tool，不进入进程参数。
func (k *keychain) Set(ref, password string) error {
	cmd := exec.Command(k.toolPath(), "store", "--label=Portal",
		"service", secretService, "account", ref)
	cmd.Stdin = strings.NewReader(password)

	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return secretToolError(err, stderr.String())
	}
	return nil
}

// Get 见 SecretStore 接口说明：secret-tool 输出的末尾换行会被去掉。
func (k *keychain) Get(ref string) (string, error) {
	out, err := k.run("lookup", "service", secretService, "account", ref)
	if err != nil {
		if isNotFound(err) {
			return "", ErrNoSecret
		}
		return "", err
	}
	return strings.TrimRight(string(out), "\r\n"), nil
}

// Has 见 SecretStore 接口说明：用 lookup 判断是否存在；Secret Service 没有
// 逐项授权弹窗，因此读取本身不会打扰用户。
func (k *keychain) Has(ref string) bool {
	_, err := k.run("lookup", "service", secretService, "account", ref)
	return err == nil
}

// Delete 见 SecretStore 接口说明。
func (k *keychain) Delete(ref string) error {
	if _, err := k.run("clear", "service", secretService, "account", ref); err != nil && !isNotFound(err) {
		return err
	}
	return nil
}

// toolPath 返回 secret-tool 可执行文件路径。
func (k *keychain) toolPath() string {
	if k.bin == "" {
		return secretTool
	}
	return k.bin
}

// run 执行一条 secret-tool 子命令并返回标准输出；失败时把 stderr 并入错误。
func (k *keychain) run(args ...string) ([]byte, error) {
	cmd := exec.Command(k.toolPath(), args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err == nil {
		return out, nil
	}
	return nil, secretToolError(err, stderr.String())
}

// secretToolError 把执行错误与 stderr 合并成可读错误。
func secretToolError(err error, stderr string) error {
	if msg := strings.TrimSpace(stderr); msg != "" {
		return fmt.Errorf("secret-tool: %w: %s", err, msg)
	}
	return fmt.Errorf("secret-tool: %w", err)
}

// isNotFound 报告错误是否为「没有这一项」：secret-tool 在无匹配时以退出码 1 结束。
func isNotFound(err error) bool {
	var exit *exec.ExitError
	return errors.As(err, &exit) && exit.ExitCode() == 1
}
