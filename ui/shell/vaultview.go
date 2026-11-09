// 文件：vaultview.go
// 功能：保险库页的状态、创建、自动锁定与危险操作。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"portal/internal/platform"
)

// vaultMinMasterLen 是新建 / 修改主密码的最小长度（按字符计）。
// 不做复杂度强制；界面上建议至少 12 个字符。
const vaultMinMasterLen = 8

// vaultAutoLockOptions 是闲置自动锁定的可选项（分钟），与设置值一一对应。
var vaultAutoLockOptions = []int{1, 5, 15, 30}

// vaultLabelWidth 是密码库表单行标签的宽度：比通用设置标签（64）宽，
// 容得下「确认新密码」这类最长标签而不折行。
const vaultLabelWidth = 88

// refreshVaultMigratable 惰性统计钥匙串里可迁移的密码条数（未创建密码库时）。
// 探测只做一次并缓存；创建 / 删除密码库后重置缓存。结果回到主线程写入。
func (a *App) refreshVaultMigratable() {
	f := &a.vaultForm
	if a.vault != nil || a.vaultBroken != nil || f.migratableOK || f.migratableRun {
		return
	}
	k := a.keychain
	if k == nil || !k.Available() {
		f.migratableOK = true
		return
	}
	refs := a.store.SecretRefs()
	f.migratableRun = true
	f.migratableSeq++
	seq := f.migratableSeq
	count := 0
	a.asyncRun(func() error {
		for _, ref := range refs {
			if k.Has(ref) {
				count++
			}
		}
		return nil
	}, func(error) {
		if seq != a.vaultForm.migratableSeq {
			return // 期间创建 / 删除了密码库，结果已过期
		}
		a.vaultForm.migratableRun = false
		a.vaultForm.migratableOK = true
		a.vaultForm.migratable = count
		if count > 0 {
			a.invalidate()
		}
	})
}

// vaultStatusBody 构建「状态」小节：未创建 / 已锁定 / 已解锁 / 文件损坏。
func (a *App) vaultStatusBody(c *ui.Context) {
	t := c.Theme()
	a.refreshVaultMigratable()
	switch {
	case a.vaultBroken != nil:
		ui.Text(c, "密码库文件无法读取").FontSize(13)
		ui.Text(c, "文件格式不正确或版本不受支持；请从「备份与导出」恢复，或删除密码库后重新创建。").
			FontSize(12).TextColor(t.TextMuted)
	case a.vault == nil:
		ui.Text(c, "密码库尚未创建").FontSize(13)
		ui.Text(c, "创建后密码只在本机以密文保存；主密码无法找回。").
			FontSize(12).TextColor(t.TextMuted)
		if n := a.vaultForm.migratable; n > 0 {
			ui.Textf(c, "系统钥匙串里有 %d 项密码，创建密码库时会自动迁移。", n).
				FontSize(12).TextColor(t.TextMuted)
		}
	case a.vault.Locked():
		ui.Text(c, "密码库已锁定").FontSize(13)
		ui.Text(c, "输入主密码解锁后才能复制或保存密码。").
			FontSize(12).TextColor(t.TextMuted)
		ui.Row(c).Children(func() {
			if a.iconButton(c, buttonSpec{
				icon: lockOpenIcon, text: "输入主密码解锁", meaning: "输入主密码打开密码库", primary: true,
			}).Clicked() {
				a.withUnlocked(vaultOriginSettings, "查看密码库", nil)
			}
			ui.Spacer(c)
		})
	default:
		ui.Text(c, "密码库已解锁").FontSize(13)
		if last := a.vault.LastUse(); !last.IsZero() {
			ui.Textf(c, "上次使用：%s", last.Local().Format("2006-01-02 15:04")).
				FontSize(12).TextColor(t.TextMuted)
		}
		ui.Row(c).Children(func() {
			if a.iconButton(c, buttonSpec{
				icon: lockIcon, text: "立即锁定密码库", meaning: "立刻锁定密码库并清空内存中的主密码",
			}).Clicked() {
				a.lockVaultNow()
			}
			ui.Spacer(c)
		})
	}
	if n := a.vaultForm.migrated; n > 0 {
		ui.Textf(c, "已从系统钥匙串迁移 %d 项。", n).FontSize(12).TextColor(t.TextMuted)
	}
}

// lockVaultNow 是设置页「立即锁定」的动作：锁定后把提示留在设置窗口。
func (a *App) lockVaultNow() {
	a.lockVault("")
	a.notifySettingsSuccess("密码库已锁定")
}

