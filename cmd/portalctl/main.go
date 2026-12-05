// 文件：main.go
// 功能：portalctl 进程入口；接入 Ctrl-C/SIGTERM，并把参数和标准流交给 internal/cli。
// 作者：Portal
// 日期：2026-12-04

package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"cc.banmao.portal/portal/internal/cli"
)

// main 执行 Portal 命令行，并以 cli.RunContext 返回的状态码退出。
// 收到第一次 Ctrl-C/SIGTERM 后取消任务，并等待停止与历史落盘完成。
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	os.Exit(cli.RunContext(ctx, os.Args[1:], os.Stdout, os.Stderr))
}
