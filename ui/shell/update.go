package shell

import (
	"context"
	"errors"
	"strings"

	"github.com/egoist/mygo/ui"

	"portal/core"
	"portal/store"
)

// updateState 是「检查更新」的会话状态（都不落盘）。
type updateState struct {
	tokenDraft string          // 访问令牌输入草稿（点「保存令牌」才写钥匙串）
	checking   bool            // 正在检查（同一时间只允许一个）
	done       bool            // 是否检查过（用于区分「还没查」与「查完」）
	latest     core.UpdateInfo // 更新源上最新的发布版本
	err        error           // 上次检查的错误
	newer      bool            // 是否有比当前更新的版本可用
}

// updateRows 构建「关于 Portal」里的版本行与检查更新区：名称 + 版本 + 「检查更新」按钮，
// 下面按检查结果显示结果文案与「打开发布页」，再往下是更新源与可选的访问令牌。
// 检查更新是网络请求，窗口未创建（测试）时同步执行，便于断言。
func (a *App) updateRows(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Gap(10).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "Portal").FontSize(14).Bold()
			ui.Text(c, "v"+appVersion()).FontSize(12).TextColor(t.TextMuted)
			a.updateCheckButton(c)
		})
		if text, color := a.updateStatus(c); text != "" {
			ui.Text(c, text).FontSize(12).TextColor(color).SingleLine().Grow(1)
		}
		a.updateReleaseRow(c)
		a.updateTokenRow(c)
	})
}

// updateCheckButton 构建「检查更新」按钮 / 检查中提示。
func (a *App) updateCheckButton(c *ui.Context) {
	if a.update.checking {
		ui.Text(c, "检查中…").FontSize(12).TextColor(c.Theme().TextMuted)
		return
	}
	if ui.Button(c, "检查更新").Label("检查更新").Clicked() {
		a.checkForUpdate()
	}
}

// updateStatus 返回检查结果的一行文案与颜色；还没检查时为空串。
func (a *App) updateStatus(c *ui.Context) (string, ui.Color) {
	t := c.Theme()
	text := updateResultText(appVersion(), a.update.done, a.update.latest, a.update.err, a.updateErrorText(a.update.err))
	switch {
	case text == "":
		return "", t.TextMuted
	case a.update.err != nil:
		return text, t.Danger
	case a.update.newer:
		return text, t.Accent
	default:
		return text, t.TextMuted
	}
}

// updateResultText 计算检查结果的一行文案（纯函数，便于单测）：
// 尚未检查返回空串；检查失败给出 errText；开发构建无法比较版本，只报更新源上的最新版本。
func updateResultText(cur string, done bool, info core.UpdateInfo, err error, errText string) string {
	switch {
	case !done:
		return ""
	case err != nil:
		return "检查失败：" + errText
	case isDevVersion(cur):
		return "更新源最新版本：" + versionLabel(info.Version)
	case versionNewer(info.Version, cur):
		return "发现新版本 " + versionLabel(info.Version) + "（当前 v" + cur + "）"
	default:
		return "已是最新版本（v" + cur + "）"
	}
}

// versionLabel 返回展示用的版本标签：统一补一个前导 v，避免更新源已带 v 时出现 vv。
func versionLabel(v string) string {
	return "v" + strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(v), "v"), "V")
}

// updateReleaseRow 有可用发布页地址时给出「打开发布页」按钮。
func (a *App) updateReleaseRow(c *ui.Context) {
	if a.update.err != nil || a.update.latest.URL == "" {
		return
	}
	url := a.update.latest.URL
	// 用 Row + Spacer 让按钮保持自然宽度（列布局里按钮会拉满整宽）。
	ui.Row(c).Children(func() {
		if ui.Button(c, "打开发布页").Label("打开发布页").Clicked() {
			if err := a.opener.Open(core.KindURL, url); err != nil {
				a.notifyInSettings("打开失败：" + err.Error())
			}
		}
		ui.Spacer(c)
	})
}

// updateTokenRow 构建访问令牌一行：标签 + 输入框 + 保存 / 清除。
// 与坚果云应用密码同一套语义（草稿只在内存，点「保存令牌」才进钥匙串）。
func (a *App) updateTokenRow(c *ui.Context) {
	available := a.secrets.Available()
	has := a.hasUpdateToken()
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "访问令牌").Width(nutstoreLabelWidth).Shrink(0)
		ui.TextInput(c, &a.update.tokenDraft).Password().
			Placeholder("私有更新源才需要").Label("更新源访问令牌").
			Font("monospace").Width(150).Disabled(!available)
		if ui.Button(c, "保存令牌").Label("保存更新源访问令牌").
			Disabled(!available || a.update.tokenDraft == "").Clicked() {
			a.saveUpdateToken()
		}
		if ui.Button(c, "清除令牌").Label("清除更新源访问令牌").
			Disabled(!available || !has).Clicked() {
			a.askConfirm("清除令牌", "确定清除更新源访问令牌吗？清除后检查更新将不带鉴权。", "清除", func() {
				a.clearUpdateToken()
			})
		}
	})
	if !available {
		fieldHint(c, "当前平台不支持系统钥匙串，令牌请用系统工具管理")
		return
	}
	fieldHint(c, "只有更新源需要鉴权（如私有仓库）时才需要填写；令牌存在系统钥匙串。")
}

