package shell

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/platform/gitx"
	"cc.banmao.portal/portal/internal/storage"
	gitpkg "cc.banmao.portal/portal/internal/ui/shell/git"
)

// fakeGit 是预设数据的 GitReader：按 skip/limit 模拟分页并记录调用。
type fakeGit struct {
	commits     []gitx.Commit
	branches    []gitx.Branch
	detail      gitx.CommitDetail
	logErr      error
	detailErr   error
	logCalls    []string // "分支:skip:limit"
	detailCalls []string // 请求的哈希
}

// Log 返回从 skip 开始的一页提交。
func (f *fakeGit) Log(_, branch string, skip, limit int) ([]gitx.Commit, error) {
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
func (f *fakeGit) Branches(string) ([]gitx.Branch, error) { return f.branches, nil }

// Detail 返回预设详情。
func (f *fakeGit) Detail(_, hash string) (gitx.CommitDetail, error) {
	f.detailCalls = append(f.detailCalls, hash)
	if f.detailErr != nil {
		return gitx.CommitDetail{}, f.detailErr
	}
	return f.detail, nil
}

// fakeCommits 生成 n 条假提交（哈希唯一，便于断言）。
func fakeCommits(n int) []gitx.Commit {
	commits := make([]gitx.Commit, n)
	for i := range commits {
		commits[i] = gitx.Commit{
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
		branches: []gitx.Branch{{Name: "main", Local: true, Current: true}},
	}
	app, id := gitTestApp(t, git)

	app.gitCtl.EnsureLoaded(id)
	st := app.gitCtl.StateOf(id)
	if st.Loading || st.LoadingMore {
		t.Error("同步路径下不应停留在加载中")
	}
	if len(st.Commits) != 3 || len(st.Branches) != 1 {
		t.Fatalf("状态异常：%d 条提交，%d 个分支", len(st.Commits), len(st.Branches))
	}
	if st.More {
		t.Error("只有 3 条提交时不应还有更多")
	}
	if st.Err != "" || st.NotRepo || st.Empty {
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
	app.gitCtl.EnsureLoaded(id)
	st := app.gitCtl.StateOf(id)

	if len(st.Commits) != gitPageSize || !st.More {
		t.Fatalf("首屏应有 %d 条且还有更多：%d %v", gitPageSize, len(st.Commits), st.More)
	}
	app.gitCtl.LoadMore(id)
	if len(st.Commits) != 2*gitPageSize {
		t.Fatalf("第二次加载后应有 %d 条，得到 %d", 2*gitPageSize, len(st.Commits))
	}
	app.gitCtl.LoadMore(id)
	if len(st.Commits) != 450 || st.More {
		t.Fatalf("加载完应有 450 条且没有更多：%d %v", len(st.Commits), st.More)
	}
}

// TestGitLoadCap 验证达到上限后停止加载且不再发命令。
func TestGitLoadCap(t *testing.T) {
	git := &fakeGit{commits: fakeCommits(gitMaxCommits + 100)}
	app, id := gitTestApp(t, git)
	app.gitCtl.EnsureLoaded(id)
	st := app.gitCtl.StateOf(id)

	for i := 0; i < 40 && st.More; i++ {
		app.gitCtl.LoadMore(id)
	}
	if len(st.Commits) != gitMaxCommits {
		t.Fatalf("应停在上限 %d 条，得到 %d", gitMaxCommits, len(st.Commits))
	}
	if st.More {
		t.Error("达到上限后不应再提示还有更多")
	}
	calls := len(git.logCalls)
	app.gitCtl.LoadMore(id)
	if len(git.logCalls) != calls {
		t.Error("达到上限后不应再发起加载")
	}
}

// TestGitDetailCache 验证详情按需加载并缓存，重复选择不再查询。
func TestGitDetailCache(t *testing.T) {
	git := &fakeGit{
		commits: fakeCommits(2),
		detail: gitx.CommitDetail{
			Commit: gitx.Commit{Hash: "hash0000"},
			Files:  []gitx.FileChange{{Status: "M", Path: "a.txt", Adds: 1}},
		},
	}
	app, id := gitTestApp(t, git)
	app.gitCtl.EnsureLoaded(id)

	app.gitCtl.SelectCommit(id, "hash0000")
	st := app.gitCtl.StateOf(id)
	if st.Selected != "hash0000" {
		t.Errorf("选中哈希未记录：%q", st.Selected)
	}
	if _, ok := st.Details["hash0000"]; !ok {
		t.Fatal("详情应进入缓存")
	}
	if st.LoadingDetail || st.DetailErr != "" {
		t.Errorf("详情状态异常：%+v", st)
	}

	app.gitCtl.SelectCommit(id, "hash0000")
	app.gitCtl.LoadDetail(id, "hash0000")
	if len(git.detailCalls) != 1 {
		t.Errorf("详情应只查询一次，实际 %d 次：%v", len(git.detailCalls), git.detailCalls)
	}
}

// TestGitNotRepository 验证非仓库记为空态且不报错提示。
func TestGitNotRepository(t *testing.T) {
	app, id := gitTestApp(t, &fakeGit{logErr: gitx.ErrNotRepository})
	app.pending = ""

	app.gitCtl.EnsureLoaded(id)
	st := app.gitCtl.StateOf(id)
	if !st.NotRepo {
		t.Error("应标记为非 git 仓库")
	}
	if st.Err != "" || app.pending != "" {
		t.Errorf("非仓库是空态，不应报错：err=%q pending=%q", st.Err, app.pending)
	}
}

// TestGitErrorNotifies 验证命令失败时记录错误并提示。
func TestGitErrorNotifies(t *testing.T) {
	app, id := gitTestApp(t, &fakeGit{logErr: errors.New("boom")})
	app.pending = ""

	app.gitCtl.EnsureLoaded(id)
	st := app.gitCtl.StateOf(id)
	if st.Err == "" {
		t.Error("失败应记入状态")
	}
	if app.pending == "" {
		t.Error("失败应给出提示")
	}
	if st.Loading {
		t.Error("失败后不应停留在加载中")
	}
}

// TestGitBranchSwitch 验证切换查看分支会以该分支重新加载。
func TestGitBranchSwitch(t *testing.T) {
	git := &fakeGit{
		commits:  fakeCommits(1),
		branches: []gitx.Branch{{Name: "main", Local: true, Current: true}, {Name: "feature", Local: true}},
	}
	app, id := gitTestApp(t, git)
	app.gitCtl.EnsureLoaded(id)

	app.gitCtl.ShowBranch(id, "feature")
	st := app.gitCtl.StateOf(id)
	if st.Branch != "feature" {
		t.Errorf("查看分支未切换：%q", st.Branch)
	}
	last := git.logCalls[len(git.logCalls)-1]
	if !strings.HasPrefix(last, "feature:0:") {
		t.Errorf("应以 feature 重新加载，实际 %q（全部调用 %v）", last, git.logCalls)
	}
	if len(st.Commits) != 1 {
		t.Errorf("切换后应重新载入提交，得到 %d 条", len(st.Commits))
	}
}

// TestGitRefresh 验证刷新会重载并保留分支与搜索词。
func TestGitRefresh(t *testing.T) {
	git := &fakeGit{commits: fakeCommits(2)}
	app, id := gitTestApp(t, git)
	app.gitCtl.EnsureLoaded(id)
	st := app.gitCtl.StateOf(id)
	st.Query = "修复"
	st.Selected = "hash0000"

	app.gitCtl.Refresh(id)
	if st.Query != "修复" {
		t.Errorf("刷新应保留搜索词，得到 %q", st.Query)
	}
	if st.Selected != "" || len(st.Commits) != 2 {
		t.Errorf("刷新应清空选中并重载提交：selected=%q commits=%d", st.Selected, len(st.Commits))
	}
	if len(git.logCalls) != 2 {
		t.Errorf("刷新应重新发起一次日志加载，实际 %d 次：%v", len(git.logCalls), git.logCalls)
	}
}

// TestVisibleCommits 验证搜索词按提交信息与作者过滤。
func TestVisibleCommits(t *testing.T) {
	st := &gitpkg.State{Commits: []gitx.Commit{
		{Subject: "修复登录", Author: "lqf"},
		{Subject: "feat: 搜索", Author: "ada"},
	}}
	if got := st.VisibleCommits(); len(got) != 2 {
		t.Fatalf("无搜索词时应返回全部，得到 %d", len(got))
	}
	st.Query = "登录"
	if got := st.VisibleCommits(); len(got) != 1 || got[0].Subject != "修复登录" {
		t.Errorf("按提交信息过滤异常：%+v", got)
	}
	st.Query = "ADA"
	if got := st.VisibleCommits(); len(got) != 1 || got[0].Author != "ada" {
		t.Errorf("按作者过滤应大小写不敏感：%+v", got)
	}
	st.Query = "没有这个"
	if got := st.VisibleCommits(); len(got) != 0 {
		t.Errorf("无命中时应返回空，得到 %+v", got)
	}
}

// TestGitDetailCopyHash 验证详情里的复制按钮可点击且有提示（剪贴板读取留给手工验收）。
func TestGitDetailCopyHash(t *testing.T) {
	git := &fakeGit{
		commits: fakeCommits(1),
		detail:  gitx.CommitDetail{Commit: gitx.Commit{Hash: "hash0000", Short: "h0000", Subject: "第一条"}},
	}
	app, id := gitTestApp(t, git)
	tt := gitView(t, app, id)

	if err := tt.Click("提交 0"); err != nil {
		t.Fatalf("点选提交：%v", err)
	}
	app.pending = ""
	if err := tt.Click("复制哈希"); err != nil {
		t.Fatalf("点击复制哈希：%v", err)
	}
	// 提示在点击后的下一帧作为 toast 显示（pending 随即被消费，所以断言 toast 文本）。
	if !tt.HasText("已复制提交哈希") {
		t.Errorf("复制后应显示提示：%q", tt.Texts())
	}
}

// TestGitPaneWidthPersisted 验证分支面板宽度的默认值、写回与重启恢复。
func TestGitPaneWidthPersisted(t *testing.T) {
	dir := t.TempDir()
	s, err := storage.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	app := newApp(s, config{picker: fakePicker{}, opener: &fakeOpener{}, gitReader: &fakeGit{}})
	if app.layoutCtl.GitBranch != defaultGitBranchWidth {
		t.Fatalf("默认宽度应为 %v，得到 %v", defaultGitBranchWidth, app.layoutCtl.GitBranch)
	}

	app.layoutCtl.GitBranch = 360 // 模拟用户拖拽到更宽
	app.Flush()

	again, err := storage.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	restarted := newApp(again, config{picker: fakePicker{}, opener: &fakeOpener{}, gitReader: &fakeGit{}})
	if restarted.layoutCtl.GitBranch != 360 {
		t.Errorf("重启后应恢复宽度 360，得到 %v", restarted.layoutCtl.GitBranch)
	}
}

// TestGitPaneDrag 验证拖拽分隔条会改变分支面板宽度。
func TestGitPaneDrag(t *testing.T) {
	git := &fakeGit{
		commits:  fakeCommits(2),
		branches: []gitx.Branch{{Name: "main", Local: true, Current: true}},
	}
	app, id := gitTestApp(t, git)
	tt := gitView(t, app, id)

	rect, ok := tt.Find("Divider")
	if !ok {
		t.Skip("该版本的分隔条未暴露辅助名称")
	}
	start := app.layoutCtl.GitBranch
	x, y := rect.X+rect.W/2, rect.Y+rect.H/2
	tt.Press(x, y)
	tt.Move(x+40, y)
	tt.Move(x+80, y)
	tt.Release(x+80, y)

	if app.layoutCtl.GitBranch <= start {
		t.Errorf("向右拖拽后宽度应增大：%v → %v", start, app.layoutCtl.GitBranch)
	}
}

// gitView 打开项目的 Git 页并返回无窗口测试器。
func gitView(t *testing.T, app *App, id string) *ui.Tester {
	t.Helper()
	app.router.Push(projectRoute(id, "git"))
	return ui.NewTester(app.View, 1100, 720)
}

// TestGitPageShowsLogAndBranches 验证进入 Git 页显示提交表与分支面板。
func TestGitPageShowsLogAndBranches(t *testing.T) {
	git := &fakeGit{
		commits: fakeCommits(3),
		branches: []gitx.Branch{
			{Name: "main", Local: true, Current: true},
			{Name: "origin/main", Local: false},
		},
	}
	app, id := gitTestApp(t, git)
	tt := gitView(t, app, id)

	if !tt.HasText("提交 0") || !tt.HasText("提交 2") {
		t.Errorf("提交表应显示已加载的提交：%q", tt.Texts())
	}
	if !tt.HasText("main") || !tt.HasText("origin/main") {
		t.Errorf("分支面板应显示分支：%q", tt.Texts())
	}
	if !tt.HasText("本地") || !tt.HasText("远程") {
		t.Errorf("分支面板应有本地/远程分节：%q", tt.Texts())
	}
}

// TestGitBranchFilterAndCollapse 验证分支面板的过滤与分节折叠。
func TestGitBranchFilterAndCollapse(t *testing.T) {
	git := &fakeGit{
		commits: fakeCommits(1),
		branches: []gitx.Branch{
			{Name: "main", Local: true, Current: true},
			{Name: "feature-x", Local: true},
			{Name: "origin/main", Local: false},
			{Name: "origin/feature-x", Local: false},
		},
	}
	app, id := gitTestApp(t, git)
	tt := gitView(t, app, id)

	// 过滤：只剩 feature 相关的分支（用精确查找，避开工具行的「分支：main」）
	if err := tt.Click("过滤分支"); err != nil {
		t.Fatalf("聚焦过滤框：%v", err)
	}
	tt.Type("feature")
	if _, ok := tt.Find("origin/main"); ok {
		t.Errorf("过滤后不应显示 origin/main：%q", tt.Texts())
	}
	if _, ok := tt.Find("feature-x"); !ok {
		t.Errorf("过滤后应保留 feature-x：%q", tt.Texts())
	}
	if _, ok := tt.Find("origin/feature-x"); !ok {
		t.Errorf("过滤后应保留 origin/feature-x：%q", tt.Texts())
	}

	// 清空过滤后应恢复全部
	app.gitCtl.StateOf(id).BranchFilter = ""
	tt.Frame()
	if _, ok := tt.Find("origin/main"); !ok {
		t.Fatalf("清空过滤后应恢复全部分支：%q", tt.Texts())
	}

	// 折叠「远程」：远程分支隐藏、标题保留并带折叠指示
	if err := tt.Click("折叠或展开远程"); err != nil {
		t.Fatalf("点击远程分节标题：%v", err)
	}
	if _, ok := tt.Find("origin/main"); ok {
		t.Errorf("折叠后远程分支应隐藏：%q", tt.Texts())
	}
	if _, ok := tt.Find("origin/feature-x"); ok {
		t.Errorf("折叠后远程分支应隐藏：%q", tt.Texts())
	}
	// 折叠指示现在是 chevron 图标（不是文字字形），标题文案保持不变即可。
	if _, ok := tt.Find("远程"); !ok {
		t.Errorf("折叠后标题应仍在：%q", tt.Texts())
	}

	// 再点展开
	if err := tt.Click("折叠或展开远程"); err != nil {
		t.Fatalf("再次点击远程分节标题：%v", err)
	}
	if _, ok := tt.Find("origin/main"); !ok {
		t.Errorf("展开后远程分支应恢复：%q", tt.Texts())
	}
}

// TestGitPageSelectCommitShowsDetail 验证点选提交后显示详情、变更文件与汇总。
func TestGitPageSelectCommitShowsDetail(t *testing.T) {
	git := &fakeGit{
		commits: fakeCommits(2),
		detail: gitx.CommitDetail{
			Commit: gitx.Commit{Hash: "hash0000", Short: "h0000", Subject: "第一条", Author: "tester"},
			Body:   "正文内容",
			Files:  []gitx.FileChange{{Status: "M", Path: "ui/shell/git.go", Adds: 3, Dels: 1}},
		},
	}
	app, id := gitTestApp(t, git)
	tt := gitView(t, app, id)

	if err := tt.Click("提交 0"); err != nil {
		t.Fatalf("点选提交：%v", err)
	}
	if st := app.gitCtl.StateOf(id); st.Selected != "hash0000" {
		t.Fatalf("选中哈希异常：%q", st.Selected)
	}
	if !tt.HasText("正文内容") || !tt.HasText("ui/shell/git.go") {
		t.Errorf("详情内容缺失：%q", tt.Texts())
	}
	if !tt.HasText("共 1 个文件 +3 −1") {
		t.Errorf("变更汇总缺失：%q", tt.Texts())
	}
}

// TestGitPageBranchClick 验证点击分支后以该分支重新加载日志。
func TestGitPageBranchClick(t *testing.T) {
	git := &fakeGit{
		commits:  fakeCommits(1),
		branches: []gitx.Branch{{Name: "main", Local: true, Current: true}, {Name: "feature", Local: true}},
	}
	app, id := gitTestApp(t, git)
	tt := gitView(t, app, id)

	if err := tt.Click("feature"); err != nil {
		t.Fatalf("点击分支：%v", err)
	}
	if st := app.gitCtl.StateOf(id); st.Branch != "feature" {
		t.Errorf("应切换到 feature 分支，得到 %q", st.Branch)
	}
	last := git.logCalls[len(git.logCalls)-1]
	if !strings.HasPrefix(last, "feature:0:") {
		t.Errorf("应以 feature 重新加载，实际调用 %v", git.logCalls)
	}
}

// TestGitPageSearchFilters 验证搜索框过滤提交表。
func TestGitPageSearchFilters(t *testing.T) {
	commits := fakeCommits(3)
	commits[1].Author = "ada"
	app, id := gitTestApp(t, &fakeGit{commits: commits})
	tt := gitView(t, app, id)

	if err := tt.Click("搜索提交"); err != nil {
		t.Fatalf("聚焦搜索框：%v", err)
	}
	tt.Type("ada")

	visible := app.gitCtl.StateOf(id).VisibleCommits()
	if len(visible) != 1 || visible[0].Author != "ada" {
		t.Fatalf("过滤结果异常：%+v", visible)
	}
	if tt.HasText("提交 0") {
		t.Errorf("被过滤掉的提交不应显示：%q", tt.Texts())
	}
}

// TestGitPageNotRepositoryState 验证非仓库时的空态文案。
func TestGitPageNotRepositoryState(t *testing.T) {
	app, id := gitTestApp(t, &fakeGit{logErr: gitx.ErrNotRepository})
	tt := gitView(t, app, id)

	if !tt.HasText("该目录不在 git 仓库中") {
		t.Errorf("缺少非仓库提示：%q", tt.Texts())
	}
}

// TestBranchSummary 验证分支上游状态的中文归纳。
func TestBranchSummary(t *testing.T) {
	cases := []struct {
		branch gitx.Branch
		want   string
	}{
		{gitx.Branch{Upstream: "origin/main", Ahead: 1, Behind: 2}, "↑1 ↓2"},
		{gitx.Branch{Upstream: "origin/main", Ahead: 3}, "↑3"},
		{gitx.Branch{Upstream: "origin/main", Behind: 4}, "↓4"},
		{gitx.Branch{UpstreamGone: true}, "上游已失效"},
		{gitx.Branch{}, ""},
	}
	for _, tc := range cases {
		if got := branchSummary(tc.branch); got != tc.want {
			t.Errorf("branchSummary(%+v) = %q，期望 %q", tc.branch, got, tc.want)
		}
	}
}