// vaultMasterBody 构建「主密码」小节：未创建显示创建表单，已有库显示改密与托管。
func (a *App) vaultMasterBody(c *ui.Context) {
	switch {
	case a.vaultBroken != nil:
		ui.Text(c, "密码库文件无法读取，无法修改主密码；请先从「备份与导出」恢复，或删除密码库后重新创建。").
			FontSize(12).TextColor(c.Theme().TextMuted)
	case a.vault == nil:
		a.vaultCreateForm(c)
	default:
		a.vaultRekeyForm(c)
		a.vaultCustodyRow(c)
	}
}

// vaultCreateForm 构建创建表单：主密码、确认、创建按钮。
func (a *App) vaultCreateForm(c *ui.Context) {
	t := c.Theme()
	f := &a.vaultForm
	ui.Column(c).Gap(10).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "主密码").Width(vaultLabelWidth).Shrink(0)
			ui.TextInput(c, &f.createMaster).Password().
				Placeholder("至少 8 个字符").Label("密码库主密码").Width(220)
		})
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "确认密码").Width(vaultLabelWidth).Shrink(0)
			ui.TextInput(c, &f.createConfirm).Password().
				Placeholder("再输入一次").Label("确认主密码").Width(220)
		})
		ui.Row(c).Children(func() {
			label := "创建密码库"
			if f.busy {
				label = "正在创建…"
			}
			if a.iconButton(c, buttonSpec{
				icon: keyIcon, text: label, label: "创建密码库", meaning: "用输入的主密码创建密码库",
			}).Disabled(f.busy).Clicked() {
				a.createVault()
			}
			ui.Spacer(c)
		})
		ui.Text(c, "主密码只在本机使用，忘记后无法找回；建议至少 12 个字符。").
			FontSize(12).TextColor(t.TextMuted)
	})
}

// createVault 创建密码库并迁移钥匙串里的密码：
// 逐项读取钥匙串（不存在跳过，其他错误计数）→ 原子写盘 → 切换路由 →
// 逐项删除已迁移的钥匙串项（失败只提示）。写盘失败时钥匙串原样保留。
func (a *App) createVault() {
	f := &a.vaultForm
	if f.busy {
		return
	}
	master := f.createMaster
	if len([]rune(master)) < vaultMinMasterLen {
		a.notifySettingsError("主密码至少 8 个字符")
		return
	}
	if master != f.createConfirm {
		a.notifySettingsError("两次输入的主密码不一致")
		return
	}

	refs := a.store.SecretRefs()
	k := a.keychain
	params := a.vaultParams
	path := filepath.Join(a.store.Dir(), vaultFileName)
	f.busy = true

	var (
		v             *platform.Vault
		entries       = map[string]string{}
		readFailed    int
		cleanupFailed int
	)
	a.asyncRun(func() error {
		if k != nil && k.Available() {
			for _, ref := range refs {
				pwd, err := k.Get(ref)
				switch {
				case errors.Is(err, platform.ErrNoSecret):
					continue
				case err != nil:
					readFailed++
					continue
				}
				entries[ref] = pwd
			}
		}
		created, err := platform.CreateVault(path, master, entries, params)
		if err != nil {
			return err
		}
		v = created
		if k != nil && k.Available() {
			for ref := range entries {
				if err := k.Delete(ref); err != nil {
					cleanupFailed++
				}
			}
		}
		for ref := range entries {
			entries[ref] = "" // 迁移完立即丢弃明文副本
		}
		return nil
	}, func(err error) {
		f.busy = false
		if err != nil {
			a.notifySettingsError("创建密码库失败：" + err.Error())
			return
		}
		a.installVault(v)
		a.rememberVaultMaster(master)
		f.createMaster, f.createConfirm = "", ""
		f.migrated = len(entries)
		f.migratable, f.migratableOK, f.migratableRun = 0, true, false
		f.migratableSeq++ // 丢弃创建前的探测结果
		msg := fmt.Sprintf("密码库已创建，已迁移 %d 项。", len(entries))
		if readFailed > 0 {
			msg += fmt.Sprintf(" %d 项密码读取失败，仍保留在钥匙串。", readFailed)
		}
		if cleanupFailed > 0 {
			msg += fmt.Sprintf(" %d 项未能从钥匙串清理（不影响使用）。", cleanupFailed)
		}
		// 主体已完成；有密码留在钥匙串或没清理干净时降级为警告，提醒用户仍有残留。
		kind := toastSuccess
		if readFailed > 0 || cleanupFailed > 0 {
			kind = toastWarning
		}
		a.notifyInSettingsKind(kind, msg)
	})
}

