package shell

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"portal/core"
)

// fakeGit 是预设数据的 GitReader：按 skip/limit 模拟分页并记录调用。
type fakeGit struct {
	commits     []core.Commit
	branches    []core.Branch
	detail      core.CommitDetail
	logErr      error
	detailErr   error
	logCalls    []string // "分支:skip:limit"
	detailCalls []string // 请求的哈希
}

// Log 返回从 skip 开始的一页提交。
func (f *fakeGit) Log(_, branch string, skip, limit int) ([]core.Commit, error) {
	f.logCalls = append(f.logCalls, fmt.Sprintf("%s:%d:%d", branch, skip, limit))
	if f.logErr != nil {
		return nil, f.logErr
	}
	if skip >= len(f.commits) {
		return nil, nil
	}
	return f.commits[skip:min(skip+limit, len(f.commits))], nil
}

// Branches 返回预设分支。
func (f *fakeGit) Branches(string) ([]core.Branch, error) { return f.branches, nil }

// Detail 返回预设详情。
func (f *fakeGit) Detail(_, hash string) (core.CommitDetail, error) {
	f.detailCalls = append(f.detailCalls, hash)
	if f.detailErr != nil {
		return core.CommitDetail{}, f.detailErr
	}
	return f.detail, nil
}

// fakeCommits 生成 n 条假提交（哈希唯一，便于断言）。
func fakeCommits(n int) []core.Commit {
	commits := make([]core.Commit, n)
	for i := range commits {
		commits[i] = core.Commit{
			Hash:    fmt.Sprintf("hash%04d", i),
			Short:   fmt.Sprintf("h%04d", i),
			Subject: fmt.Sprintf("提交 %d", i),
			Author:  "tester",
		}
	}
	return commits
}

// gitTestApp 构造带假 Git 依赖的应用，并添加一个项目，返回项目 ID。
func gitTestApp(t *testing.T, git *fakeGit) (*App, string) {
	t.Helper()
	app, s := testApp(t, config{gitReader: git})
	app.AddProject(mkProject(t, "git-proj"))
	return app, s.Projects()[0].ID
}

// TestGitLoadState 验证首次加载把提交与分支写入状态。
func TestGitLoadState(t *testing.T) {
	git := &fakeGit{
		commits:  fakeCommits(3),
		branches: []core.Branch{{Name: "main", Local: true, Current: true}},
	}
	app, id := gitTestApp(t, git)

	app.ensureGitLoaded(id)
	st := app.gitStateOf(id)
	if st.loading || st.loadingMore {
		t.Error("同步路径下不应停留在加载中")
	}
	if len(st.commits) != 3 || len(st.branches) != 1 {
		t.Fatalf("状态异常：%d 条提交，%d 个分支", len(st.commits), len(st.branches))
	}
	if st.more {
		t.Error("只有 3 条提交时不应还有更多")
	}
	if st.err != "" || st.notRepo || st.empty {
		t.Errorf("正常加载不应有错误或空态：%+v", st)
	}
	// 首屏用空分支名，表示跟随仓库当前的 HEAD。
	if want := ":0:200"; git.logCalls[0] != want {
		t.Errorf("首次日志调用为 %q，期望 %q", git.logCalls[0], want)
	}
}

// TestGitLoadMore 验证增量加载追加提交，并在加载完时停下。
func TestGitLoadMore(t *testing.T) {
	git := &fakeGit{commits: fakeCommits(450)}
	app, id := gitTestApp(t, git)
	app.ensureGitLoaded(id)
	st := app.gitStateOf(id)

	if len(st.commits) != gitPageSize || !st.more {
		t.Fatalf("首屏应有 %d 条且还有更多：%d %v", gitPageSize, len(st.commits), st.more)
	}
	app.loadMoreGit(id)
	if len(st.commits) != 2*gitPageSize {
		t.Fatalf("第二次加载后应有 %d 条，得到 %d", 2*gitPageSize, len(st.commits))
	}
	app.loadMoreGit(id)
	if len(st.commits) != 450 || st.more {
		t.Fatalf("加载完应有 450 条且没有更多：%d %v", len(st.commits), st.more)
	}
}

// TestGitLoadCap 验证达到上限后停止加载且不再发命令。
func TestGitLoadCap(t *testing.T) {
	git := &fakeGit{commits: fakeCommits(gitMaxCommits + 100)}
	app, id := gitTestApp(t, git)
	app.ensureGitLoaded(id)
	st := app.gitStateOf(id)

	for i := 0; i < 40 && st.more; i++ {
		app.loadMoreGit(id)
	}
	if len(st.commits) != gitMaxCommits {
		t.Fatalf("应停在上限 %d 条，得到 %d", gitMaxCommits, len(st.commits))
	}
	if st.more {
		t.Error("达到上限后不应再提示还有更多")
	}
	calls := len(git.logCalls)
	app.loadMoreGit(id)
	if len(git.logCalls) != calls {
		t.Error("达到上限后不应再发起加载")
	}
}

