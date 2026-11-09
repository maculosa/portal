package shell

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"portal/internal/platform"
	serverpkg "portal/ui/shell/server"
)

// sshSecretWhat 是 SSH 密码在提示里的名字。
const sshSecretWhat = "SSH 密码"

// panelSecretWhat 返回面板密码在提示里的名字，如「宝塔面板的密码」。
func panelSecretWhat(p serverpkg.PanelDraft) string { return serverpkg.PanelName(p) + "的密码" }

// accountCredentialName 返回凭据在界面上的名字：登录账号，留空时用序号（「第 2 个账号」）。
func accountCredentialName(accountName string, index int) string {
	if name := strings.TrimSpace(accountName); name != "" {
		return name
	}
	return fmt.Sprintf("第 %d 个账号", index+1)
}

// accountCredentialWhat 返回凭据密码在提示里的名字，如「「前台」admin 的密码」；
// 服务名留空时省略前缀（如「admin 的密码」）。
func accountCredentialWhat(serviceName, accountName string, index int) string {
	name := accountCredentialName(accountName, index)
	service := strings.TrimSpace(serviceName)
	if service == "" {
		return name + "的密码"
	}
	return "「" + service + "」" + name + "的密码"
}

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
			case errors.Is(err, platform.ErrNoSecret):
				notify("钥匙串里没有 " + what + "，先在表单里保存一次")
			case errors.Is(err, platform.ErrVaultLocked):
				notify("密码库已锁定，请先解锁")
			case errors.Is(err, platform.ErrVaultAuth):
				notify("密码库主密码不正确或文件已损坏")
			case errors.Is(err, platform.ErrVaultFormat):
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
			if err != nil && !errors.Is(err, platform.ErrVaultLocked) {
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
