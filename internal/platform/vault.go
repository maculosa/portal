package platform

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"golang.org/x/crypto/argon2"
)

// 密码库错误。错误信息只使用固定文案，不拼接密码、主密码或库内条目。
var (
	ErrVaultNotExist      = errors.New("platform: vault file not found")
	ErrVaultFormat        = errors.New("platform: vault format invalid")
	ErrVaultAuth          = errors.New("platform: vault master password incorrect or file corrupted")
	ErrVaultLocked        = errors.New("platform: vault is locked")
	ErrVaultNotConfigured = errors.New("platform: vault is not configured")
)

// KDFParams 是密码库使用的 Argon2id 参数，随文件头保存。
type KDFParams struct {
	// Time 是迭代次数。
	Time uint32
	// MemoryKiB 是内存开销（KiB）。
	MemoryKiB uint32
	// Threads 是并行度。
	Threads uint8
}

// DefaultKDFParams 是生产环境使用的默认参数：64 MiB / 3 次 / 4 线程。
var DefaultKDFParams = KDFParams{Time: 3, MemoryKiB: 64 * 1024, Threads: 4}

const (
	// 文件格式版本：文件布局变化时递增。
	vaultFileVersion = 1
	// 明文条目结构版本：条目形状变化时递增。
	vaultEntryVersion = 1
	// vaultKDFArgon2id 是当前唯一支持的 KDF。
	vaultKDFArgon2id = 1

	vaultHeaderSize = 48
	vaultSaltSize   = 16
	vaultNonceSize  = 12
	vaultKeySize    = 32
	vaultTagSize    = 16

	// 读取时限制参数，防止恶意文件造成内存或 CPU 拒绝服务。
	vaultMinTime      = 1
	vaultMaxTime      = 10
	vaultMinMemoryKiB = 8 * 1024
	vaultMaxMemoryKiB = 1 << 20
	vaultMinThreads   = 1
	vaultMaxThreads   = 16

	// vaultMaxCiphertext 是密文长度上限（密码库预期只有几十 KB）。
	vaultMaxCiphertext = 8 << 20
)

// vaultMagic 是文件开头的 8 字节标识：PRTLVLT + 0x01。
var vaultMagic = [8]byte{'P', 'R', 'T', 'L', 'V', 'L', 'T', 1}

// vaultHeader 是解析后的文件头。
type vaultHeader struct {
	params KDFParams
	salt   [vaultSaltSize]byte
	nonce  [vaultNonceSize]byte
}

// vaultDoc 是加密前的明文结构。
type vaultDoc struct {
	Version int               `json:"version"`
	Entries map[string]string `json:"entries"`
}

// Vault 是一个密码库文件的运行时句柄。方法可被后台协程调用。
type Vault struct {
	mu      sync.Mutex
	path    string
	params  KDFParams
	salt    [vaultSaltSize]byte
	key     []byte
	entries map[string]string
	lastUse time.Time
}

// OpenVault 只读取并校验文件头，不派生密钥、不解密。
// 文件不存在返回 ErrVaultNotExist；格式或参数不合法返回 ErrVaultFormat。
func OpenVault(path string) (*Vault, error) {
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrVaultNotExist
		}
		return nil, fmt.Errorf("platform: open vault: %w", err)
	}
	defer f.Close()

	st, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("platform: stat vault: %w", err)
	}
	if st.Size() < vaultHeaderSize+vaultTagSize || st.Size() > vaultHeaderSize+vaultMaxCiphertext {
		return nil, ErrVaultFormat
	}
	raw := make([]byte, vaultHeaderSize)
	if _, err := io.ReadFull(f, raw); err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return nil, ErrVaultFormat
		}
		return nil, fmt.Errorf("platform: read vault header: %w", err)
	}
	h, err := parseVaultHeader(raw)
	if err != nil {
		return nil, err
	}
	return &Vault{path: path, params: h.params, salt: h.salt}, nil
}

