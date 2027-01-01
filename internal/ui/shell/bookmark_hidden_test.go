// 文件：internal/ui/shell/bookmark_hidden_test.go
// 功能：隐藏书签的验收测试：新建隐藏书签写入密码库密文、磁盘与数据文件里没有明文、
//       电脑密码门禁（空密码 / 错误密码 / 正确密码 / 重新上锁 / 闲置超时 / 平台不支持）、
//       解锁态下编辑隐藏书签、移出隐藏后清理密文、退出时自动上锁。
// 作者：Portal
// 日期：2026-12-31

package shell

import (
	"os"
	"strings"
	"testing"
	"time"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/platform/systemauth"
	"cc.banmao.portal/portal/internal/storage"
	"cc.banmao.portal/portal/internal/ui/bookmarkstate"
)

// TestBookmarkHiddenSaveSealsToVault 验证新建隐藏书签：敏感字段写入密码库密文，
// 内存与磁盘上都只剩占位（无明文地址与标题）。
func TestBookmarkHiddenSaveSealsToVault(t *testing.T) {
	secrets := &fakeSecrets{}
	app, s, tt := bookmarkApp(t, config{secrets: secrets})

	// 切到隐藏视图（未解锁显示门禁），点页头的「新建隐藏书签」打开弹层。
	if err := tt.Click("隐藏"); err != nil {
		t.Fatalf("进入隐藏视图：%v", err)
	}
	if err := tt.Click("新建隐藏书签"); err != nil {
		t.Fatalf("打开新建隐藏书签：%v", err)
	}
	ed := app.bookmarkCtl.Editor
	if !ed.Open || !ed.Hidden {
		t.Fatalf("应打开隐藏书签新建弹层：%+v", ed)
	}
	if !tt.HasText("隐藏书签的地址、标题与摘要以密文保存进密码库") {
		t.Errorf("弹层应提示密文保存：%q", tt.Texts())
	}

	app.bookmarkCtl.Editor.URL = "https://secret.example.com/login"
	app.bookmarkCtl.Editor.Title = "内部后台"
	app.bookmarkCtl.Editor.Summary = "只给自己看的地址"
	app.bookmarkCtl.Editor.Category = "工作"
	tt.Frame()
	if err := tt.Click("保存书签"); err != nil {
		t.Fatalf("提交隐藏书签：%v", err)
	}
	if app.bookmarkCtl.Editor.Open || app.bookmarkCtl.Editor.Err != "" {
		t.Fatalf("保存隐藏书签应成功：%+v", app.bookmarkCtl.Editor)
	}

	list := s.BookmarkList()
	if len(list) != 1 {
		t.Fatalf("应有 1 条书签，得到 %d", len(list))
	}
	id := list[0].ID
	if !list[0].Hidden || list[0].URL != "" || list[0].Title != "" {
		t.Fatalf("内存里应只剩隐藏占位：%+v", list[0])
	}
	ref := storage.HiddenBookmarkRef(id)
	raw, ok := secrets.items[ref]
	if !ok || raw == "" {
		t.Fatalf("密码库应写入密文：%+v", secrets.items)
	}
	decoded, err := storage.DecodeBookmarkSecret(raw)
	if err != nil {
		t.Fatalf("密文应可解码：%v", err)
	}
	if decoded.URL != "https://secret.example.com/login" || decoded.Title != "内部后台" ||
		decoded.Summary != "只给自己看的地址" || decoded.Category != "工作" {
		t.Errorf("密文内容不符：%+v", decoded)
	}
	// 注：测试用的 fakeSecrets 是内存明文替身，写入的内容就是 EncodeBookmarkSecret 的
	// JSON 原文，真正的加密封装发生在真实密码库实现里；这里只校验磁盘与内存状态无明文。

	// 磁盘上的数据文件不应出现明文地址、标题或摘要。
	data, err := os.ReadFile(s.Path())
	if err != nil {
		t.Fatalf("读取数据文件：%v", err)
	}
	for _, secret := range []string{"secret.example.com", "内部后台", "只给自己看的地址"} {
		if strings.Contains(string(data), secret) {
			t.Errorf("portal.json 不应含明文 %q", secret)
		}
	}

	// 未解锁时隐藏视图仍停在门禁，列表里看不到标题；解锁后可见。
	tt.Frame()
	if tt.HasText("内部后台") {
		t.Errorf("未解锁不应显示隐藏书签标题：%q", tt.Texts())
	}
}

