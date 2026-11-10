package gitx

import (
	"context"

	execpkg "cc.banmao.portal/portal/internal/platform/exec"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// 查询超时：日志可能扫过大量提交，给得比普通查询宽。
const (
	gitLogTimeout   = 15 * time.Second
	gitQueryTimeout = 10 * time.Second
)

// 输出格式与解析用的分隔符：字段用 0x1f，记录用 0x1e。
// 格式串里必须写成 %x1f / %x1e 让 git 展开；解析时用真实字节切分。
const (
	unitSep = "\x1f"
	recSep  = "\x1e"

	// commitFormat 是 log 与详情共用的 8 段格式：
	// 完整哈希、短哈希、作者、邮箱、作者时间、装饰、标题、正文。
	commitFormat = "%H%x1f%h%x1f%an%x1f%ae%x1f%aI%x1f%D%x1f%s%x1f%b%x1e"
)

// ErrNotRepository 表示目录不在 git 仓库中；界面据此显示空态而不是报错。
var ErrNotRepository = errors.New("platform: not a git repository")

// Commit 一条提交记录。
type Commit struct {
	// Hash 是完整哈希。
	Hash string
	// Short 是 git 默认长度的短哈希。
	Short string
	// Subject 是提交标题（首行）。
	Subject string
	// Author 是作者名。
	Author string
	// Email 是作者邮箱。
	Email string
	// Date 是作者时间。
	Date time.Time
	// Refs 是提交上的装饰，如 "HEAD -> main"、"tag: v1.0"。
	Refs []string
}

// Branch 一个分支。
type Branch struct {
	// Name 是短名：本地为 main，远程为 origin/main。
	Name string
	// Local 表示本地分支；false 为远程跟踪分支。
	Local bool
	// Current 表示当前 HEAD 所在的分支。
	Current bool
	// Upstream 是上游分支短名，空表示未设置上游。
	Upstream string
	// UpstreamGone 表示上游分支已被删除（git 报告 gone）。
	UpstreamGone bool
	// Ahead 是相对上游领先的提交数。
	Ahead int
	// Behind 是相对上游落后的提交数。
	Behind int
	// Date 是该分支最后一个提交的时间。
	Date time.Time
}

// FileChange 提交中的一个文件变更。
type FileChange struct {
	// Status 是变更类型：A（新增）、M（修改）、D（删除）。
	Status string
	// Path 是仓库内相对路径。
	Path string
	// Adds 是新增行数；二进制文件为 0。
	Adds int
	// Dels 是删除行数；二进制文件为 0。
	Dels int
	// Binary 表示该文件是二进制，行数无意义。
	Binary bool
}

// CommitDetail 一次提交的完整信息与变更文件。
type CommitDetail struct {
	Commit
	// Body 是提交正文（不含标题行）。
	Body string
	// Files 是变更文件，按 git 的输出顺序（即 diff 顺序）。
	Files []FileChange
}

// GitReader 是只读的 git 查询；所有方法都不改变仓库状态。
type GitReader interface {
	// Log 返回 branch 上自第 skip 条起的 limit 条提交（时间倒序）；branch 为空时用 HEAD。
	// 空仓库返回空列表而非错误；目录不是仓库时返回 ErrNotRepository。
	Log(path, branch string, skip, limit int) ([]Commit, error)
	// Branches 返回本地与远程分支，按最后提交时间倒序。
	Branches(path string) ([]Branch, error)
	// Detail 返回一次提交的元信息与变更文件；合并提交按第一父提交对比。
	Detail(path, hash string) (CommitDetail, error)
}

// runner 抽象外部命令执行，返回标准输出。测试用记录器替换以断言命令与参数。
type runner func(ctx context.Context, name string, args ...string) ([]byte, error)

// gitReader 是 GitReader 的生产实现。
type gitReader struct {
	run runner // 命令执行，生产为 execpkg.Command
}

// NewGit 返回用真实 git 命令查询的只读 GitReader。
func NewGit() GitReader { return &gitReader{run: execpkg.Command} }

// Log 实现 GitReader。
func (g *gitReader) Log(path, branch string, skip, limit int) ([]Commit, error) {
	ctx, cancel := context.WithTimeout(context.Background(), gitLogTimeout)
	defer cancel()

	if err := g.ensureRepo(ctx, path); err != nil {
		return nil, err
	}
	if !g.hasCommits(ctx, path) {
		return nil, nil // 空仓库：没有提交，也没有更早的提交
	}
	if branch == "" {
		branch = "HEAD"
	}
	out, err := g.run(ctx, "git", "-C", path, "log", branch,
		fmt.Sprintf("--max-count=%d", limit),
		fmt.Sprintf("--skip=%d", skip),
		"--date=iso-strict",
		"--pretty=format:"+commitFormat,
	)
	if err != nil {
		return nil, fmt.Errorf("git log: %w", err)
	}
	return parseLog(string(out)), nil
}

// Branches 实现 GitReader。
func (g *gitReader) Branches(path string) ([]Branch, error) {
	ctx, cancel := context.WithTimeout(context.Background(), gitQueryTimeout)
	defer cancel()

	if err := g.ensureRepo(ctx, path); err != nil {
		return nil, err
	}
	out, err := g.run(ctx, "git", "-C", path, "for-each-ref",
		"--sort=-committerdate",
		"--format=%(refname)%1f%(refname:short)%1f%(committerdate:iso-strict)%1f%(HEAD)%1f%(upstream:short)%1f%(upstream:track,nobracket)",
		"refs/heads", "refs/remotes",
	)
	if err != nil {
		return nil, fmt.Errorf("git for-each-ref: %w", err)
	}
	return parseBranches(string(out)), nil
}

// Detail 实现 GitReader。
// numstat（行数）与 name-status（状态字）同时给出时只有后者生效，因此分两条命令再按路径合并。
func (g *gitReader) Detail(path, hash string) (CommitDetail, error) {
	ctx, cancel := context.WithTimeout(context.Background(), gitQueryTimeout)
	defer cancel()

	if err := g.ensureRepo(ctx, path); err != nil {
		return CommitDetail{}, err
	}
	metaOut, err := g.run(ctx, "git", "-C", path, "show", "--first-parent", "--no-renames",
		"--numstat", "--pretty=format:"+commitFormat, hash)
	if err != nil {
		return CommitDetail{}, fmt.Errorf("git show: %w", err)
	}
	statusOut, err := g.run(ctx, "git", "-C", path, "show", "--first-parent", "--no-renames",
		"--name-status", "--pretty=format:", hash)
	if err != nil {
		return CommitDetail{}, fmt.Errorf("git show: %w", err)
	}

	detail, counts := parseDetail(string(metaOut))
	detail.Files = mergeChanges(parseNameStatus(string(statusOut)), counts)
	return detail, nil
}

// ensureRepo 确认 path 位于 git 仓库内。
func (g *gitReader) ensureRepo(ctx context.Context, path string) error {
	if _, err := g.run(ctx, "git", "-C", path, "rev-parse", "--is-inside-work-tree"); err != nil {
		return ErrNotRepository
	}
	return nil
}

// hasCommits 报告仓库是否已有提交（空仓库的 HEAD 不存在）。
func (g *gitReader) hasCommits(ctx context.Context, path string) bool {
	_, err := g.run(ctx, "git", "-C", path, "rev-parse", "--verify", "--quiet", "HEAD")
	return err == nil
}

// parseLog 解析 log 输出：记录用 0x1e 分隔。
func parseLog(out string) []Commit {
	var commits []Commit
	for _, rec := range strings.Split(out, recSep) {
		commit, _, ok := parseCommitFields(rec)
		if ok {
			commits = append(commits, commit)
		}
	}
	return commits
}

// parseCommitFields 把 8 段格式拆成提交与正文；格式不符时 ok 为 false。
func parseCommitFields(rec string) (commit Commit, body string, ok bool) {
	fields := strings.SplitN(strings.Trim(rec, "\n"), unitSep, 8)
	if len(fields) < 8 {
		return Commit{}, "", false
	}
	date, err := time.Parse(time.RFC3339, fields[4])
	if err != nil {
		date = time.Time{} // 时间异常时留零值，界面显示为未知
	}
	return Commit{
		Hash:    fields[0],
		Short:   fields[1],
		Author:  fields[2],
		Email:   fields[3],
		Date:    date,
		Refs:    splitRefs(fields[5]),
		Subject: fields[6],
	}, strings.TrimSpace(fields[7]), true
}

// splitRefs 把 %D 的装饰串（逗号分隔）拆成列表，空串返回 nil。
func splitRefs(deco string) []string {
	deco = strings.TrimSpace(deco)
	if deco == "" {
		return nil
	}
	return strings.Split(deco, ", ")
}

// parseBranches 解析 for-each-ref 输出，跳过远程 HEAD 这类符号引用。
func parseBranches(out string) []Branch {
	var branches []Branch
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Split(line, unitSep)
		if len(fields) < 6 {
			continue
		}
		refname, short := fields[0], fields[1]
		local := strings.HasPrefix(refname, "refs/heads/")
		if !local && !strings.HasPrefix(refname, "refs/remotes/") {
			continue
		}
		if strings.HasSuffix(refname, "/HEAD") {
			continue // origin/HEAD 指向默认分支，不作为一个分支展示
		}
		date, err := time.Parse(time.RFC3339, fields[2])
		if err != nil {
			date = time.Time{}
		}
		branch := Branch{
			Name:     short,
			Local:    local,
			Current:  strings.TrimSpace(fields[3]) == "*",
			Upstream: fields[4],
			Date:     date,
		}
		applyTrack(fields[5], &branch)
		branches = append(branches, branch)
	}
	return branches
}