// CreateVault 用 master 加密 entries 并原子落盘。params 允许测试使用低成本参数。
// 成功后返回已解锁的句柄。
func CreateVault(path, master string, entries map[string]string, params KDFParams) (*Vault, error) {
	if !validKDFParams(params) {
		return nil, ErrVaultFormat
	}
	salt := make([]byte, vaultSaltSize)
	if _, err := rand.Read(salt); err != nil {
		return nil, fmt.Errorf("platform: generate salt: %w", err)
	}
	key := deriveVaultKey(master, salt, params)
	copied := copyVaultEntries(entries)
	if err := writeVaultDoc(path, key, params, salt, copied); err != nil {
		wipeVaultBytes(key)
		return nil, err
	}
	v := &Vault{
		path:    path,
		params:  params,
		key:     key,
		entries: copied,
		lastUse: time.Now(),
	}
	copy(v.salt[:], salt)
	return v, nil
}

// Unlock 用主密码派生密钥并解密整个库。失败时不解密、不改变已有内存状态。
func (v *Vault) Unlock(master string) error {
	v.mu.Lock()
	defer v.mu.Unlock()

	data, err := os.ReadFile(v.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ErrVaultNotExist
		}
		return fmt.Errorf("platform: read vault: %w", err)
	}
	h, ciphertext, err := parseVault(data)
	if err != nil {
		return err
	}
	key := deriveVaultKey(master, h.salt[:], h.params)
	entries, err := openVaultEntries(key, h, ciphertext)
	if err != nil {
		wipeVaultBytes(key)
		return err
	}

	wipeVaultBytes(v.key)
	v.key = key
	v.entries = entries
	v.params = h.params
	v.salt = h.salt
	v.lastUse = time.Now()
	return nil
}

// Lock 丢弃派生密钥与内存中的条目；重复调用安全。
func (v *Vault) Lock() {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.dropKeyLocked()
}

// Locked 报告密码库是否处于锁定态。
func (v *Vault) Locked() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.key == nil
}

// LastUse 返回最近一次解锁 / 读取 / 写入的时间。
func (v *Vault) LastUse() time.Time {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.lastUse
}

// Get 返回 ref 对应的密码；锁定态返回 ErrVaultLocked，不存在返回 ErrNoSecret。
// 返回值是副本，调用方不应长期持有。
func (v *Vault) Get(ref string) (string, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.key == nil {
		return "", ErrVaultLocked
	}
	v.lastUse = time.Now()
	pwd, ok := v.entries[ref]
	if !ok {
		return "", ErrNoSecret
	}
	return pwd, nil
}

// Set 写入或更新 ref 的密码，并立即重新加密落盘。
func (v *Vault) Set(ref, password string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.key == nil {
		return ErrVaultLocked
	}
	next := make(map[string]string, len(v.entries)+1)
	for k, val := range v.entries {
		next[k] = val
	}
	next[ref] = password
	if err := writeVaultDoc(v.path, v.key, v.params, v.salt[:], next); err != nil {
		return err
	}
	v.entries = next
	v.lastUse = time.Now()
	return nil
}

// Delete 删除 ref 的密码并立即落盘；项不存在时是空操作。
func (v *Vault) Delete(ref string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.key == nil {
		return ErrVaultLocked
	}
	if _, ok := v.entries[ref]; !ok {
		v.lastUse = time.Now()
		return nil
	}
	next := make(map[string]string, len(v.entries))
	for k, val := range v.entries {
		if k != ref {
			next[k] = val
		}
	}
	if err := writeVaultDoc(v.path, v.key, v.params, v.salt[:], next); err != nil {
		return err
	}
	v.entries = next
	v.lastUse = time.Now()
	return nil
}

// Has 报告 ref 的密码是否存在；锁定态一律返回 false。
func (v *Vault) Has(ref string) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.key == nil {
		return false
	}
	_, ok := v.entries[ref]
	return ok
}