// TestBookmarkHiddenSaveRejectsUnavailableStore 验证密码存储不可用时拒绝保存隐藏书签。
func TestBookmarkHiddenSaveRejectsUnavailableStore(t *testing.T) {
	secrets := &fakeSecrets{unsupported: true}
	app, s, tt := bookmarkApp(t, config{secrets: secrets})
	app.openBookmarkCreate(true)
	app.bookmarkCtl.Editor.URL = "https://secret.example.com"
	app.bookmarkCtl.Editor.Title = "秘密"
	tt.Frame()
	if err := tt.Click("保存书签"); err != nil {
		t.Fatalf("提交隐藏书签：%v", err)
	}
	if !app.bookmarkCtl.Editor.Open {
		t.Error("失败后应保持弹层")
	}
	if got := app.bookmarkCtl.Editor.Err; got != "当前环境没有可用的密码存储，无法保存隐藏书签" {
		t.Errorf("应提示无可用密码存储，得到 %q", got)
	}
	if len(s.BookmarkList()) != 0 {
		t.Errorf("不应写入书签：%+v", s.BookmarkList())
	}
}

// TestBookmarkHiddenGateFlow 验证门禁全流程：空密码 / 错误密码 / 正确密码解锁读回明文 /
// 手动重新上锁 / 闲置超时自动上锁 / 平台不支持的提示。
func TestBookmarkHiddenGateFlow(t *testing.T) {
	secrets := &fakeSecrets{}
	auth := &fakeDeviceAuth{password: "right", available: true}
	app, s, tt := bookmarkApp(t, config{secrets: secrets, systemAuth: auth})

	// 先造一条隐藏书签（走存储 + 密文，和界面保存的结果一致）。
	created, err := s.AddHiddenBookmark(domain.Bookmark{URL: "https://secret.example.com", Title: "内部后台"})
	if err != nil {
		t.Fatalf("添加隐藏书签：%v", err)
	}
	raw, err := storage.EncodeBookmarkSecret(created.Sensitive())
	if err != nil {
		t.Fatalf("编码密文：%v", err)
	}
	if err := secrets.Set(storage.HiddenBookmarkRef(created.ID), raw); err != nil {
		t.Fatalf("写入密文：%v", err)
	}
	s.SealHiddenBookmark(created.ID)
	app.persistBookmarks()

	// 进入隐藏视图：显示门禁。
	if err := tt.Click("隐藏"); err != nil {
		t.Fatalf("进入隐藏视图：%v", err)
	}
	if app.bookmarkCtl.Gate.Status != bookmarkstate.GateIdle {
		t.Fatalf("初始门禁应为未验证：%d", app.bookmarkCtl.Gate.Status)
	}
	if !tt.HasText("隐藏书签需要电脑密码") || !tt.HasText("解锁隐藏书签") {
		t.Fatalf("应显示门禁：%q", tt.Texts())
	}

	// 空密码：提示请输入。
	if err := tt.Click("解锁隐藏书签"); err != nil {
		t.Fatalf("空密码提交：%v", err)
	}
	if got := app.bookmarkCtl.Gate.Err; got != "请输入电脑密码" {
		t.Errorf("空密码应提示，得到 %q", got)
	}
	if auth.calls != 0 {
		t.Errorf("空密码不应调用系统校验：%d", auth.calls)
	}

	// 错误密码：提示不正确、清空草稿、回到未验证。
	app.bookmarkCtl.Gate.Password = "wrong"
	tt.Frame()
	if err := tt.Click("解锁隐藏书签"); err != nil {
		t.Fatalf("错误密码提交：%v", err)
	}
	if got := app.bookmarkCtl.Gate.Err; got != "电脑密码不正确" {
		t.Errorf("错误密码应提示，得到 %q", got)
	}
	if app.bookmarkCtl.Gate.Status != bookmarkstate.GateIdle {
		t.Errorf("失败后门禁应回到未验证：%d", app.bookmarkCtl.Gate.Status)
	}
	if app.bookmarkCtl.Gate.Password != "" {
		t.Errorf("失败后应清空密码草稿：%q", app.bookmarkCtl.Gate.Password)
	}
	tt.Frame()
	if !tt.HasText("电脑密码不正确") {
		t.Errorf("门禁上应显示错误文案：%q", tt.Texts())
	}

	// 正确密码：解锁并读回隐藏书签明文。
	app.bookmarkCtl.Gate.Password = "right"
	tt.Frame()
	if err := tt.Click("解锁隐藏书签"); err != nil {
		t.Fatalf("正确密码提交：%v", err)
	}
	g := app.bookmarkCtl.Gate
	if g.Status != bookmarkstate.GateOpen || g.Password != "" || g.Err != "" || g.UnlockedAt.IsZero() {
		t.Fatalf("解锁后门禁状态不符：%+v", g)
	}
	if got, _ := s.BookmarkByID(created.ID); got.URL != "https://secret.example.com" || got.Title != "内部后台" {
		t.Fatalf("解锁后应读回明文：%+v", got)
	}
	tt.Frame()
	if !tt.HasText("内部后台") || !tt.HasText("secret.example.com") {
		t.Errorf("解锁后应显示隐藏书签内容：%q", tt.Texts())
	}
	if !tt.HasText("重新上锁") {
		t.Errorf("解锁后页头应出现重新上锁按钮：%q", tt.Texts())
	}

	// 手动重新上锁：清空明文并回到门禁。
	if err := tt.Click("重新上锁隐藏书签"); err != nil {
		t.Fatalf("重新上锁：%v", err)
	}
	if app.bookmarkCtl.Gate.Status != bookmarkstate.GateIdle {
		t.Errorf("重新上锁后应为未验证：%d", app.bookmarkCtl.Gate.Status)
	}
	if got, _ := s.BookmarkByID(created.ID); got.URL != "" || got.Title != "" {
		t.Errorf("重新上锁后内存应清空明文：%+v", got)
	}
	tt.Frame()
	if !tt.HasText("隐藏书签需要电脑密码") || tt.HasText("内部后台") {
		t.Errorf("重新上锁后应回到门禁：%q", tt.Texts())
	}

	// 再解锁一次，再把解锁时间拨到 6 分钟前：下一帧自动上锁。
	app.bookmarkCtl.Gate.Password = "right"
	tt.Frame()
	if err := tt.Click("解锁隐藏书签"); err != nil {
		t.Fatalf("再次解锁：%v", err)
	}
	if app.bookmarkCtl.Gate.Status != bookmarkstate.GateOpen {
		t.Fatalf("应已解锁：%d", app.bookmarkCtl.Gate.Status)
	}
	app.bookmarkCtl.Gate.UnlockedAt = time.Now().Add(-6 * time.Minute)
	tt.Frame()
	if app.bookmarkCtl.Gate.Status != bookmarkstate.GateIdle {
		t.Errorf("闲置超时应自动上锁，得到 %d", app.bookmarkCtl.Gate.Status)
	}
	if got, _ := s.BookmarkByID(created.ID); got.URL != "" {
		t.Errorf("超时上锁后应清空明文：%+v", got)
	}

	// 平台不支持：门禁提示。
	auth.available = false
	app.bookmarkCtl.Gate.Password = "right"
	tt.Frame()
	app.submitBookmarkGate()
	if got := app.bookmarkCtl.Gate.Err; got != "当前平台不支持校验电脑密码" {
		t.Errorf("不支持平台应提示，得到 %q", got)
	}
	if app.bookmarkCtl.Gate.Status != bookmarkstate.GateIdle {
		t.Errorf("不支持平台不应进入校验中：%d", app.bookmarkCtl.Gate.Status)
	}

	// 系统能力暂不可用：提示重试。
	auth.available = true
	auth.unavailable = true
	app.bookmarkCtl.Gate.Password = "right"
	tt.Frame()
	app.submitBookmarkGate()
	if got := app.bookmarkCtl.Gate.Err; got != "暂时无法校验电脑密码，请重试" {
		t.Errorf("暂不可用应提示重试，得到 %q", got)
	}
	if app.bookmarkCtl.Gate.Status != bookmarkstate.GateIdle {
		t.Errorf("校验失败后应回到未验证：%d", app.bookmarkCtl.Gate.Status)
	}
}

