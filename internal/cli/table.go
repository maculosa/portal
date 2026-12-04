// 文件：table.go
// 功能：portalctl 的纯文本表格输出与时间格式化。
// 作者：Portal
// 日期：2026-12-04

package cli

import (
	"bytes"
	"fmt"
	"io"
	"text/tabwriter"
	"time"

	"cc.banmao.portal/portal/internal/service"
)

// tableTimeLayout 是终端列表使用的本地时间格式，不含时区以免表格过宽。
const tableTimeLayout = "2006-01-02 15:04"

// tableBuffer 累计表格内容并记录首次格式化错误。
// 先写入内存可以避免逐行检查错误，Flush 时再统一写出并返回错误。
type tableBuffer struct {
	bytes.Buffer       // 表格原始内容
	err          error // 首次 fmt 写入错误；正常情况下为 nil
}

// println 写入一行表格文本并保存首次错误。
//
// 参数：
//   - args：与 fmt.Fprintln 相同的内容参数。
func (b *tableBuffer) println(args ...any) {
	if b.err != nil {
		return
	}
	_, b.err = fmt.Fprintln(&b.Buffer, args...)
}

// printf 写入格式化表格行并保存首次错误。
//
// 参数：
//   - format：格式字符串；
//   - args：格式化参数。
func (b *tableBuffer) printf(format string, args ...any) {
	if b.err != nil {
		return
	}
	_, b.err = fmt.Fprintf(&b.Buffer, format, args...)
}

// flush 将完整表格交给 tabwriter 对齐后写出。
//
// 参数：
//   - stdout：最终输出目标。
//
// 返回：此前格式化错误或底层输出错误。
func (b *tableBuffer) flush(stdout io.Writer) error {
	if b.err != nil {
		return b.err
	}
	w := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
	if _, err := w.Write(b.Bytes()); err != nil {
		return err
	}
	return w.Flush()
}

// writeProjects 输出项目表格。
//
// 参数：
//   - stdout：输出目标；
//   - items：项目列表。
//
// 返回：底层 writer 或 tabwriter 错误。
func writeProjects(stdout io.Writer, items []service.ProjectListItem) error {
	var w tableBuffer
	w.println("ID\t名称\t路径\t任务\t服务器\t更新时间")
	for _, item := range items {
		w.printf("%s\t%s\t%s\t%d\t%d\t%s\n",
			item.ID, item.Name, item.Path, item.TaskCount, item.ServerCount, formatTime(item.UpdatedAt))
	}
	return w.flush(stdout)
}

// writeServers 输出服务器表格。
//
// 参数：
//   - stdout：输出目标；
//   - items：服务器列表。
//
// 返回：底层 writer 或 tabwriter 错误。
func writeServers(stdout io.Writer, items []service.ServerListItem) error {
	var w tableBuffer
	w.println("ID\t名称\t主机\t端口\t用户\t目录\t状态")
	for _, item := range items {
		port := "-"
		if item.Port > 0 {
			port = fmt.Sprintf("%d", item.Port)
		}
		w.printf("%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			item.ID, item.Name, item.Host, port, item.User, item.Dir, item.Status)
	}
	return w.flush(stdout)
}

// writeTasks 输出任务表格；不显示命令与环境变量。
//
// 参数：
//   - stdout：输出目标；
//   - items：任务列表。
//
// 返回：底层 writer 或 tabwriter 错误。
func writeTasks(stdout io.Writer, items []service.TaskListItem) error {
	var w tableBuffer
	w.println("项目\t任务 ID\t任务\t分组\t目录\t定时")
	for _, item := range items {
		w.printf("%s\t%s\t%s\t%s\t%s\t%s\n",
			item.ProjectName, item.ID, item.Name, item.Group, item.Dir, item.Schedule)
	}
	return w.flush(stdout)
}

// writeDeployHistory 输出部署历史表格；不显示日志与部署配置。
//
// 参数：
//   - stdout：输出目标；
//   - items：部署记录列表。
//
// 返回：底层 writer 或 tabwriter 错误。
func writeDeployHistory(stdout io.Writer, items []service.DeployHistoryItem) error {
	var w tableBuffer
	w.println("开始时间\t项目\t服务器\t状态\t阶段\t退出码\tRelease\tCommit\tID")
	for _, item := range items {
		code := "-"
		if item.Code != 0 {
			code = fmt.Sprintf("%d", item.Code)
		}
		w.printf("%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			formatTime(item.StartedAt), item.ProjectName, item.ServerName, item.Status,
			item.Stage, code, item.Release, shortCommit(item.Commit), item.ID)
	}
	return w.flush(stdout)
}

// formatTime 将时间转为本地可读格式；零值显示为 "-"。
//
// 参数：
//   - value：待格式化时间。
//
// 返回：YYYY-MM-DD HH:MM 或 "-"。
func formatTime(value time.Time) string {
	if value.IsZero() {
		return "-"
	}
	return value.Local().Format(tableTimeLayout)
}

// shortCommit 将完整提交哈希缩短为 8 位，空值显示为 "-"。
//
// 参数：
//   - commit：完整或短提交哈希。
//
// 返回：适合表格展示的短哈希。
func shortCommit(commit string) string {
	if commit == "" {
		return "-"
	}
	if len(commit) > 8 {
		return commit[:8]
	}
	return commit
}