// applyTrack 解析 %(upstream:track) 的取值，如 "ahead 1, behind 2"、"gone"、""。
func applyTrack(track string, branch *Branch) {
	if strings.TrimSpace(track) == "gone" {
		branch.UpstreamGone = true
		return
	}
	branch.Ahead = trackCount(track, "ahead")
	branch.Behind = trackCount(track, "behind")
}

// trackCount 取出 "ahead 3, behind 1" 中某个关键字的数值，缺失或异常记 0。
func trackCount(track, key string) int {
	i := strings.Index(track, key+" ")
	if i < 0 {
		return 0
	}
	rest := track[i+len(key)+1:]
	if end := strings.IndexAny(rest, ", "); end >= 0 {
		rest = rest[:end]
	}
	n, err := strconv.Atoi(strings.TrimSpace(rest))
	if err != nil {
		return 0
	}
	return n
}

// parseDetail 解析详情的第一条命令：8 段元信息在前，numstat 行在后。
// 返回详情与按路径索引的行数统计。
func parseDetail(out string) (CommitDetail, map[string]FileChange) {
	meta, rest, _ := strings.Cut(out, recSep)
	commit, body, _ := parseCommitFields(meta)

	counts := make(map[string]FileChange)
	for _, change := range parseNumstat(rest) {
		counts[change.Path] = change
	}
	return CommitDetail{Commit: commit, Body: body}, counts
}