// TestBookmarkHiddenEditAndUnhide 验证解锁态下编辑隐藏书签会同步密文，
// 取消「隐藏」后转为普通书签并清掉密码库条目。
func TestBookmarkHiddenEditAndUnhide(t *testing.T) {
	secrets := &fakeSecrets{}
	auth := &fakeDeviceAuth{password: "right", available: true}
	app, s, tt := bookmarkApp(t, config{secrets: secrets, systemAuth: auth})

	// 用界面新建一条隐藏书签（走 sealHiddenBookmark 全流程）。
	useBookmarkListLayout(t, app, tt)
	app.openBookmarkCreate(true)
	app.bookmarkCtl.Editor.URL = "https://secret.example.com"
	app.bookmarkCtl.Editor.Title = "旧标题"
	tt.Frame()
	if err := tt.Click("保存书签"); err != nil {
		t.Fatalf("保存隐藏书签：%v", err)
	}
	id := s.BookmarkList()[0].ID
	ref := storage.HiddenBookmarkRef(id)

	// 解锁隐藏视图。
	tt.Click("隐藏")
	tt.Frame()
	app.bookmarkCtl.Gate.Password = "right"
	tt.Frame()
	if err := tt.Click("解锁隐藏书签"); err != nil {
		t.Fatalf("解锁：%v", err)
	}
	if !tt.HasText("旧标题") {
		t.Fatalf("解锁后应显示旧标题：%q", tt.Texts())
	}

	// 编辑：改标题与摘要，保存后密文同步更新、内存占位重新封存。
	if err := tt.Click("编辑书签：旧标题"); err != nil {
		t.Fatalf("编辑隐藏书签：%v", err)
	}
	app.bookmarkCtl.Editor.Title = "新标题"
	app.bookmarkCtl.Editor.Summary = "新摘要"
	tt.Frame()
	if err := tt.Click("保存书签"); err != nil {
		t.Fatalf("提交编辑：%v", err)
	}
	decoded, err := storage.DecodeBookmarkSecret(secrets.items[ref])
	if err != nil || decoded.Title != "新标题" || decoded.Summary != "新摘要" {
		t.Errorf("密文应更新为新内容：%+v err=%v", decoded, err)
	}
	// 门禁仍开着：persistBookmarks 后会把密文读回，界面继续显示新标题。
	tt.Frame()
	if !tt.HasText("新标题") {
		t.Errorf("保存后应继续显示新标题：%q", tt.Texts())
	}
	if got, _ := s.BookmarkByID(id); !got.Hidden || got.URL == "" {
		t.Errorf("解锁态下内存里应保留明文：%+v", got)
	}

	// 移出隐藏：取消勾选「隐藏书签」后保存。
	if err := tt.Click("编辑书签：新标题"); err != nil {
		t.Fatalf("再次编辑：%v", err)
	}
	app.bookmarkCtl.Editor.Hidden = false
	tt.Frame()
	if err := tt.Click("保存书签"); err != nil {
		t.Fatalf("提交移出隐藏：%v", err)
	}
	if _, ok := secrets.items[ref]; ok {
		t.Errorf("移出隐藏后应清理密码库条目：%+v", secrets.items)
	}
	if !hasString(secrets.deletes, ref) {
		t.Errorf("应记录删除操作：%v", secrets.deletes)
	}
	got, ok := s.BookmarkByID(id)
	if !ok || got.Hidden || got.URL != "https://secret.example.com" || got.Title != "新标题" {
		t.Fatalf("应转为普通书签：%+v ok=%v", got, ok)
	}
	tt.Frame()
	data, err := os.ReadFile(s.Path())
	if err != nil {
		t.Fatalf("读取数据文件：%v", err)
	}
	if !strings.Contains(string(data), "secret.example.com") {
		t.Error("移出隐藏后地址应明文落盘")
	}
}

