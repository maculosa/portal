package shell

import (
	"errors"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/platform/keychain"
	serverpkg "cc.banmao.portal/portal/internal/ui/serverstate"
)

// sshSecretWhat 是 SSH 密码在提示里的名字。
const sshSecretWhat = "SSH 密码"

// secretWrite 是本次保存要写入钥匙串的一项密码。
type secretWrite struct {
	ref      string // 钥匙串引用名
	password string // 密码明文（只在内存里）
	what     string // 提示用的名字，如「SSH 密码」「面板「宝塔」的密码」
	clear    func() // 写入成功后清空对应的密码草稿；nil 表示没有草稿（草稿已随保存丢弃）
}

// saveSecrets 在后台把服务器表单里本次保存的密码写入钥匙串（SSH 与各面板）。
func (a *App) saveSecrets(d *serverpkg.Draft, writes []secretWrite) {
	a.writeSecrets(writes, "已保存服务器："+d.Name, "")
}

// writeSecrets 在后台把本次保存的密码写入钥匙串，并在成功后清空对应草稿；
// 失败的项保留草稿供重试，且不阻断其余字段的保存（调用方已先落盘）。
//
// 钥匙串读写可能弹系统授权框，因此走 asyncRun，不在主线程同步执行；
// writes 为空时只提示成功（okMsg）。有失败时先列出原因，再追加 failHint。
func (a *App) writeSecrets(writes []secretWrite, okMsg, failHint string) {
	if len(writes) == 0 {
		a.notifySuccess(okMsg)
		return
	}
	var failed, failedRefs []string
	a.asyncRun(func() error {
		for _, w := range writes {
			if err := a.secrets.Set(w.ref, w.password); err != nil {
				failed = append(failed, w.what+"："+err.Error())
				failedRefs = append(failedRefs, w.ref)
			}
		}
		return nil
	}, func(error) {
		for _, w := range writes {
			if !slices.Contains(failedRefs, w.ref) && w.clear != nil {
				w.clear()
			}
		}
		if len(failed) == 0 {
			a.notifySuccess(okMsg)
			return
		}
		a.notifyError("写入钥匙串失败：" + strings.Join(failed, "；") + failHint)
	})
}

// copySecret 复制密码到剪贴板：锁定态先解锁（origin 决定弹层挂在哪个窗口），
// 30 秒后自动清除（内容未被用户改过时）。没有这一项或读取失败给出可读提示。
func (a *App) copySecret(origin, ref, what string) {
	a.withUnlocked(origin, "复制"+secretQuoted(what), func() {
		var password string
		a.asyncRun(func() error {
			var err error
			password, err = a.secrets.Get(ref)
			return err
		}, func(err error) {
			notify := a.notify
			if origin == vaultOriginSettings {
				notify = a.notifyInSettings
			}
			switch {
			case errors.Is(err, keychain.ErrNoSecret):
				notify("钥匙串里没有 " + what + "，先在表单里保存一次")
			case errors.Is(err, keychain.ErrVaultLocked):
				notify("密码库已锁定，请先解锁")
			case errors.Is(err, keychain.ErrVaultAuth):
				notify("密码库主密码不正确或文件已损坏")
			case errors.Is(err, keychain.ErrVaultFormat):
				notify("密码库文件格式不正确")
			case err != nil:
				notify("读取钥匙串失败：" + err.Error())
			default:
				a.clip.copy(password)
				notify(what + "已复制到剪贴板")
			}
		})
	})
}

// clearSecret 清除某项密码（幂等）：锁定态先解锁，结果回主线程提示。
func (a *App) clearSecret(ref, what string) {
	a.withUnlocked(vaultOriginMain, "清除"+secretQuoted(what), func() {
		a.asyncRun(func() error {
			return a.secrets.Delete(ref)
		}, func(err error) {
			if err != nil {
				a.notifyError("清除密码失败：" + vaultErrText(err))
				return
			}
			a.notifySuccess("已清除：" + what)
		})
	})
}

// deleteSecrets 在后台清理这些钥匙串引用（删除服务器、删除面板时使用）；
// 失败只提示，不阻断主流程。
func (a *App) deleteSecrets(refs []string) {
	if len(refs) == 0 {
		return
	}
	var failed []string
	a.asyncRun(func() error {
		for _, ref := range refs {
			err := a.secrets.Delete(ref)
			// 锁定态删除密码库条目必然失败：只保留加密孤儿，不打断元数据删除。
			if err != nil && !errors.Is(err, keychain.ErrVaultLocked) {
				failed = append(failed, err.Error())
			}
		}
		return nil
	}, func(error) {
		if len(failed) > 0 {
			a.notifyError("清理钥匙串失败：" + strings.Join(failed, "；"))
		}
	})
}

// passwordRow 构建一行密码编辑：输入框 + 复制密码 + ⋯（清除密码收在 ⋯ 里，清除前二次确认）。
// ref 为空（新建尚未落盘）或钥匙串不可用或钥匙串里没有这一项时，复制与 ⋯ 都不出现。
//
// 参数：
//   - c：界面上下文；
//   - draft：密码草稿的可写指针；
//   - ref：钥匙串引用名，空串表示尚未落盘；
//   - what：提示用的名字。
func (a *App) passwordRow(c *ui.Context, draft *string, ref, what string) {
	// 复制与清除在密码功能可用且引用非空时出现；锁定态也能点，点击后先解锁。
	// 没有可复制的内容时不放失效按钮，行里只留输入框。
	copyable := a.secretCopyable(ref)
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.TextInput(c, draft).Password().Placeholder("输入新密码，留空不改").
			Label("输入 " + what).Font("monospace").Grow(1).MinWidth(0).Disabled(!a.secrets.Available())
		if !copyable {
			return
		}
		if a.iconButton(c, buttonSpec{
			icon: copyIcon, text: "复制密码", label: "复制 " + what,
			meaning: "把" + secretQuoted(what) + "复制到剪贴板",
		}).Clicked() {
			a.copySecret(vaultOriginMain, ref, what)
		}
		overflowMenu(c, "更多密码操作 "+what, "更多密码操作", func(m *ui.Menu) {
			if m.Item("清除 " + what).Chosen() {
				a.askConfirm("清除密码", "确定清除"+secretQuoted(what)+"吗？清除后需重新保存才能恢复。", "清除", func() {
					a.clearSecret(ref, what)
				})
			}
		})
	})
}

// secretQuoted 给密码的名字加「」；名字本身已以「开头（如「前台」admin的密码）时原样返回。
//
// 参数：
//   - what：密码的动作名。
//
// 返回：用于提示的名字。
func secretQuoted(what string) string {
	if strings.HasPrefix(what, "「") {
		return what
	}
	return "「" + what + "」"
}
