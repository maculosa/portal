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
