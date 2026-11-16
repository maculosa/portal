// 文件：internal/storage/background_test.go
// 功能：验证背景图片的写入、覆盖、读取、存在判断与删除。
// 作者：Portal
// 日期：2026-11-16

package storage

import (
	"errors"
	"os"
	"reflect"
	"slices"
	"testing"

	"cc.banmao.portal/portal/internal/domain"
)

// TestBackgroundImageLifecycle 验证背景图片从写入到删除的完整生命周期。
func TestBackgroundImageLifecycle(t *testing.T) {
	s, err := Load(t.TempDir())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if s.HasBackgroundImage() {
		t.Fatal("新建数据目录不应已有背景图片")
	}
	if _, err := s.ReadBackgroundImage(); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("读取不存在的图片应返回 ErrNotExist，得到 %v", err)
	}

	first := []byte("png-bytes")
	if err := s.SaveBackgroundImage(first); err != nil {
		t.Fatalf("SaveBackgroundImage: %v", err)
	}
	if !s.HasBackgroundImage() {
		t.Fatal("写入后应存在背景图片")
	}
	got, err := s.ReadBackgroundImage()
	if err != nil {
		t.Fatalf("ReadBackgroundImage: %v", err)
	}
	if !slices.Equal(got, first) {
		t.Fatalf("读取内容不一致：%q", got)
	}

	second := []byte("jpeg-bytes")
	if err := s.SaveBackgroundImage(second); err != nil {
		t.Fatalf("覆盖写入: %v", err)
	}
	got, err = s.ReadBackgroundImage()
	if err != nil {
		t.Fatalf("覆盖后读取: %v", err)
	}
	if !slices.Equal(got, second) {
		t.Fatalf("覆盖后内容不一致：%q", got)
	}

	if err := s.RemoveBackgroundImage(); err != nil {
		t.Fatalf("RemoveBackgroundImage: %v", err)
	}
	if s.HasBackgroundImage() {
		t.Fatal("删除后不应再存在背景图片")
	}
	if err := s.RemoveBackgroundImage(); err != nil {
		t.Fatalf("重复删除应返回 nil，得到 %v", err)
	}
}

// TestSaveBackgroundImageRejectsEmpty 验证空内容被拒绝，且不会写入文件。
func TestSaveBackgroundImageRejectsEmpty(t *testing.T) {
	s, err := Load(t.TempDir())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if err := s.SaveBackgroundImage(nil); !errors.Is(err, ErrEmptyBackgroundImage) {
		t.Fatalf("空内容应返回 ErrEmptyBackgroundImage，得到 %v", err)
	}
	if s.HasBackgroundImage() {
		t.Fatal("空内容不应产生背景图片文件")
	}
}

// TestSetBackground 验证背景设置只改内存，落盘由 Save 完成。
func TestSetBackground(t *testing.T) {
	dir := t.TempDir()
	s, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	opacity := float32(0.8)
	want := domain.Background{Mode: "preset", Preset: "ocean", Opacity: &opacity}
	s.SetBackground(want)
	if got := s.Settings().Background; !reflect.DeepEqual(got, want) {
		t.Fatalf("内存设置不一致：%+v", got)
	}
	if err := s.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}

	again, err := Load(dir)
	if err != nil {
		t.Fatalf("重新 Load: %v", err)
	}
	if got := again.Settings().Background; !reflect.DeepEqual(got, want) {
		t.Fatalf("落盘后设置不一致：%+v", got)
	}
}

// TestBackgroundImageVersions 验证历史图片的版本化保存、读取与清理。
func TestBackgroundImageVersions(t *testing.T) {
	s, err := Load(t.TempDir())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	first, err := s.SaveBackgroundImageVersion([]byte("first"))
	if err != nil {
		t.Fatalf("保存历史图片：%v", err)
	}
	second, err := s.SaveBackgroundImageVersion([]byte("second"))
	if err != nil {
		t.Fatalf("保存第二张历史图片：%v", err)
	}
	if first == second {
		t.Fatalf("历史图片文件名应不同：%q", first)
	}
	for name, want := range map[string]string{first: "first", second: "second"} {
		if !s.HasBackgroundImageFile(name) {
			t.Fatalf("历史图片 %q 应存在", name)
		}
		got, err := s.ReadBackgroundImageFile(name)
		if err != nil {
			t.Fatalf("读取历史图片 %q：%v", name, err)
		}
		if string(got) != want {
			t.Fatalf("历史图片 %q 内容 = %q，期望 %q", name, got, want)
		}
	}

	if err := s.PruneBackgroundImages([]string{second}); err != nil {
		t.Fatalf("清理历史图片：%v", err)
	}
	if s.HasBackgroundImageFile(first) {
		t.Fatal("未保留的历史图片应被删除")
	}
	if !s.HasBackgroundImageFile(second) {
		t.Fatal("保留的历史图片不应被删除")
	}
}

// TestBackgroundImageFileValidation 验证非法文件名与旧版固定文件的兼容读取。
func TestBackgroundImageFileValidation(t *testing.T) {
	s, err := Load(t.TempDir())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if _, err := s.ReadBackgroundImageFile("../escape"); err == nil {
		t.Fatal("包含路径分隔符的文件名应被拒绝")
	}
	if _, err := s.ReadBackgroundImageFile(".."); err == nil {
		t.Fatal(".. 应被拒绝")
	}

	if err := s.SaveBackgroundImage([]byte("legacy")); err != nil {
		t.Fatalf("保存旧版图片：%v", err)
	}
	got, err := s.ReadBackgroundImageFile("")
	if err != nil {
		t.Fatalf("空文件名应读取旧版固定文件：%v", err)
	}
	if string(got) != "legacy" {
		t.Fatalf("旧版图片内容 = %q", got)
	}
	if err := s.PruneBackgroundImages(nil); err != nil {
		t.Fatalf("清理：%v", err)
	}
	if !s.HasBackgroundImage() {
		t.Fatal("清理历史图片不应删除旧版固定文件")
	}
}
