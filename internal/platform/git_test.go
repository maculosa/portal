package platform

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// errFake 是假命令执行的固定错误。
var errFake = errors.New("fake failure")

// reply 是一次预设的命令应答。
type reply struct {
	out string
	err error
}

// scripted 返回按顺序应答的 runner，并记录每次调用的 argv。
func scripted(replies ...reply) (runner, *[][]string) {
	calls := new([][]string)
	i := 0
	run := func(_ context.Context, name string, args ...string) ([]byte, error) {
		*calls = append(*calls, append([]string{name}, args...))
		if i >= len(replies) {
			return nil, errors.New("unexpected call")
		}
		r := replies[i]
		i++
		return []byte(r.out), r.err
	}
	return run, calls
}

// TestParseLog 验证日志解析：字段切分、多行正文、装饰列表与空装饰。
func TestParseLog(t *testing.T) {
	out := "abc123\x1fabc\x1flqf\x1flqf@example.com\x1f2026-10-07T14:59:21+08:00\x1fHEAD -> main, tag: v1.0\x1f标题\x1f正文第一行\n正文第二行\x1e\n" +
		"def456\x1fdef\x1fAda\x1fada@example.com\x1f2026-10-06T10:00:00+08:00\x1f\x1f第二条\x1f\x1e\n"

	commits := parseLog(out)
	if len(commits) != 2 {
		t.Fatalf("应解析出 2 条提交，得到 %d：%+v", len(commits), commits)
	}
	first := commits[0]
	if first.Hash != "abc123" || first.Short != "abc" || first.Author != "lqf" || first.Email != "lqf@example.com" {
		t.Errorf("基本字段解析异常：%+v", first)
	}
	if first.Subject != "标题" {
		t.Errorf("标题解析异常：%q", first.Subject)
	}
	if want := []string{"HEAD -> main", "tag: v1.0"}; !slices.Equal(first.Refs, want) {
		t.Errorf("装饰解析为 %v，期望 %v", first.Refs, want)
	}
	if !first.Date.Equal(time.Date(2026, 10, 7, 14, 59, 21, 0, time.FixedZone("", 8*3600))) {
		t.Errorf("时间解析异常：%v", first.Date)
	}
	if commits[1].Refs != nil {
		t.Errorf("无装饰时应留空：%+v", commits[1])
	}

	// 正文是第 8 段，可能跨多行，单独验证字段切分。
	_, body, ok := parseCommitFields("abc123\x1fabc\x1flqf\x1flqf@example.com\x1f2026-10-07T14:59:21+08:00\x1f\x1f标题\x1f正文第一行\n正文第二行")
	if !ok || body != "正文第一行\n正文第二行" {
		t.Errorf("正文解析异常：ok=%v body=%q", ok, body)
	}
}

// TestLogCommand 验证日志命令的参数与结果。
func TestLogCommand(t *testing.T) {
	record := "abc\x1fabc\x1fa\x1fa@e\x1f2026-10-07T14:59:21+08:00\x1f\x1f标题\x1f\x1e"
	run, calls := scripted(
		reply{out: "true\n"}, // rev-parse --is-inside-work-tree
		reply{out: "abc\n"},  // rev-parse --verify HEAD
		reply{out: record},
	)
	commits, err := (&gitReader{run: run}).Log("/tmp/repo", "feature", 100, 200)
	if err != nil {
		t.Fatalf("Log: %v", err)
	}
	if len(commits) != 1 || commits[0].Subject != "标题" {
		t.Fatalf("提交解析异常：%+v", commits)
	}

	want := []string{"git", "-C", "/tmp/repo", "log", "feature",
		"--max-count=200", "--skip=100", "--date=iso-strict", "--pretty=format:" + commitFormat}
	if got := (*calls)[2]; !slices.Equal(got, want) {
		t.Errorf("日志命令为 %v，期望 %v", got, want)
	}
}

// TestLogEmptyRepository 验证空仓库返回空列表，且不执行 log。
func TestLogEmptyRepository(t *testing.T) {
	run, calls := scripted(
		reply{out: "true\n"}, // 是仓库
		reply{err: errFake},  // HEAD 不存在
	)
	commits, err := (&gitReader{run: run}).Log("/tmp/empty", "", 0, 200)
	if err != nil || commits != nil {
		t.Fatalf("空仓库应返回空列表且无错误：%v %v", commits, err)
	}
	if len(*calls) != 2 {
		t.Errorf("空仓库不应继续执行 log，实际调用 %d 次", len(*calls))
	}
}

// TestLogNotRepository 验证非仓库返回 ErrNotRepository。
func TestLogNotRepository(t *testing.T) {
	run, _ := scripted(reply{err: errFake})
	_, err := (&gitReader{run: run}).Log("/tmp/plain", "", 0, 10)
	if !errors.Is(err, ErrNotRepository) {
		t.Errorf("应返回 ErrNotRepository，得到 %v", err)
	}
}

