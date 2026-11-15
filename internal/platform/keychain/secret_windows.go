//go:build windows

// 文件：secret_windows.go
// 功能：Windows 上的密码存储实现：用 DPAPI（当前用户范围）加密后落盘到用户配置目录。
// 作者：Portal
// 日期：2026-11-15

package keychain

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

// cryptProtectUIFobidden 对应 CRYPTPROTECT_UI_FORBIDDEN：加密 / 解密失败时不弹窗，
// 保证后台协程调用不会被系统对话框阻塞。
const cryptProtectUIFobidden = 1

// 目录与文件布局：每条凭据一个文件，文件名是引用名的 SHA-256（避免冒号等非法字符）。
const (
	secretsDirName = "secrets"
	secretFileExt  = ".bin"
)

var (
	crypt32                = windows.NewLazySystemDLL("crypt32.dll")
	kernel32               = windows.NewLazySystemDLL("kernel32.dll")
	procCryptProtectData   = crypt32.NewProc("CryptProtectData")
	procCryptUnprotectData = crypt32.NewProc("CryptUnprotectData")
	procLocalFree          = kernel32.NewProc("LocalFree")
)

// dataBlob 对应 Win32 的 DATA_BLOB。
type dataBlob struct {
	cbData uint32
	pbData *byte
}

// keychain 是 SecretStore 的 Windows 实现。
// 密码经 DPAPI 加密后写入 %AppData%\Portal\secrets，只有同一 Windows 用户能解密。
type keychain struct {
	dir string // 凭据文件目录；空表示当前环境拿不到配置目录，视为不可用
}

// newSecrets 返回 Windows 上的 DPAPI 实现。
func newSecrets() SecretStore {
	dir, err := secretsDir()
	if err != nil {
		return &keychain{}
	}
	return &keychain{dir: dir}
}

// secretsDir 返回凭据文件目录：%AppData%\Portal\secrets。
func secretsDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "Portal", secretsDirName), nil
}

// Available 见 SecretStore 接口说明。
func (k *keychain) Available() bool { return k.dir != "" }

// Set 见 SecretStore 接口说明：密码经 DPAPI 加密后原子写入，不落明文。
func (k *keychain) Set(ref, password string) error {
	if !k.Available() {
		return ErrUnsupported
	}
	blob, err := dpapiProtect([]byte(password))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(k.dir, 0o700); err != nil {
		return fmt.Errorf("创建凭据目录失败：%w", err)
	}
	path := k.path(ref)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, blob, 0o600); err != nil {
		return fmt.Errorf("写入凭据失败：%w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("写入凭据失败：%w", err)
	}
	return nil
}

// Get 见 SecretStore 接口说明：读取并解密；文件不存在时返回 ErrNoSecret。
func (k *keychain) Get(ref string) (string, error) {
	if !k.Available() {
		return "", ErrUnsupported
	}
	blob, err := os.ReadFile(k.path(ref))
	if errors.Is(err, fs.ErrNotExist) {
		return "", ErrNoSecret
	}
	if err != nil {
		return "", fmt.Errorf("读取凭据失败：%w", err)
	}
	plain, err := dpapiUnprotect(blob)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

// Has 见 SecretStore 接口说明：只判断文件是否存在，不解密。
func (k *keychain) Has(ref string) bool {
	if !k.Available() {
		return false
	}
	if _, err := os.Stat(k.path(ref)); err != nil {
		return false
	}
	return true
}

// Delete 见 SecretStore 接口说明：文件不存在时返回 nil（幂等）。
func (k *keychain) Delete(ref string) error {
	if !k.Available() {
		return ErrUnsupported
	}
	if err := os.Remove(k.path(ref)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("删除凭据失败：%w", err)
	}
	return nil
}

// path 返回引用名对应的凭据文件路径。
func (k *keychain) path(ref string) string {
	sum := sha256.Sum256([]byte(ref))
	return filepath.Join(k.dir, hex.EncodeToString(sum[:])+secretFileExt)
}

// dpapiProtect 用当前用户的 DPAPI 主密钥加密数据。
//
// 参数：
//   - plain：待加密的明文。
//
// 返回：加密后的数据；Win32 调用失败时返回错误。
func dpapiProtect(plain []byte) ([]byte, error) {
	in := newBlob(plain)
	var out dataBlob
	ok, _, callErr := procCryptProtectData.Call(
		uintptr(unsafe.Pointer(in)),
		0, // 描述文本
		0, // 附加熵
		0, // 保留参数
		0, // 提示结构
		cryptProtectUIFobidden,
		uintptr(unsafe.Pointer(&out)),
	)
	if ok == 0 {
		return nil, fmt.Errorf("DPAPI 加密失败：%w", callErr)
	}
	defer procLocalFree.Call(uintptr(unsafe.Pointer(out.pbData)))
	return copyBlob(out), nil
}

// dpapiUnprotect 用当前用户的 DPAPI 主密钥解密数据。
//
// 参数：
//   - blob：dpapiProtect 产生的密文。
//
// 返回：解密后的明文；数据损坏或换了 Windows 用户时返回错误。
func dpapiUnprotect(blob []byte) ([]byte, error) {
	in := newBlob(blob)
	var out dataBlob
	ok, _, callErr := procCryptUnprotectData.Call(
		uintptr(unsafe.Pointer(in)),
		0,
		0,
		0,
		0,
		cryptProtectUIFobidden,
		uintptr(unsafe.Pointer(&out)),
	)
	if ok == 0 {
		return nil, fmt.Errorf("DPAPI 解密失败：%w", callErr)
	}
	defer procLocalFree.Call(uintptr(unsafe.Pointer(out.pbData)))
	return copyBlob(out), nil
}

// newBlob 把 Go 切片包装成 DATA_BLOB；空切片返回零值，避免取 &data[0] 越界。
func newBlob(data []byte) *dataBlob {
	if len(data) == 0 {
		return &dataBlob{}
	}
	return &dataBlob{cbData: uint32(len(data)), pbData: &data[0]}
}

// copyBlob 复制 Win32 分配的内存到 Go 切片；调用方负责随后 LocalFree。
func copyBlob(b dataBlob) []byte {
	if b.cbData == 0 || b.pbData == nil {
		return nil
	}
	out := make([]byte, b.cbData)
	copy(out, unsafe.Slice(b.pbData, b.cbData))
	return out
}
