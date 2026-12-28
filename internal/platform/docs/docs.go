package docs

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// 文档扫描与读写的上限。
const (
	docSizeLimit = 1 << 20 // 单个 Markdown 文件可读写的字节上限（1 MiB）
	// DocScanLimit 是单次扫描返回的文件数上限。
	// List 返回的数量等于它即表示被截断，调用方据此提示。
	DocScanLimit = 2000
)

// ErrDocTooLarge 表示文件超过了可读写的上限。
var ErrDocTooLarge = errors.New("platform: 文档超过大小上限")

// ErrDocChanged 表示文件在打开之后被外部修改过。
var ErrDocChanged = errors.New("platform: 文档已被外部修改")

// docIgnoreDirs 是扫描时跳过的目录名；另有「以 . 开头」的统一规则。
var docIgnoreDirs = map[string]bool{
	"node_modules": true,
	"vendor":       true,
	"dist":         true,
	"build":        true,
	"target":       true,
	"Pods":         true,
	"DerivedData":  true,
	"__pycache__":  true,
}

// Doc 是项目里的一个 Markdown 文件（扫描结果，不含内容）。
type Doc struct {
	// Rel 是相对项目根的路径，斜杠分隔，如 docs/phase1-design.md。
	Rel string
	// Name 是文件名，如 phase1-design.md。
	Name string
	// Dir 是相对目录（斜杠分隔），根目录为空串。
	Dir string
	// Size 是文件字节数。
	Size int64
	// ModTime 是最后修改时间。
	ModTime time.Time
}

// DocStamp 是文件在磁盘上的指纹，用作保存前的冲突基线。
type DocStamp struct {
	// Size 是文件字节数。
	Size int64
	// ModTime 是最后修改时间。
	ModTime time.Time
}

// DocFile 是读到的文件内容与它的指纹。
type DocFile struct {
	// Content 是文件文本。
	Content string
	// Stamp 是读入时的磁盘指纹。
	Stamp DocStamp
}

// DocReader 扫描与读写项目里的 Markdown 文件。
// 路径参数一律是相对项目根的斜杠路径（与 Doc.Rel 一致）。
type DocReader interface {
	// List 递归扫描 root 下的 .md/.markdown，按相对路径升序返回。
	// 跳过隐藏目录与 docIgnoreDirs，不跟随符号链接；
	// 最多返回 DocScanLimit 个（调用方以「数量等于上限」判断被截断）。
	// 只有 root 本身不可读时返回错误，单个子目录出错只跳过它。
	List(root string) ([]Doc, error)
	// Read 读取 root/rel：文件不存在时返回 os.ErrNotExist，
	// 超过 docSizeLimit 时返回 ErrDocTooLarge。
	Read(root, rel string) (DocFile, error)
	// Write 在 base 与磁盘当前指纹一致时写入 text，并返回写入后的新指纹
	// （供调用方刷新基线）；不一致返回 ErrDocChanged，
	// 超过 docSizeLimit 返回 ErrDocTooLarge。
	// 写入是原子的（临时文件 + 改名），失败时磁盘保持原样。
	Write(root, rel, text string, base DocStamp) (DocStamp, error)
	// WriteForce 忽略冲突直接写入（用户在冲突提示中选择「覆盖」），
	// 同样返回写入后的新指纹。
	WriteForce(root, rel, text string) (DocStamp, error)
}

// docReader 是 DocReader 的生产实现，直接用文件系统。
type docReader struct{}

// NewDocs 返回读写真实文件的 DocReader。
func NewDocs() DocReader { return docReader{} }

// List 实现 DocReader，等价于 ListExcluding(root, nil)。
func (d docReader) List(root string) ([]Doc, error) {
	return d.ListExcluding(root, nil)
}