// checkForUpdate 在后台查询更新源并回主线程写回会话状态。
func (a *App) checkForUpdate() {
	if a.update.checking {
		return
	}
	a.update.checking = true
	a.update.err = nil
	a.invalidate()
	checker := a.updater
	if checker == nil {
		// 生产缺省：按设置里的令牌构造真实实现（更新源固定为项目发布接口）。
		checker = core.NewGitcodeUpdater(core.DefaultUpdateURL, a.updateToken())
	}
	var info core.UpdateInfo
	a.asyncRun(func() error {
		var err error
		info, err = checker.Latest(context.Background())
		return err
	}, func(err error) {
		a.update.checking = false
		a.update.done = true
		a.update.err = err
		a.update.latest = info
		a.update.newer = err == nil && versionNewer(info.Version, appVersion())
		a.invalidate()
	})
}

// updateErrorText 把检查更新的错误转成界面可读的提示。
func (a *App) updateErrorText(err error) string {
	if err == nil {
		return ""
	}
	switch {
	case errors.Is(err, core.ErrUpdateAuth):
		return "更新源需要有效的访问令牌，请在下方填写后重试"
	case errors.Is(err, core.ErrUpdateNoRelease):
		return "更新源上还没有发布版本"
	}
	var timeout interface{ Timeout() bool }
	if errors.As(err, &timeout) && timeout.Timeout() {
		return "网络请求超时，稍后再试"
	}
	return err.Error()
}

// hasUpdateToken 报告钥匙串里有没有更新源访问令牌。
func (a *App) hasUpdateToken() bool {
	token, err := a.secrets.Get(store.UpdateSecretRef)
	return err == nil && token != ""
}

// updateToken 返回更新源访问令牌；读不到时返回空串（按公开仓库请求）。
func (a *App) updateToken() string {
	token, err := a.secrets.Get(store.UpdateSecretRef)
	if err != nil {
		return ""
	}
	return token
}

// saveUpdateToken 把令牌草稿写进钥匙串并清空草稿（与坚果云应用密码同一套语义）。
func (a *App) saveUpdateToken() {
	if a.update.tokenDraft == "" {
		return
	}
	if err := a.secrets.Set(store.UpdateSecretRef, a.update.tokenDraft); err != nil {
		a.notifyInSettings("写入钥匙串失败：" + err.Error())
		return
	}
	a.update.tokenDraft = ""
	a.notifyInSettings("访问令牌已保存到钥匙串")
}

// clearUpdateToken 清除钥匙串里的访问令牌（危险动作，调用方先确认）。
func (a *App) clearUpdateToken() {
	if err := a.secrets.Delete(store.UpdateSecretRef); err != nil {
		a.notifyInSettings("清除钥匙串失败：" + err.Error())
		return
	}
	a.update.tokenDraft = ""
	a.notifyInSettings("已清除访问令牌")
}

// isDevVersion 报告版本号是否代表开发构建（无法与发布版本比较）。
func isDevVersion(v string) bool {
	switch v {
	case "", "dev", "(devel)":
		return true
	}
	return false
}

// versionNewer 报告 latest 是否比 current 新；任一方是开发构建时无法比较，返回 false。
func versionNewer(latest, current string) bool {
	if isDevVersion(latest) || isDevVersion(current) {
		return false
	}
	return compareVersions(latest, current) > 0
}

// compareVersions 按「数字段从左到右」比较两个版本号：大于返回正数、小于返回负数、相等返回 0。
// 段内的非数字后缀（如 1.0.0-rc1 的 rc1）忽略，只比前导数字；段数不同时缺的按 0。
func compareVersions(a, b string) int {
	pa, pb := versionSegments(a), versionSegments(b)
	n := max(len(pa), len(pb))
	for i := 0; i < n; i++ {
		var va, vb int
		if i < len(pa) {
			va = pa[i]
		}
		if i < len(pb) {
			vb = pb[i]
		}
		if va != vb {
			if va > vb {
				return 1
			}
			return -1
		}
	}
	return 0
}

// versionSegments 把版本号拆成数字段：去掉前缀 v，按 . 切分，每段取前导数字。
func versionSegments(v string) []int {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(strings.TrimPrefix(v, "v"), "V")
	var out []int
	for _, seg := range strings.Split(v, ".") {
		out = append(out, leadingInt(seg))
	}
	return out
}

// leadingInt 取字符串的前导数字（到第一个非数字为止）；没有数字时返回 0。
func leadingInt(s string) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			break
		}
		n = n*10 + int(r-'0')
	}
	return n
}
