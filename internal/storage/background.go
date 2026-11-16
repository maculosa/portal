// 文件：internal/storage/background.go
// 功能：窗口背景图片的本地文件读写。图片固定保存在数据目录的 background 文件里，
//       原样保存用户选择的字节，不重编码、不记录原始路径。
// 作者：Portal
// 日期：2026-11-16

package storage

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// backgroundFileName 是背景图片的固定文件名（无扩展名）。
// 内容解码按文件头识别格式，不依赖扩展名，因此固定文件名即可，
// 覆盖时不会产生同名不同扩展的孤儿文件。
const backgroundFileName = "background"

// backgroundVersionPrefix 是历史图片文件的公共前缀。
const backgroundVersionPrefix = "background-"

// ErrEmptyBackgroundImage 表示写入的背景图片内容为空。
var ErrEmptyBackgroundImage = errors.New("storage: empty background image")

// BackgroundImagePath 返回背景图片文件的绝对路径。
//
// 返回：数据目录下 background 文件的路径。
func (s *Store) BackgroundImagePath() string {
	return filepath.Join(s.dir, backgroundFileName)
}

// SaveBackgroundImage 原子写入背景图片字节，覆盖已有文件。
//
// 参数：
//   - data：图片原始字节（PNG / JPEG / WebP / BMP / GIF）。
//
// 返回：内容为空时返回 ErrEmptyBackgroundImage，其余错误来自文件写入。
func (s *Store) SaveBackgroundImage(data []byte) error {
	if len(data) == 0 {
		return ErrEmptyBackgroundImage
	}
	if err := writeFileAtomic(s.BackgroundImagePath(), data); err != nil {
		return fmt.Errorf("storage: save background image: %w", err)
	}
	return nil
}

// ReadBackgroundImage 读取背景图片字节。
//
// 返回：图片不存在时返回 os.ErrNotExist 包装的错误，其余为读取错误。
func (s *Store) ReadBackgroundImage() ([]byte, error) {
	data, err := os.ReadFile(s.BackgroundImagePath())
	if err != nil {
		return nil, fmt.Errorf("storage: read background image: %w", err)
	}
	return data, nil
}

// HasBackgroundImage 报告数据目录里是否存在背景图片文件。
//
// 返回：文件存在且不是目录时为真。
func (s *Store) HasBackgroundImage() bool {
	info, err := os.Stat(s.BackgroundImagePath())
	return err == nil && !info.IsDir()
}

// RemoveBackgroundImage 删除背景图片文件；文件本来就不存在时返回 nil。
//
// 返回：删除失败时返回文件系统错误。
func (s *Store) RemoveBackgroundImage() error {
	err := os.Remove(s.BackgroundImagePath())
	if err == nil || errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return fmt.Errorf("storage: remove background image: %w", err)
}

// SaveBackgroundImageVersion 以带时间戳的新文件名保存图片，供背景历史回选。
//
// 参数：
//   - data：图片原始字节。
//
// 返回：保存后的文件名（不含目录）；内容为空时返回 ErrEmptyBackgroundImage。
func (s *Store) SaveBackgroundImageVersion(data []byte) (string, error) {
	if len(data) == 0 {
		return "", ErrEmptyBackgroundImage
	}
	name := fmt.Sprintf("%s%d", backgroundVersionPrefix, time.Now().UnixNano())
	if err := writeFileAtomic(s.backgroundFilePath(name), data); err != nil {
		return "", fmt.Errorf("storage: save background image version: %w", err)
	}
	return name, nil
}

// ReadBackgroundImageFile 按文件名读取背景图片。
//
// 参数：
//   - name：保存时返回的文件名；空串表示旧版固定文件名。
//
// 返回：图片字节；文件名非法时返回错误，文件不存在时包装 os.ErrNotExist。
func (s *Store) ReadBackgroundImageFile(name string) ([]byte, error) {
	path, err := s.backgroundFilePathChecked(name)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("storage: read background image: %w", err)
	}
	return data, nil
}

// HasBackgroundImageFile 报告指定文件名的背景图片是否存在。
//
// 参数：
//   - name：保存时返回的文件名；空串表示旧版固定文件名。
//
// 返回：文件合法且存在时为真。
func (s *Store) HasBackgroundImageFile(name string) bool {
	path, err := s.backgroundFilePathChecked(name)
	if err != nil {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// PruneBackgroundImages 删除不再被引用的历史图片文件。
// 只清理带 background- 前缀的文件，旧版固定文件 background 不受影响。
//
// 参数：
//   - keep：仍需保留的文件名列表。
//
// 返回：读取目录失败的封装错误；单个文件删除失败会被忽略。
func (s *Store) PruneBackgroundImages(keep []string) error {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return fmt.Errorf("storage: list data dir: %w", err)
	}
	keepSet := make(map[string]bool, len(keep))
	for _, name := range keep {
		keepSet[name] = true
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasPrefix(name, backgroundVersionPrefix) || keepSet[name] {
			continue
		}
		_ = os.Remove(filepath.Join(s.dir, name))
	}
	return nil
}

// backgroundFilePathChecked 校验文件名后返回完整路径。
// 空串按旧版固定文件名处理；包含路径分隔符或为 . / .. 的文件名直接拒绝。
func (s *Store) backgroundFilePathChecked(name string) (string, error) {
	if name == "" {
		name = backgroundFileName
	}
	if name == "." || name == ".." || filepath.IsAbs(name) || strings.ContainsAny(name, `/\`) {
		return "", fmt.Errorf("storage: invalid background image name %q", name)
	}
	return s.backgroundFilePath(name), nil
}

// backgroundFilePath 返回数据目录下指定文件名的完整路径。
func (s *Store) backgroundFilePath(name string) string {
	return filepath.Join(s.dir, name)
}
