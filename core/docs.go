package core

import (
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// 文档扫描与读写的上限。
const (
	docSizeLimit = 1 << 20 // 单个 Markdown 文件可读写的字节上限（1 MiB）
	docScanLimit = 2000    // 单次扫描返回的文件数上限
)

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
	// 最多返回 docScanLimit 个（调用方以「数量等于上限」判断被截断）。
	// 只有 root 本身不可读时返回错误，单个子目录出错只跳过它。
	List(root string) ([]Doc, error)
}

// docReader 是 DocReader 的生产实现，直接用文件系统。
type docReader struct{}

// NewDocs 返回读写真实文件的 DocReader。
func NewDocs() DocReader { return docReader{} }

// List 实现 DocReader。
func (docReader) List(root string) ([]Doc, error) {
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
		if len(out) >= docScanLimit {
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
