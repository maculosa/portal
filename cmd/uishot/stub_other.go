//go:build !darwin

// 文件：cmd/uishot/stub_other.go
// 功能：截图验证工具只在 macOS 上构建（依赖 syscall.Sysctl 判断材质）；
//       其他平台保留一个空入口，让 go build ./... 通过。
// 作者：Portal
// 日期：2026-11-23

package main

func main() {}
