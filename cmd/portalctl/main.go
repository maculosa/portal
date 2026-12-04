// 文件：main.go
// 功能：portalctl 进程入口；只负责把命令行参数和标准流交给 internal/cli。
// 作者：Portal
// 日期：2026-12-04

package main

import (
	"os"

	"cc.banmao.portal/portal/internal/cli"
)

// main 执行 Portal 只读命令行，并以 cli.Run 返回的状态码退出。
func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
}