// TestBranches 验证分支解析：本地/远程、当前分支、上游三态与远程 HEAD 过滤。
func TestBranches(t *testing.T) {
	out := strings.Join([]string{
		"refs/heads/main\x1fmain\x1f2026-10-07T14:59:21+08:00\x1f*\x1forigin/main\x1fahead 2, behind 1",
		"refs/heads/topic\x1ftopic\x1f2026-10-06T10:00:00+08:00\x1f\x1forigin/topic\x1fgone",
		"refs/heads/solo\x1fsolo\x1f2026-10-05T09:00:00+08:00\x1f\x1f\x1f",
		"refs/remotes/origin/main\x1forigin/main\x1f2026-10-07T14:59:21+08:00\x1f\x1f\x1f",
		"refs/remotes/origin/HEAD\x1forigin/HEAD\x1f2026-10-07T14:59:21+08:00\x1f\x1f\x1f",
	}, "\n")

	run, calls := scripted(reply{out: "true\n"}, reply{out: out})
	branches, err := (&gitReader{run: run}).Branches("/tmp/repo")
	if err != nil {
		t.Fatalf("Branches: %v", err)
	}
	if len(branches) != 4 {
		t.Fatalf("origin/HEAD 应被跳过，得到 %d 个分支：%+v", len(branches), branches)
	}

	main := branches[0]
	if !main.Local || !main.Current || main.Name != "main" || main.Upstream != "origin/main" {
		t.Errorf("当前分支解析异常：%+v", main)
	}
	if main.Ahead != 2 || main.Behind != 1 {
		t.Errorf("领先/落后解析异常：%+v", main)
	}
	if !branches[1].UpstreamGone {
		t.Errorf("gone 上游应标记为失效：%+v", branches[1])
	}
	if branches[2].Upstream != "" || branches[2].UpstreamGone {
		t.Errorf("无上游分支不应有上游信息：%+v", branches[2])
	}
	if branches[3].Local {
		t.Errorf("origin/main 应为远程分支：%+v", branches[3])
	}

	got := (*calls)[1]
	for _, want := range []string{"for-each-ref", "--sort=-committerdate", "refs/heads", "refs/remotes"} {
		if !slices.Contains(got, want) {
			t.Errorf("分支命令缺少 %q：%v", want, got)
		}
	}
}

// TestDetail 验证详情解析：元信息、行数统计与状态字按路径合并。
func TestDetail(t *testing.T) {
	metaOut := "abc\x1fabc\x1flqf\x1flqf@e\x1f2026-10-07T14:59:21+08:00\x1fHEAD -> main\x1f标题\x1f正文\x1e\n" +
		"3\t1\tui/shell/git.go\n" +
		"-\t-\tresources/icon.png\n" +
		"5\t0\tnew.txt\n"
	statusOut := "M\tui/shell/git.go\nM\tresources/icon.png\nA\tnew.txt\n"

	run, calls := scripted(reply{out: "true\n"}, reply{out: metaOut}, reply{out: statusOut})
	detail, err := (&gitReader{run: run}).Detail("/tmp/repo", "abc")
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}
	if detail.Hash != "abc" || detail.Subject != "标题" || detail.Body != "正文" {
		t.Errorf("详情元信息异常：%+v", detail.Commit)
	}
	if len(detail.Files) != 3 {
		t.Fatalf("应有 3 个变更文件，得到 %+v", detail.Files)
	}
	if detail.Files[0].Path != "ui/shell/git.go" || detail.Files[0].Status != "M" ||
		detail.Files[0].Adds != 3 || detail.Files[0].Dels != 1 {
		t.Errorf("首个文件解析异常：%+v", detail.Files[0])
	}
	if !detail.Files[1].Binary || detail.Files[1].Adds != 0 {
		t.Errorf("二进制文件应标记且行数记 0：%+v", detail.Files[1])
	}
	if detail.Files[2].Status != "A" || detail.Files[2].Adds != 5 {
		t.Errorf("新增文件解析异常：%+v", detail.Files[2])
	}

	if got := (*calls)[1]; !slices.Contains(got, "--numstat") || !slices.Contains(got, "--first-parent") {
		t.Errorf("详情命令应带 --first-parent --numstat：%v", got)
	}
	if got := (*calls)[2]; !slices.Contains(got, "--name-status") {
		t.Errorf("第二条详情命令应带 --name-status：%v", got)
	}
}

// TestGitRealRepository 在真实的 Portal 仓库上验证命令与解析；环境无 git 时跳过。
func TestGitRealRepository(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("环境没有 git")
	}
	repo, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	g := NewGit()

	commits, err := g.Log(repo, "", 0, 5)
	if err != nil {
		t.Fatalf("Log: %v", err)
	}
	if len(commits) == 0 {
		t.Skip("仓库还没有提交")
	}
	if commits[0].Hash == "" || commits[0].Short == "" || commits[0].Subject == "" {
		t.Errorf("提交解析异常：%+v", commits[0])
	}

	branches, err := g.Branches(repo)
	if err != nil {
		t.Fatalf("Branches: %v", err)
	}
	current := 0
	for _, b := range branches {
		if b.Current {
			current++
		}
		if strings.HasSuffix(b.Name, "/HEAD") {
			t.Errorf("远程 HEAD 不应出现在分支列表：%+v", b)
		}
	}
	if current != 1 {
		t.Errorf("应恰好有一个当前分支，得到 %d 个：%+v", current, branches)
	}

	withFiles := false
	for i, commit := range commits {
		if i >= 3 {
			break
		}
		detail, err := g.Detail(repo, commit.Hash)
		if err != nil {
			t.Fatalf("Detail(%s): %v", commit.Short, err)
		}
		if detail.Hash != commit.Hash {
			t.Errorf("详情哈希不一致：%s vs %s", detail.Hash, commit.Hash)
		}
		if len(detail.Files) > 0 {
			withFiles = true
		}
	}
	if !withFiles {
		t.Error("前几条提交都解析不出变更文件，说明 numstat/name-status 合并有问题")
	}
}
