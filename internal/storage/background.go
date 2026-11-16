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
)

// backgroundFileName 是背景图片的固定文件名（无扩展名）。
// 内容解码按文件头识别格式，不依赖扩展名，因此固定文件名即可，
// 覆盖时不会产生同名不同扩展的孤儿文件。
const backgroundFileName = "background"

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