// TestBookmarkHiddenFlushLocks 验证退出 Flush 会停掉分享服务、清空门禁与内存明文，
// 且磁盘上不残留隐藏书签明文。
func TestBookmarkHiddenFlushLocks(t *testing.T) {
	secrets := &fakeSecrets{}
	auth := &fakeDeviceAuth{password: "right", available: true}
	app, s, tt := bookmarkApp(t, config{secrets: secrets, systemAuth: auth})
	created, err := s.AddHiddenBookmark(domain.Bookmark{URL: "https://secret.example.com", Title: "内部后台"})
	if err != nil {
		t.Fatalf("添加隐藏书签：%v", err)
	}
	raw, _ := storage.EncodeBookmarkSecret(created.Sensitive())
	secrets.Set(storage.HiddenBookmarkRef(created.ID), raw)
	s.SealHiddenBookmark(created.ID)
	app.persistBookmarks()

	// 解锁门禁并启动分享服务。
	app.bookmarkCtl.Gate.Status = bookmarkstate.GateOpen
	app.bookmarkCtl.Gate.UnlockedAt = time.Now()
	app.openHiddenBookmarks()
	if _, err := app.ensureShareServer(); err != nil {
		t.Fatalf("启动分享服务：%v", err)
	}
	tt.Frame()
	if app.bookmarkCtl.Gate.Status != bookmarkstate.GateOpen {
		t.Fatalf("应处于解锁态：%d", app.bookmarkCtl.Gate.Status)
	}

	app.Flush()
	if app.bookmarkCtl.Gate.Status != bookmarkstate.GateIdle {
		t.Errorf("Flush 后门禁应清空：%d", app.bookmarkCtl.Gate.Status)
	}
	if app.shareSrv != nil && app.shareSrv.Running() {
		t.Error("Flush 后分享服务应停止")
	}
	if got, _ := s.BookmarkByID(created.ID); got.URL != "" || got.Title != "" {
		t.Errorf("Flush 后内存应封存明文：%+v", got)
	}
	data, err := os.ReadFile(s.Path())
	if err != nil {
		t.Fatalf("读取数据文件：%v", err)
	}
	for _, secret := range []string{"secret.example.com", "内部后台"} {
		if strings.Contains(string(data), secret) {
			t.Errorf("Flush 后 portal.json 不应含明文 %q", secret)
		}
	}
}