// parseNumstat 解析 "新增\t删除\t路径" 行；二进制文件的计数为 "-"。
func parseNumstat(out string) []FileChange {
	var changes []FileChange
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Split(line, "\t")
		if len(fields) != 3 {
			continue
		}
		change := FileChange{Path: fields[2]}
		if fields[0] == "-" || fields[1] == "-" {
			change.Binary = true
		} else {
			change.Adds, _ = strconv.Atoi(fields[0])
			change.Dels, _ = strconv.Atoi(fields[1])
		}
		changes = append(changes, change)
	}
	return changes
}

// parseNameStatus 解析 "状态\t路径" 行。
func parseNameStatus(out string) []FileChange {
	var changes []FileChange
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Split(line, "\t")
		if len(fields) < 2 || len(fields[0]) != 1 {
			continue
		}
		status := fields[0]
		if status < "A" || status > "Z" {
			continue
		}
		changes = append(changes, FileChange{Status: status, Path: fields[len(fields)-1]})
	}
	return changes
}

// mergeChanges 以状态表（diff 顺序）为准，把行数统计按路径合并进来。
// counts 中缺失的路径按 0 行处理（例如二进制文件）。
func mergeChanges(status []FileChange, counts map[string]FileChange) []FileChange {
	merged := make([]FileChange, 0, len(status))
	for _, change := range status {
		if counted, ok := counts[change.Path]; ok {
			change.Adds, change.Dels, change.Binary = counted.Adds, counted.Dels, counted.Binary
		}
		merged = append(merged, change)
	}
	return merged
}
