package shell

import (
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"portal/internal/platform"
)

const (
	// vaultFileName 是数据目录里的加密密码库文件名。
	vaultFileName = "vault.portalvault"
	// vaultIdleCheck 是闲置检查的间隔。
	vaultIdleCheck = 15 * time.Second
	// vaultDefaultAutoLockMinutes 是未设置时的默认自动锁定分钟数。
	vaultDefaultAutoLockMinutes = 5
)

// 解锁弹层可能挂在两个窗口上：动作从哪儿发起，弹层就显示在哪儿。
const (
	vaultOriginMain     = "main"
	vaultOriginSettings = "settings"
)

// vaultUIState 是密码库解锁弹层与解锁后待执行动作的会话状态。
type vaultUIState struct {
	unlockOpen bool   // 解锁弹层是否显示
	origin     string // 弹层挂在哪个窗口：main / settings
	what       string // 待办说明，如「复制「SSH 密码」」
	draft      string // 主密码输入草稿
	err        string // 弹层里的错误提示
	busy       bool   // 解锁请求进行中
	pending    func() // 解锁成功后执行一次的动作
}

// vaultLocked 报告密码库是否已创建且处于锁定态。
func (a *App) vaultLocked() bool {
	return a.vault != nil && a.vault.Locked()
}

// withUnlocked 是敏感操作的统一门禁：未创建密码库时按旧行为直接执行（钥匙串），
// 已解锁时直接执行；锁定态先弹出解锁弹层，成功后执行一次 run。
func (a *App) withUnlocked(origin, what string, run func()) {
	if !a.vaultLocked() {
		run()
		return
	}
	a.vaultUI = vaultUIState{
		unlockOpen: true,
		origin:     origin,
		what:       what,
		pending:    run,
	}
	a.invalidate()
}

// secretCopyable 报告某项密码的复制 / 清除动作是否应显示：
// 密码功能可用，且（未创建密码库 / 锁定态 / 条目存在）。锁定态先可点，解锁后再判断。
func (a *App) secretCopyable(ref string) bool {
	if ref == "" || !a.secrets.Available() {
		return false
	}
	if a.vault == nil {
		return a.secrets.Has(ref) // 钥匙串模式：沿用旧行为，只有已保存才显示按钮
	}
	return a.vault.Locked() || a.secrets.Has(ref)
}

// vaultFormState 是设置窗口「密码库」分类的表单与会话状态。
// 表单值只在内存里，提交成功后才切换密码库；锁定时会丢弃改密草稿。
type vaultFormState struct {
	createMaster  string // 创建：主密码
	createConfirm string // 创建：确认主密码
	oldMaster     string // 改密（锁定态）：当前主密码
	newMaster     string // 改密：新主密码
	newConfirm    string // 改密：确认新主密码
	busy          bool   // 创建请求进行中
	migrated      int    // 本次会话已从钥匙串迁移的条数
	migratable    int    // 钥匙串里可迁移的条数（惰性探测）
	migratableOK  bool   // 是否已完成探测（nil 密码库时缓存一次）
	migratableRun bool   // 探测进行中
	migratableSeq int    // 探测代号，用于丢弃过期结果
}

// vaultErrText 把密码库错误映射为界面文案；不拼接任何密码内容。
func vaultErrText(err error) string {
	switch {
	case errors.Is(err, platform.ErrVaultAuth):
		return "主密码不正确或密码库文件已损坏"
	case errors.Is(err, platform.ErrVaultFormat):
		return "密码库文件格式不正确或版本不受支持"
	case errors.Is(err, platform.ErrVaultLocked):
		return "密码库已锁定，请先解锁"
	case errors.Is(err, platform.ErrVaultNotExist):
		return "密码库文件不存在"
	case errors.Is(err, platform.ErrVaultNotConfigured):
		return "密码库尚未创建"
	default:
		return err.Error()
	}
}

// rememberVaultMaster 在解锁期间记住主密码：开启托管、轮换后同步钥匙串都要用它。
// 旧值先清零再覆盖。
func (a *App) rememberVaultMaster(master string) {
	a.clearVaultMaster()
	a.vaultMaster = []byte(master)
}