// TestGitDetailCache 验证详情按需加载并缓存，重复选择不再查询。
func TestGitDetailCache(t *testing.T) {
	git := &fakeGit{
		commits: fakeCommits(2),
		detail: core.CommitDetail{
			Commit: core.Commit{Hash: "hash0000"},
			Files:  []core.FileChange{{Status: "M", Path: "a.txt", Adds: 1}},
		},
	}
	app, id := gitTestApp(t, git)
	app.ensureGitLoaded(id)

	app.selectGitCommit(id, "hash0000")
	st := app.gitStateOf(id)
	if st.selected != "hash0000" {
		t.Errorf("选中哈希未记录：%q", st.selected)
	}
	if _, ok := st.details["hash0000"]; !ok {
		t.Fatal("详情应进入缓存")
	}
	if st.loadingDetail || st.detailErr != "" {
		t.Errorf("详情状态异常：%+v", st)
	}

	app.selectGitCommit(id, "hash0000")
	app.loadGitDetail(id, "hash0000")
	if len(git.detailCalls) != 1 {
		t.Errorf("详情应只查询一次，实际 %d 次：%v", len(git.detailCalls), git.detailCalls)
	}
}

// TestGitNotRepository 验证非仓库记为空态且不报错提示。
func TestGitNotRepository(t *testing.T) {
	app, id := gitTestApp(t, &fakeGit{logErr: core.ErrNotRepository})
	app.pending = ""

	app.ensureGitLoaded(id)
	st := app.gitStateOf(id)
	if !st.notRepo {
		t.Error("应标记为非 git 仓库")
	}
	if st.err != "" || app.pending != "" {
		t.Errorf("非仓库是空态，不应报错：err=%q pending=%q", st.err, app.pending)
	}
}

// TestGitErrorNotifies 验证命令失败时记录错误并提示。
func TestGitErrorNotifies(t *testing.T) {
	app, id := gitTestApp(t, &fakeGit{logErr: errors.New("boom")})
	app.pending = ""

	app.ensureGitLoaded(id)
	st := app.gitStateOf(id)
	if st.err == "" {
		t.Error("失败应记入状态")
	}
	if app.pending == "" {
		t.Error("失败应给出提示")
	}
	if st.loading {
		t.Error("失败后不应停留在加载中")
	}
}

// TestGitBranchSwitch 验证切换查看分支会以该分支重新加载。
func TestGitBranchSwitch(t *testing.T) {
	git := &fakeGit{
		commits:  fakeCommits(1),
		branches: []core.Branch{{Name: "main", Local: true, Current: true}, {Name: "feature", Local: true}},
	}
	app, id := gitTestApp(t, git)
	app.ensureGitLoaded(id)

	app.showGitBranch(id, "feature")
	st := app.gitStateOf(id)
	if st.branch != "feature" {
		t.Errorf("查看分支未切换：%q", st.branch)
	}
	last := git.logCalls[len(git.logCalls)-1]
	if !strings.HasPrefix(last, "feature:0:") {
		t.Errorf("应以 feature 重新加载，实际 %q（全部调用 %v）", last, git.logCalls)
	}
	if len(st.commits) != 1 {
		t.Errorf("切换后应重新载入提交，得到 %d 条", len(st.commits))
	}
}

// TestGitRefresh 验证刷新会重载并保留分支与搜索词。
func TestGitRefresh(t *testing.T) {
	git := &fakeGit{commits: fakeCommits(2)}
	app, id := gitTestApp(t, git)
	app.ensureGitLoaded(id)
	st := app.gitStateOf(id)
	st.query = "修复"
	st.selected = "hash0000"

	app.refreshGit(id)
	if st.query != "修复" {
		t.Errorf("刷新应保留搜索词，得到 %q", st.query)
	}
	if st.selected != "" || len(st.commits) != 2 {
		t.Errorf("刷新应清空选中并重载提交：selected=%q commits=%d", st.selected, len(st.commits))
	}
	if len(git.logCalls) != 2 {
		t.Errorf("刷新应重新发起一次日志加载，实际 %d 次：%v", len(git.logCalls), git.logCalls)
	}
}

// TestVisibleCommits 验证搜索词按提交信息与作者过滤。
func TestVisibleCommits(t *testing.T) {
	st := &gitState{commits: []core.Commit{
		{Subject: "修复登录", Author: "lqf"},
		{Subject: "feat: 搜索", Author: "ada"},
	}}
	if got := st.visibleCommits(); len(got) != 2 {
		t.Fatalf("无搜索词时应返回全部，得到 %d", len(got))
	}
	st.query = "登录"
	if got := st.visibleCommits(); len(got) != 1 || got[0].Subject != "修复登录" {
		t.Errorf("按提交信息过滤异常：%+v", got)
	}
	st.query = "ADA"
	if got := st.visibleCommits(); len(got) != 1 || got[0].Author != "ada" {
		t.Errorf("按作者过滤应大小写不敏感：%+v", got)
	}
	st.query = "没有这个"
	if got := st.visibleCommits(); len(got) != 0 {
		t.Errorf("无命中时应返回空，得到 %+v", got)
	}
}

// TestBranchSummary 验证分支上游状态的中文归纳。
func TestBranchSummary(t *testing.T) {
	cases := []struct {
		branch core.Branch
		want   string
	}{
		{core.Branch{Upstream: "origin/main", Ahead: 1, Behind: 2}, "↑1 ↓2"},
		{core.Branch{Upstream: "origin/main", Ahead: 3}, "↑3"},
		{core.Branch{Upstream: "origin/main", Behind: 4}, "↓4"},
		{core.Branch{UpstreamGone: true}, "上游已失效"},
		{core.Branch{}, ""},
	}
	for _, tc := range cases {
		if got := branchSummary(tc.branch); got != tc.want {
			t.Errorf("branchSummary(%+v) = %q，期望 %q", tc.branch, got, tc.want)
		}
	}
}