// TestBookmarkResetSession 验证会话重置（从备份恢复后）清空书签会话状态与门禁、
// 封存隐藏书签并重新同步设置草稿。
func TestBookmarkResetSession(t *testing.T) {
	app, s, _ := bookmarkApp(t, config{})
	seedBookmark(t, s, domain.Bookmark{URL: "https://a.example.com", Title: "A"})
	app.bookmarkCtl.List.View = domain.BookmarkViewFavorite
	app.bookmarkCtl.List.Category = "学习"
	app.bookmarkCtl.List.Query = "a"
	app.bookmarkCtl.Gate.Status = bookmarkstate.GateOpen
	app.bookmarkCtl.Editor = bookmarkstate.EditorState{Open: true, URL: "https://x.example.com"}
	app.bookmarkCtl.Poster = bookmarkstate.PosterState{Open: true, BookmarkID: "x"}
	app.bookmarkCtl.Share = bookmarkstate.ShareState{Open: true, BookmarkID: "x"}

	app.resetSession()
	if app.bookmarkCtl.List.View != domain.BookmarkViewAll {
		t.Errorf("视图应重置为全部，得到 %q", app.bookmarkCtl.List.View)
	}
	if app.bookmarkCtl.List.Category != "" || app.bookmarkCtl.List.Query != "" {
		t.Errorf("筛选应清空：%+v", app.bookmarkCtl.List)
	}
	if app.bookmarkCtl.Gate.Status != bookmarkstate.GateIdle {
		t.Errorf("门禁应回到未验证：%d", app.bookmarkCtl.Gate.Status)
	}
	if app.bookmarkCtl.Editor.Open || app.bookmarkCtl.Poster.Open || app.bookmarkCtl.Share.Open {
		t.Errorf("弹层应全部关闭：%+v %+v %+v", app.bookmarkCtl.Editor, app.bookmarkCtl.Poster, app.bookmarkCtl.Share)
	}
	if app.formsCtl.BookmarkShareTTL != "60" || app.formsCtl.BookmarkSharePort != "0" {
		t.Errorf("设置草稿应重新同步：%+v", app.formsCtl)
	}
}

// TestBookmarkHiddenGatePlatformErrors 验证门禁校验的错误分类映射：
// 未支持、缺系统账号等错误都给出确定文案，且不泄露密码。
func TestBookmarkHiddenGatePlatformErrors(t *testing.T) {
	cases := []struct {
		name           string
		auth           systemauth.Verifier
		want           string
		clearsPassword bool
	}{
		{"nil 校验器", nil, "当前平台不支持校验电脑密码", false},
		{"不支持", &fakeDeviceAuth{available: false}, "当前平台不支持校验电脑密码", false},
		{"错误密码", &fakeDeviceAuth{password: "right", available: true}, "电脑密码不正确", true},
		{"暂不可用", &fakeDeviceAuth{available: true, unavailable: true}, "暂时无法校验电脑密码，请重试", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app, _ := testApp(t, config{secrets: &fakeSecrets{}})
			app.systemAuth = tc.auth
			app.bookmarkCtl.Gate.Password = "wrong"
			app.submitBookmarkGate()
			if got := app.bookmarkCtl.Gate.Err; got != tc.want {
				t.Errorf("错误文案为 %q，期望 %q", got, tc.want)
			}
			// 只有真正进入异步校验的分支才会在回调里清空草稿；提前返回的分支保留输入。
			if tc.clearsPassword && app.bookmarkCtl.Gate.Password != "" {
				t.Errorf("失败后应清空密码，得到 %q", app.bookmarkCtl.Gate.Password)
			}
			if !tc.clearsPassword && app.bookmarkCtl.Gate.Password != "wrong" {
				t.Errorf("提前返回不应清空密码，得到 %q", app.bookmarkCtl.Gate.Password)
			}
			if strings.Contains(app.bookmarkCtl.Gate.Err, "wrong") {
				t.Errorf("错误文案不应包含密码：%q", app.bookmarkCtl.Gate.Err)
			}
		})
	}
}