// ListExcluding 在 List 的基础上叠加额外排除目录规则：被排除目录直接以 fs.SkipDir 跳过，
// 不占用 DocScanLimit 配额；内置忽略目录与以 . 开头的目录始终跳过。
//
// 参数：
//   - root：项目根目录路径；
//   - excludes：额外排除目录规则（目录名或相对根目录路径）。
//
// 返回：按相对路径升序排列的 Markdown 文件列表；root 不可读时返回错误。
func (docReader) ListExcluding(root string, excludes []string) ([]Doc, error) {
	var out []Doc
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if path == root {
				return err // 根目录不可读：整次扫描失败
			}
			if d != nil && d.IsDir() {
				return fs.SkipDir // 子目录不可读：跳过它，继续扫描
			}
			return nil
		}
		if path != root && d.IsDir() {
			name := d.Name()
			if strings.HasPrefix(name, ".") || docIgnoreDirs[name] {
				return fs.SkipDir
			}
			if len(excludes) > 0 {
				if rel, relErr := filepath.Rel(root, path); relErr == nil &&
					ExcludedRel(filepath.ToSlash(rel), excludes) {
					return fs.SkipDir
				}
			}
			return nil
		}
		// 只收普通文件：目录符号链接与文件符号链接都不跟随。
		if !d.Type().IsRegular() || !isMarkdownName(d.Name()) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil // 读不到元信息就跳过这一项
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return nil
		}
		out = append(out, newDoc(filepath.ToSlash(rel), info))
		if len(out) >= DocScanLimit {
			return fs.SkipAll
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Rel < out[j].Rel })
	return out, nil
}

// newDoc 由相对路径与文件元信息构造 Doc。
func newDoc(rel string, info fs.FileInfo) Doc {
	dir := filepath.ToSlash(filepath.Dir(rel))
	if dir == "." {
		dir = "" // 根目录下的文件没有所属目录
	}
	return Doc{Rel: rel, Name: filepath.Base(rel), Dir: dir, Size: info.Size(), ModTime: info.ModTime()}
}

// isMarkdownName 报告文件名是否是 Markdown（扩展名大小写不敏感）。
func isMarkdownName(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".md", ".markdown":
		return true
	}
	return false
}

// Read 实现 DocReader。
func (docReader) Read(root, rel string) (DocFile, error) {
	path := docPath(root, rel)
	info, err := os.Stat(path)
	if err != nil {
		return DocFile{}, err // 包含 os.ErrNotExist
	}
	if info.IsDir() {
		return DocFile{}, fmt.Errorf("platform: %s 不是文件", rel)
	}
	if info.Size() > docSizeLimit {
		return DocFile{}, ErrDocTooLarge
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return DocFile{}, err
	}
	return DocFile{Content: string(data), Stamp: stampOf(info)}, nil
}

// Write 实现 DocReader。
func (docReader) Write(root, rel, text string, base DocStamp) (DocStamp, error) {
	path := docPath(root, rel)
	info, err := os.Stat(path)
	if err != nil {
		return DocStamp{}, err
	}
	if !sameStamp(stampOf(info), base) {
		return DocStamp{}, ErrDocChanged
	}
	return writeDocAtomic(path, text, info.Mode().Perm())
}

// WriteForce 实现 DocReader。
func (docReader) WriteForce(root, rel, text string) (DocStamp, error) {
	path := docPath(root, rel)
	mode := fs.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm() // 文件已被删掉时按默认权限创建
	}
	return writeDocAtomic(path, text, mode)
}

// writeDocAtomic 原子写入文本：同目录建临时文件，写完改名覆盖，并保持原文件权限。
// 返回写入后的磁盘指纹。
func writeDocAtomic(path, text string, mode fs.FileMode) (stamp DocStamp, err error) {
	if int64(len(text)) > docSizeLimit {
		return DocStamp{}, ErrDocTooLarge
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".portal-doc-*.tmp")
	if err != nil {
		return DocStamp{}, err
	}
	name := tmp.Name()
	defer func() {
		if err != nil {
			_ = os.Remove(name) // 失败时清理残留，成功时已被改名走
		}
	}()
	if err = tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		return DocStamp{}, err
	}
	if _, err = tmp.WriteString(text); err != nil {
		_ = tmp.Close()
		return DocStamp{}, err
	}
	if err = tmp.Close(); err != nil {
		return DocStamp{}, err
	}
	if err = os.Rename(name, path); err != nil {
		return DocStamp{}, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return DocStamp{}, err
	}
	return stampOf(info), nil
}

// docPath 把相对路径拼成绝对路径。
func docPath(root, rel string) string {
	return filepath.Join(root, filepath.FromSlash(rel))
}

// stampOf 取文件元信息的指纹。
func stampOf(info fs.FileInfo) DocStamp {
	return DocStamp{Size: info.Size(), ModTime: info.ModTime()}
}

// sameStamp 报告两个指纹是否一致（大小与修改时间都相同）。
func sameStamp(a, b DocStamp) bool {
	return a.Size == b.Size && a.ModTime.Equal(b.ModTime)
}
