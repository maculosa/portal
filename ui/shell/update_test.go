package shell

import (
	"context"
	"errors"
	"testing"

	"github.com/egoist/mygo/ui"

	"portal/core"
	"portal/store"
)

// fakeUpdater 是内存里的更新源：脚本化返回最新版本或错误，并记录调用次数。
type fakeUpdater struct {
	info  core.UpdateInfo // 要返回的最新版本
	err   error           // 非空时 Latest 返回它
	calls int             // 调用次数
}

// Latest 记录一次调用并返回脚本化的结果。
func (f *fakeUpdater) Latest(ctx context.Context) (core.UpdateInfo, error) {
	f.calls++
	return f.info, f.err
}

// updateApp 构造带注入更新源与钥匙串、并停在「关于 Portal」分类的应用与测试器。
func updateApp(t *testing.T, upd *fakeUpdater, sec *fakeSecrets) (*App, *ui.Tester) {
	t.Helper()
	app, _ := testApp(t, config{updater: upd, secrets: sec})
	app.termApps, app.editorApps = appCandidates()
	tt := ui.NewTester(app.settingsView, settingsWindowWidth, settingsWindowHeight)
	openSettingsSection(t, tt, "关于 Portal")
	return app, tt
}

// TestCompareVersions 验证版本比较：数字段从左到右，段数不同时缺的按 0，
// 段内非数字后缀（预发布标识）忽略。
func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"v0.3.0", "0.2.0", 1},
		{"0.2.0", "v0.2.0", 0},
		{"0.2.0", "0.3.0", -1},
		{"1.0", "1.0.0", 0},
		{"1.0.1", "1.0", 1},
		{"1.2.10", "1.2.9", 1},
		{"0.2.0-rc1", "0.2.0", 0},
	}
	for _, c := range cases {
		got := compareVersions(c.a, c.b)
		if (got > 0) != (c.want > 0) || (got < 0) != (c.want < 0) {
			t.Errorf("compareVersions(%q, %q) = %d，期望符号 %d", c.a, c.b, got, c.want)
		}
	}
}

// TestVersionNewer 验证是否「更新」的判断，以及开发构建不参与比较。
func TestVersionNewer(t *testing.T) {
	cases := []struct {
		latest, current string
		want            bool
	}{
		{"v0.3.0", "0.2.0", true},
		{"0.2.0", "0.3.0", false},
		{"v0.2.0", "0.2.0", false},
		{"v0.3.0", "dev", false}, // 当前是开发构建
		{"dev", "0.2.0", false},  // 更新源给的是开发标识
	}
	for _, c := range cases {
		if got := versionNewer(c.latest, c.current); got != c.want {
			t.Errorf("versionNewer(%q, %q) = %v，期望 %v", c.latest, c.current, got, c.want)
		}
	}
}

// TestUpdateResultText 验证检查结果文案的各分支（当前版本手工传入，便于覆盖有更新 / 无更新的分支）。
func TestUpdateResultText(t *testing.T) {
	newer := core.UpdateInfo{Version: "v0.3.0"}
	cases := []struct {
		name  string
		cur   string
		done  bool
		info  core.UpdateInfo
		err   error
		errTx string
		want  string
	}{
		{"未检查", "0.2.0", false, core.UpdateInfo{}, nil, "", ""},
		{"有更新", "0.2.0", true, newer, nil, "", "发现新版本 v0.3.0（当前 v0.2.0）"},
		{"已最新", "0.3.0", true, newer, nil, "", "已是最新版本（v0.3.0）"},
		{"开发构建", "dev", true, newer, nil, "", "更新源最新版本：v0.3.0"},
		{"检查失败", "0.2.0", true, core.UpdateInfo{}, errors.New("x"), "网络不可达", "检查失败：网络不可达"},
	}
	for _, c := range cases {
		got := updateResultText(c.cur, c.done, c.info, c.err, c.errTx)
		if got != c.want {
			t.Errorf("%s：得到 %q，期望 %q", c.name, got, c.want)
		}
	}
}

// TestUpdateSectionRenders 验证「关于 Portal」里有版本行与「检查更新」按钮、访问令牌控件。
func TestUpdateSectionRenders(t *testing.T) {
	app, tt := updateApp(t, &fakeUpdater{}, &fakeSecrets{})
	_ = app
	for _, want := range []string{"Portal", "检查更新", "访问令牌", "保存令牌", "清除令牌"} {
		if !tt.HasText(want) {
			t.Errorf("关于页应显示 %q：%q", want, tt.Texts())
		}
	}
	// 还没检查时不应出现结果文案
	if tt.HasText("已是最新版本") || tt.HasText("发现新版本") {
		t.Errorf("未检查时不应显示结果：%q", tt.Texts())
	}
}