// Rekey 换主密码：新 salt、新 key、新 nonce，条目保留。需已解锁。
func (v *Vault) Rekey(master string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.key == nil {
		return ErrVaultLocked
	}
	salt := make([]byte, vaultSaltSize)
	if _, err := rand.Read(salt); err != nil {
		return fmt.Errorf("platform: generate salt: %w", err)
	}
	key := deriveVaultKey(master, salt, v.params)
	if err := writeVaultDoc(v.path, key, v.params, salt, v.entries); err != nil {
		wipeVaultBytes(key)
		return err
	}
	wipeVaultBytes(v.key)
	v.key = key
	copy(v.salt[:], salt)
	v.lastUse = time.Now()
	return nil
}

// VerifyVault 校验一份备份字节与主密码是否匹配；不落盘。
// 格式问题返回 ErrVaultFormat，认证失败返回 ErrVaultAuth。
func VerifyVault(data []byte, master string) error {
	h, ciphertext, err := parseVault(data)
	if err != nil {
		return err
	}
	key := deriveVaultKey(master, h.salt[:], h.params)
	defer wipeVaultBytes(key)
	_, err = openVaultEntries(key, h, ciphertext)
	return err
}

// ReplaceVaultFile 校验 data 是合法密码库文件后原子替换 path（权限 0600）。
// 用于从云端备份恢复密码库；调用方随后可用 OpenVault + Unlock 重新接管。
func ReplaceVaultFile(path string, data []byte) error {
	if _, _, err := parseVault(data); err != nil {
		return err
	}
	return writeVaultFile(path, data)
}

// parseVault 解析整份文件：文件头 + 密文。
func parseVault(data []byte) (vaultHeader, []byte, error) {
	h, err := parseVaultHeader(data)
	if err != nil {
		return h, nil, err
	}
	ciphertext := data[vaultHeaderSize:]
	if len(ciphertext) < vaultTagSize || len(ciphertext) > vaultMaxCiphertext {
		return h, nil, ErrVaultFormat
	}
	return h, ciphertext, nil
}

// parseVaultHeader 校验并解析前 48 字节。
func parseVaultHeader(raw []byte) (vaultHeader, error) {
	var h vaultHeader
	if len(raw) < vaultHeaderSize {
		return h, ErrVaultFormat
	}
	if !bytes.Equal(raw[:8], vaultMagic[:]) ||
		raw[8] != vaultFileVersion ||
		raw[9] != vaultKDFArgon2id ||
		raw[19] != 0 {
		return h, ErrVaultFormat
	}
	p := KDFParams{
		Time:      binary.LittleEndian.Uint32(raw[10:14]),
		MemoryKiB: binary.LittleEndian.Uint32(raw[14:18]),
		Threads:   raw[18],
	}
	if !validKDFParams(p) {
		return h, ErrVaultFormat
	}
	h.params = p
	copy(h.salt[:], raw[20:36])
	copy(h.nonce[:], raw[36:48])
	return h, nil
}

// encodeVaultHeader 按固定布局编码文件头；它同时是 AEAD 的附加认证数据。
func encodeVaultHeader(p KDFParams, salt, nonce []byte) []byte {
	h := make([]byte, vaultHeaderSize)
	copy(h[:8], vaultMagic[:])
	h[8] = vaultFileVersion
	h[9] = vaultKDFArgon2id
	binary.LittleEndian.PutUint32(h[10:14], p.Time)
	binary.LittleEndian.PutUint32(h[14:18], p.MemoryKiB)
	h[18] = p.Threads
	copy(h[20:36], salt)
	copy(h[36:48], nonce)
	return h
}

// validKDFParams 报告参数是否在允许范围内。
func validKDFParams(p KDFParams) bool {
	return p.Time >= vaultMinTime && p.Time <= vaultMaxTime &&
		p.MemoryKiB >= vaultMinMemoryKiB && p.MemoryKiB <= vaultMaxMemoryKiB &&
		p.Threads >= vaultMinThreads && p.Threads <= vaultMaxThreads
}