// clearVaultMaster 清零并丢弃内存里的主密码。
func (a *App) clearVaultMaster() {
	clear(a.vaultMaster)
	a.vaultMaster = nil
}

// openVaultAtStartup 打开数据目录里的密码库并接好钥匙串 / 密码库路由：
// 文件不存在时沿用钥匙串；存在但损坏或不可读时进入 broken 路由，绝不回退钥匙串。
func (a *App) openVaultAtStartup() {
	v, err := platform.OpenVault(filepath.Join(a.store.Dir(), vaultFileName))
	switch {
	case err == nil:
		a.vault = v
	case errors.Is(err, platform.ErrVaultNotExist):
		return // 未创建密码库：旧行为（直接用钥匙串）
	default:
		a.vaultBroken = err
	}
	a.secretRouter = platform.NewSecretRouter(a.keychain, a.vault, a.vaultBroken)
	a.secrets = a.secretRouter
	if a.vault != nil {
		a.autoUnlockFromKeychain()
	}
}

// autoUnlockFromKeychain 在开启「主密码交给钥匙串保管」时，用钥匙串里的主密码
// 后台解锁；失败只提示手动解锁，不改变锁定态。
func (a *App) autoUnlockFromKeychain() {
	if !a.store.Settings().VaultKeychainCustody {
		return
	}
	k := a.keychain
	if k == nil || !k.Available() || !k.Has(platform.VaultMasterRef) {
		return
	}
	var master string
	a.asyncRun(func() error {
		got, err := k.Get(platform.VaultMasterRef)
		if err != nil {
			return err
		}
		master = got
		return a.vault.Unlock(master)
	}, func(err error) {
		if err != nil {
			a.notifyError("密码库自动解锁失败，请在设置 → 密码库中手动解锁")
			return
		}
		a.rememberVaultMaster(master)
		a.invalidate()
	})
}

// StartVaultAutoLock 启动闲置检查循环；重复调用无副作用。
// 未创建密码库时循环照常运行，创建后无需重启。
func (a *App) StartVaultAutoLock() {
	if a.vaultStop != nil {
		return
	}
	stop := make(chan struct{})
	a.vaultStop = stop
	go func() {
		ticker := time.NewTicker(vaultIdleCheck)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case now := <-ticker.C:
				a.postMain(func() { a.checkVaultIdle(now) })
			}
		}
	}()
}

// stopVaultAutoLock 停止闲置检查循环；未启动时是空操作。
func (a *App) stopVaultAutoLock() {
	if a.vaultStop == nil {
		return
	}
	close(a.vaultStop)
	a.vaultStop = nil
}

// vaultAutoLockMinutes 返回生效的自动锁定时长（分钟）：设置为 0 时用默认 5 分钟。
func (a *App) vaultAutoLockMinutes() int {
	minutes := a.store.Settings().VaultAutoLockMinutes
	if minutes <= 0 {
		return vaultDefaultAutoLockMinutes
	}
	return minutes
}

// checkVaultIdle 在 now 时刻检查闲置时长；锁定态或未创建密码库时无事可做。
func (a *App) checkVaultIdle(now time.Time) {
	v := a.vault
	if v == nil || v.Locked() {
		return
	}
	last := v.LastUse()
	if last.IsZero() {
		return
	}
	minutes := a.vaultAutoLockMinutes()
	if now.Sub(last) < time.Duration(minutes)*time.Minute {
		return
	}
	a.lockVault(fmt.Sprintf("闲置超过 %d 分钟", minutes))
}

// lockVault 锁定密码库并做清理：清掉本次复制的剪贴板内容、关闭解锁弹层、丢弃草稿。
// reason 非空时给出提示（如闲置锁定）。
func (a *App) lockVault(reason string) {
	if a.vault != nil {
		a.vault.Lock()
	}
	a.clearVaultMaster()
	a.vaultForm.createMaster, a.vaultForm.createConfirm = "", ""
	a.vaultForm.oldMaster, a.vaultForm.newMaster, a.vaultForm.newConfirm = "", "", ""
	if a.clip != nil {
		a.clip.clearNow()
	}
	a.vaultUI = vaultUIState{}
	if reason != "" {
		a.notify("密码库已锁定（" + reason + "）")
	}
}