// TestCheckForUpdateShowsRelease 验证点「检查更新」触发查询并显示更新源上的最新版本。
// 测试构建的版本是 dev，因此只报最新版本、不判断新旧。
func TestCheckForUpdateShowsRelease(t *testing.T) {
	upd := &fakeUpdater{info: core.UpdateInfo{Version: "v9.9.9", URL: "https://gitcode.com/x/releases/9"}}
	_, tt := updateApp(t, upd, &fakeSecrets{})

	if err := tt.Click("检查更新"); err != nil {
		t.Fatalf("点击检查更新：%v", err)
	}
	if upd.calls != 1 {
		t.Errorf("应查询一次更新源，得到 %d", upd.calls)
	}
	if !tt.HasText("更新源最新版本：v9.9.9") {
		t.Errorf("应显示最新版本：%q", tt.Texts())
	}
	if !tt.HasText("打开发布页") {
		t.Errorf("有发布页地址时应给出打开按钮：%q", tt.Texts())
	}
}

// TestCheckForUpdateAuthError 验证鉴权失败时的提示引导用户填写访问令牌。
func TestCheckForUpdateAuthError(t *testing.T) {
	_, tt := updateApp(t, &fakeUpdater{err: core.ErrUpdateAuth}, &fakeSecrets{})
	if err := tt.Click("检查更新"); err != nil {
		t.Fatalf("点击检查更新：%v", err)
	}
	if !tt.HasText("检查失败：更新源需要有效的访问令牌，请在下方填写后重试") {
		t.Errorf("鉴权失败应给出令牌提示：%q", tt.Texts())
	}
}

// TestCheckForUpdateNoRelease 验证没有发布版本时的提示。
func TestCheckForUpdateNoRelease(t *testing.T) {
	_, tt := updateApp(t, &fakeUpdater{err: core.ErrUpdateNoRelease}, &fakeSecrets{})
	if err := tt.Click("检查更新"); err != nil {
		t.Fatalf("点击检查更新：%v", err)
	}
	if !tt.HasText("检查失败：更新源上还没有发布版本") {
		t.Errorf("无发布版本应给出对应提示：%q", tt.Texts())
	}
}

// TestUpdateTokenSavedAndCleared 验证访问令牌草稿只在点「保存令牌」后进钥匙串，清除需确认。
func TestUpdateTokenSavedAndCleared(t *testing.T) {
	sec := &fakeSecrets{}
	app, tt := updateApp(t, &fakeUpdater{}, sec)

	if err := tt.Click("更新源访问令牌"); err != nil {
		t.Fatalf("聚焦令牌输入框：%v", err)
	}
	tt.Type("tok-abc")
	if _, err := sec.Get(store.UpdateSecretRef); !errors.Is(err, core.ErrNoSecret) {
		t.Errorf("未点保存前钥匙串不应有令牌，得到 %v", err)
	}

	if err := tt.Click("保存更新源访问令牌"); err != nil {
		t.Fatalf("点击保存令牌：%v", err)
	}
	if got, _ := sec.Get(store.UpdateSecretRef); got != "tok-abc" {
		t.Errorf("保存后钥匙串应有令牌，得到 %q", got)
	}
	if app.update.tokenDraft != "" {
		t.Errorf("保存后应清空草稿，得到 %q", app.update.tokenDraft)
	}

	// 清除令牌：需二次确认（这里注入为确认）。
	app.confirm = func(string, string) bool { return true }
	if err := tt.Click("清除更新源访问令牌"); err != nil {
		t.Fatalf("点击清除令牌：%v", err)
	}
	if _, err := sec.Get(store.UpdateSecretRef); !errors.Is(err, core.ErrNoSecret) {
		t.Errorf("清除后钥匙串不应有令牌，得到 %v", err)
	}

	// 取消确认则不删除。
	sec.seed(store.UpdateSecretRef, "keep")
	app.confirm = func(string, string) bool { return false }
	tt.Frame()
	if err := tt.Click("清除更新源访问令牌"); err != nil {
		t.Fatalf("再次点击清除令牌：%v", err)
	}
	if got, _ := sec.Get(store.UpdateSecretRef); got != "keep" {
		t.Errorf("取消确认后令牌应保留，得到 %q", got)
	}
}

// TestUpdateTokenAppliesToChecker 验证令牌的钥匙串读写与会话联动：
// 保存前没有、预置后读得到、读不到时按公开仓库（空串）请求。
func TestUpdateTokenAppliesToChecker(t *testing.T) {
	sec := &fakeSecrets{}
	app, _ := updateApp(t, &fakeUpdater{}, sec)
	if app.hasUpdateToken() {
		t.Error("初始不应有令牌")
	}
	sec.seed(store.UpdateSecretRef, "tok")
	if !app.hasUpdateToken() {
		t.Error("预置令牌后 hasUpdateToken 应为真")
	}
	if got := app.updateToken(); got != "tok" {
		t.Errorf("updateToken 应读到预置令牌，得到 %q", got)
	}
	sec.missing = true
	if got := app.updateToken(); got != "" {
		t.Errorf("读不到令牌时应返回空串，得到 %q", got)
	}
}