// deriveVaultKey 用 Argon2id 派生 32 字节密钥。
func deriveVaultKey(master string, salt []byte, p KDFParams) []byte {
	return argon2.IDKey([]byte(master), salt, p.Time, p.MemoryKiB, p.Threads, vaultKeySize)
}

// writeVaultDoc 加密 entries 并原子写入 path。新 nonce 每次生成。
func writeVaultDoc(path string, key []byte, p KDFParams, salt []byte, entries map[string]string) error {
	plain, err := marshalVaultDoc(entries)
	if err != nil {
		return err
	}
	defer wipeVaultBytes(plain)

	nonce := make([]byte, vaultNonceSize)
	if _, err := rand.Read(nonce); err != nil {
		return fmt.Errorf("platform: generate nonce: %w", err)
	}
	header := encodeVaultHeader(p, salt, nonce)
	ciphertext, err := sealVault(key, header, nonce, plain)
	if err != nil {
		return err
	}
	data := make([]byte, 0, len(header)+len(ciphertext))
	data = append(data, header...)
	data = append(data, ciphertext...)
	return writeVaultFile(path, data)
}

// marshalVaultDoc 把条目编码为明文 JSON；map 的键会被 encoding/json 排序。
func marshalVaultDoc(entries map[string]string) ([]byte, error) {
	if entries == nil {
		entries = map[string]string{}
	}
	return json.Marshal(vaultDoc{Version: vaultEntryVersion, Entries: entries})
}

// openVaultEntries 认证并解密整库，返回条目。明文缓冲区在返回前清零。
func openVaultEntries(key []byte, h vaultHeader, ciphertext []byte) (map[string]string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, ErrVaultFormat
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, ErrVaultFormat
	}
	header := encodeVaultHeader(h.params, h.salt[:], h.nonce[:])
	plain, err := gcm.Open(nil, h.nonce[:], ciphertext, header)
	if err != nil {
		return nil, ErrVaultAuth
	}
	defer wipeVaultBytes(plain)

	var doc vaultDoc
	if err := json.Unmarshal(plain, &doc); err != nil {
		return nil, ErrVaultFormat
	}
	if doc.Version != vaultEntryVersion {
		return nil, ErrVaultFormat
	}
	if doc.Entries == nil {
		doc.Entries = map[string]string{}
	}
	return doc.Entries, nil
}

// sealVault 用 AES-256-GCM 加密明文，header 作为附加认证数据。
func sealVault(key, header, nonce, plaintext []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, ErrVaultFormat
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, ErrVaultFormat
	}
	return gcm.Seal(nil, nonce, plaintext, header), nil
}

// copyVaultEntries 复制条目表，避免与调用方共享可变 map。
func copyVaultEntries(entries map[string]string) map[string]string {
	out := make(map[string]string, len(entries))
	for k, v := range entries {
		out[k] = v
	}
	return out
}

// dropKeyLocked 丢弃密钥与条目；调用方需持有 v.mu。
func (v *Vault) dropKeyLocked() {
	wipeVaultBytes(v.key)
	v.key = nil
	v.entries = nil
}

// wipeVaultBytes 尽力清零缓冲区。
func wipeVaultBytes(b []byte) {
	clear(b)
}

// writeVaultFile 以「同目录临时文件 + fsync + rename」原子写入，权限 0600。
// 失败时清理临时文件。
func writeVaultFile(path string, data []byte) (err error) {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".vault-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() {
		if err != nil {
			_ = os.Remove(tmpName) // 失败时清理残留，成功时 tmpName 已被 rename 走
		}
	}()

	if err = tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err = tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err = tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	if err = os.Rename(tmpName, path); err != nil {
		return err
	}
	// 已有文件可能权限更宽；收紧失败不影响写入结果。
	_ = os.Chmod(path, 0o600)
	if d, derr := os.Open(dir); derr == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}
