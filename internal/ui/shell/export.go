package shell

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"cc.banmao.portal/portal/internal/platform/dock"
	"cc.banmao.portal/portal/internal/storage"
)

// exportBuilder 基于主线程捕获的快照构建导出内容，可在后台协程安全调用。
type exportBuilder func(includeSecrets bool, lookup storage.SecretLookup) (storage.ExportResult, error)

// exportKind 描述设置页的一个导出入口（服务器 / 账号 / 任务历史）：静态文案、
// 当前条目数与快照构建函数；各行共用同一套渲染与导出流程。
type exportKind struct {
	rowLabel   string // 行首标签，如「服务器」
	title      string // 对话框标题与提示里的类别名，如「导出服务器」
	filePrefix string // 默认文件名前缀，如 portal-servers
	unit       string // 提示里的量词，如「台服务器」
	countUnit  string // 条目数小字里的量词，如「台」
	emptyMsg   string // 条目数为 0 时的提示（按钮禁用时的兜底）
	secretWhat string // 含密码确认里对密码的称呼，如「服务器 SSH / 面板密码」
	total      int    // 当前可导出的条目数（设置页行尾小字）
	// toggle 是这一行的会话级「包含密码」开关；历史没有密码，为 nil 时不显示开关。
	toggle *bool
	// prepare 在主线程捕获待导出数据，并返回只依赖该快照的构建函数；
	// 后续后台读取密码与序列化都不再访问 Store。
	prepare func() exportBuilder
}

// exportKinds 返回设置页的导出入口（顺序即行序）。
func (a *App) exportKinds() []exportKind {
	return []exportKind{
		{
			rowLabel: "服务器", title: "导出服务器", filePrefix: "portal-servers",
			unit: "台服务器", countUnit: "台", emptyMsg: "还没有服务器可导出",
			secretWhat: "服务器 SSH / 面板密码",
			total:      len(a.store.Servers()),
			toggle:     &a.formsCtl.ExportServersSecrets,
			prepare: func() exportBuilder {
				servers := a.store.ServerSnapshot()
				return func(includeSecrets bool, lookup storage.SecretLookup) (storage.ExportResult, error) {
					return storage.ExportServersFrom(servers, includeSecrets, lookup)
				}
			},
		},
		{
			rowLabel: "账号", title: "导出账号", filePrefix: "portal-accounts",
			unit: "个账号", countUnit: "个", emptyMsg: "还没有账号可导出",
			secretWhat: "账号凭据密码",
			total:      len(a.store.Accounts()),
			toggle:     &a.formsCtl.ExportAccountsSecrets,
			prepare: func() exportBuilder {
				accounts := a.store.AccountSnapshot()
				return func(includeSecrets bool, lookup storage.SecretLookup) (storage.ExportResult, error) {
					return storage.ExportAccountsFrom(accounts, includeSecrets, lookup)
				}
			},
		},
		{
			rowLabel: "任务历史", title: "导出任务历史", filePrefix: "portal-history",
			unit: "条运行记录", countUnit: "条", emptyMsg: "还没有运行历史可导出",
			total: a.store.HistoryRunCount(),
			prepare: func() exportBuilder {
				runs := a.store.HistorySnapshot()
				return func(bool, storage.SecretLookup) (storage.ExportResult, error) {
					return storage.ExportHistoryFrom(runs)
				}
			},
		},
	}
}

// exportDefaultName 返回带当天日期的默认文件名，如 portal-servers-2026-10-12.json。
func exportDefaultName(prefix string) string {
	return prefix + "-" + time.Now().Format("2006-01-02") + ".json"
}

// secretLookup 把钥匙串适配成 storage.SecretLookup（导出时的密码读取）。
func (a *App) secretLookup() storage.SecretLookup { return a.secrets.Get }

// exportLibrary 执行一次导出：后台弹「另存为」对话框、构建 JSON、写文件，
// 回主线程提示结果；用户取消保存则静默。含密码时先经二次确认。
func (a *App) exportLibrary(kind exportKind, includeSecrets bool) {
	if kind.total == 0 {
		a.notifyInSettings(kind.emptyMsg)
		return
	}
	run := func() {
		// 必须在进入后台前取快照：后台协程不能与界面修改并发遍历 Store。
		build := kind.prepare()
		var saved string // 成功写入的完整路径（提示里只回显文件名，按钮用它定位目录）
		var missing, count int
		a.asyncRun(func() error {
			path, err := a.fileSaver.SaveFile(kind.title, exportDefaultName(kind.filePrefix))
			if err != nil || path == "" {
				return err
			}
			res, err := build(includeSecrets, a.secretLookup())
			if err != nil {
				return err
			}
			// 导出文件可能含明文密码，权限统一收紧为仅本人可读。
			if err := os.WriteFile(path, res.Data, 0o600); err != nil {
				return err
			}
			saved, missing, count = path, res.MissingSecrets, res.Count
			return nil
		}, func(err error) {
			switch {
			case err != nil:
				a.notifySettingsError("导出失败：" + err.Error())
			case saved == "":
				// 用户取消保存：静默
			default:
				msg := fmt.Sprintf("已导出 %d %s → %s", count, kind.unit, filepath.Base(saved))
				if missing > 0 {
					msg += fmt.Sprintf("（%d 项密码未读到，已留空）", missing)
				}
				// 捕获当次导出的目录，避免下次导出改写这条提示的落点。
				dir := filepath.Dir(saved)
				a.notifySettingsAction(msg, "打开所在文件夹", func() { a.openIn(dock.KindFinder, dir) })
			}
		})
	}
	if !includeSecrets {
		run()
		return
	}
	a.askConfirm("导出包含明文密码",
		"导出文件会把"+kind.secretWhat+"以明文写入，请确认文件将保存在安全的位置。",
		"继续导出", func() {
			// 含密码的导出在锁定态先解锁，解锁后再选保存位置并写文件。
			a.withUnlocked(vaultOriginSettings, "导出密码", run)
		})
}