// installVault 让应用改用密码库：创建 / 恢复后调用。
func (a *App) installVault(v *platform.Vault) {
	a.vault = v
	a.vaultBroken = nil
	if a.secretRouter == nil {
		a.secretRouter = platform.NewSecretRouter(a.keychain, v, nil)
	} else {
		a.secretRouter.UseVault(v)
	}
	a.secrets = a.secretRouter
}

// vaultAutoLockBody 构建「闲置自动锁定」小节。
func (a *App) vaultAutoLockBody(c *ui.Context) {
	value := fmt.Sprintf("%d 分钟", a.vaultAutoLockMinutes())
	options := make([]string, 0, len(vaultAutoLockOptions))
	for _, minutes := range vaultAutoLockOptions {
		options = append(options, fmt.Sprintf("%d 分钟", minutes))
	}
	if ui.Select(c, &value, options).Label("闲置自动锁定时间").Width(120).Changed() {
		a.saveVaultAutoLock(value)
	}
	ui.Text(c, "闲置时间按上次使用密码库（解锁、复制、保存）算，浏览普通页面不会延长。").
		FontSize(12).TextColor(c.Theme().TextMuted)
}

// saveVaultAutoLock 解析下拉文案（如「15 分钟」）并落盘。
func (a *App) saveVaultAutoLock(value string) {
	minutes, err := strconv.Atoi(strings.TrimSuffix(value, " 分钟"))
	if err != nil || minutes <= 0 {
		return
	}
	a.store.SetVaultAutoLockMinutes(minutes)
	a.persist()
	a.notifyInSettings(fmt.Sprintf("闲置超过 %d 分钟后将自动锁定密码库", minutes))
}

// vaultDangerAction 构建「危险动作」小节标题右侧的 ⋯：删除密码库收在这里，
// 没有密码库时不出现按钮。
func (a *App) vaultDangerAction(c *ui.Context) {
	if a.vault == nil && a.vaultBroken == nil {
		return
	}
	overflowMenu(c, "更多密码库操作", "更多密码库操作", func(m *ui.Menu) {
		if m.Item("删除密码库").Chosen() {
			a.askDeleteVault()
		}
	})
}

// vaultDangerBody 构建「危险动作」小节的说明：删除密码库的入口在小节标题右侧的 ⋯ 里。
func (a *App) vaultDangerBody(c *ui.Context) {
	t := c.Theme()
	if a.vault == nil && a.vaultBroken == nil {
		ui.Text(c, "创建密码库后，删除入口会出现在小节标题右侧的 ⋯ 里。").
			FontSize(12).TextColor(t.TextMuted)
		return
	}
	ui.Text(c, "删除后所有密码将永久丢失；项目、服务器等元数据保留。删除入口在小节标题右侧的 ⋯ 里。").
		FontSize(12).TextColor(t.TextMuted)
}

// askDeleteVault 删除密码库前二次确认（默认按钮落在「取消」）。
func (a *App) askDeleteVault() {
	a.askConfirm("删除密码库",
		"确定删除密码库吗？所有密码将永久丢失，且无法恢复；项目、服务器等元数据保留。",
		"删除", func() { a.deleteVault() })
}

// deleteVault 删除密码库文件与托管项，回到钥匙串模式；元数据不动。
func (a *App) deleteVault() {
	path := filepath.Join(a.store.Dir(), vaultFileName)
	k := a.keychain
	var cleanupErr error
	a.asyncRun(func() error {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if k != nil && k.Available() {
			cleanupErr = k.Delete(platform.VaultMasterRef) // 尽力清理托管项
		}
		return nil
	}, func(err error) {
		if err != nil {
			a.notifySettingsError("删除密码库失败：" + err.Error())
			return
		}
		a.vault = nil
		a.vaultBroken = nil
		a.clearVaultMaster()
		if a.secretRouter != nil {
			a.secretRouter.UseVault(nil)
			a.secrets = a.secretRouter
		} else {
			a.secrets = a.keychain
		}
		a.store.SetVaultKeychainCustody(false)
		a.persist()
		a.vaultForm = vaultFormState{}
		a.vaultUI = vaultUIState{}
		msg := "密码库已删除，已回到系统钥匙串模式。"
		if cleanupErr != nil {
			msg += "（清理钥匙串托管项失败：" + cleanupErr.Error() + "）"
		}
		a.notifySettingsSuccess(msg)
	})
}
