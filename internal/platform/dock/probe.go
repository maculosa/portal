package dock

import (
	"bytes"
	"context"

	execpkg "cc.banmao.portal/portal/internal/platform/exec"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// probeTimeout 是探测外部命令的总超时：超时后已有字段保留，只在 Err 里说明。
const probeTimeout = 5 * time.Second

// Info 是一次项目探测的结果。所有字段都是运行时数据，不写入 portal.json。
type Info struct {
	// PathExists 表示 path 存在且是目录；为 false 时其余字段无意义。
	PathExists bool
	// IsGit 表示该目录位于一个 git 仓库中。
	IsGit bool
	// Branch 是当前分支名；detached HEAD 时退化为短 hash，未知时为空串。
	Branch string
	// Dirty 表示存在未提交的变更。
	Dirty bool
	// Stacks 是按标志文件识别出的技术栈名称，如 Go、Node。
	Stacks []string
	// Err 是探测失败的原因（面向用户的中文描述），空串表示成功。
	Err string
}

// stackMarker 是一种技术栈的标志文件。
type stackMarker struct {
	name string // 技术栈名称
	file string // 项目根目录下用于识别该技术栈的文件名
}

// stackMarkers 是按顺序检查的标志文件清单。
var stackMarkers = []stackMarker{
	{"Go", "go.mod"},
	{"Node", "package.json"},
	{"Flutter", "pubspec.yaml"},
	{"Rust", "Cargo.toml"},
	{"Python", "pyproject.toml"},
	{"Python", "requirements.txt"},
	{"Swift", "Package.swift"},
}

// prober 是 Prober 的生产实现。
type prober struct {
	run     runner        // 命令执行，生产为 execpkg.Command
	timeout time.Duration // 一次探测的总超时
}

// NewProber 返回使用真实命令执行的探测器。
func NewProber() Prober {
	return &prober{run: execpkg.Command, timeout: probeTimeout}
}

// Probe 收集 path 的探测信息：路径有效性、技术栈与 git 状态。
// 路径不存在时只返回 PathExists=false；git 不可用或超时记入 Err，不影响其他字段。
func (p *prober) Probe(path string) Info {
	var info Info
	fi, err := os.Stat(path)
	if err != nil || !fi.IsDir() {
		return info
	}
	info.PathExists = true
	info.Stacks = detectStacks(path)

	ctx, cancel := context.WithTimeout(context.Background(), p.timeout)
	defer cancel()
	p.probeGit(ctx, path, &info)
	return info
}

// detectStacks 按标志文件判断项目使用的技术栈，同名栈只返回一次。
func detectStacks(dir string) []string {
	var stacks []string
	seen := make(map[string]bool, len(stackMarkers))
	for _, m := range stackMarkers {
		if seen[m.name] {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, m.file)); err == nil {
			stacks = append(stacks, m.name)
			seen[m.name] = true
		}
	}
	return stacks
}

// probeGit 用 git 命令补齐仓库信息。
// 目录不是仓库（或环境没有 git）时保持零值，不记为错误。
func (p *prober) probeGit(ctx context.Context, dir string, info *Info) {
	if _, err := p.run(ctx, "git", gitProbeArgs(dir, "rev-parse", "--is-inside-work-tree")...); err != nil {
		if ctx.Err() != nil {
			info.Err = "git 探测超时"
		}
		return
	}
	info.IsGit = true

	branch, err := p.run(ctx, "git", gitProbeArgs(dir, "rev-parse", "--abbrev-ref", "HEAD")...)
	if err != nil {
		info.Err = fmt.Sprintf("读取分支失败：%v", err)
		return
	}
	info.Branch = strings.TrimSpace(string(branch))
	if info.Branch == "HEAD" { // detached HEAD：改用短 hash 表示
		if short, err := p.run(ctx, "git", gitProbeArgs(dir, "rev-parse", "--short", "HEAD")...); err == nil {
			info.Branch = strings.TrimSpace(string(short))
		}
	}

	out, err := p.run(ctx, "git", gitProbeArgs(dir, "status", "--porcelain")...)
	if err != nil {
		info.Err = fmt.Sprintf("读取变更状态失败：%v", err)
		return
	}
	info.Dirty = len(bytes.TrimSpace(out)) > 0
}

// gitProbeArgs 构造探测用的 git 参数：用 -C 指定工作目录，并关闭仓库本地
// 配置里的 core.fsmonitor 钩子，避免不可信仓库在探测时执行任意程序。
func gitProbeArgs(dir string, rest ...string) []string {
	return append([]string{"-c", "core.fsmonitor=false", "-C", dir}, rest...)
}
