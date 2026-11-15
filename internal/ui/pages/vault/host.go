// 文件：host.go
// 功能：密码库视图（设置页小节与解锁弹层）依赖的宿主接口与状态快照。
//       视图只负责绘制，状态与动作由外壳通过接口注入。
// 作者：Portal
// 日期：2026-11-15

package vault

import (
	"time"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/icon"
	"cc.banmao.portal/portal/internal/ui/vaultstate"
)

// 密码库视图用到的图标（随二进制发布的静态资源，包初始化时解析一次）。
var (
	lockIcon     = icon.Must("lock")
	lockOpenIcon = icon.Must("lock-open")
	keyIcon      = icon.Must("key")
	closeIcon    = icon.Must("close")
)

// Button 描述密码库视图上的一个「图标 + 文字」按钮。
type Button struct {
	Icon    *ui.SVG // 左侧图标，必填
	Action  string  // 快捷键动作 ID，空字符串表示没有快捷键
	Text    string  // 可见文字（不含快捷键）
	Label   string  // 无障碍名，空时用 Text
	Meaning string  // 气泡里的含义说明，空时用 Text
	Primary bool    // 是否主色按钮
}

// Status 是密码库状态的只读快照。
type Status struct {
	Broken           bool      // 文件损坏或不可读
	Created          bool      // 密码库文件已创建
	Locked           bool      // 已创建且处于锁定态
	LastUse          time.Time // 上次使用时间
	Migratable       int       // 钥匙串里可迁移的密码条数
	Migrated         int       // 本次会话已迁移的条数
	AutoLockMinutes  int       // 闲置自动锁定分钟数
	CustodyOn        bool      // 是否已把主密码交给钥匙串托管
	CustodyAvailable bool      // 系统钥匙串是否可用
}

// Host 是密码库视图依赖的宿主能力，由应用外壳（*App）实现。
type Host interface {
	// VaultUI 返回解锁弹层的会话状态（可直接改写草稿）。
	VaultUI() *vaultstate.UIState
	// VaultForm 返回设置页表单的会话状态（可直接改写草稿）。
	VaultForm() *vaultstate.FormState
	// VaultStatus 返回密码库状态的只读快照。
	VaultStatus() Status
	// VaultButton 构建「图标 + 文字」按钮。
	VaultButton(c *ui.Context, b Button) *ui.Element
	// VaultOverflowMenu 构建「⋯」溢出菜单按钮。
	VaultOverflowMenu(c *ui.Context, label, tooltip string, build func(m *ui.Menu))
	// VaultRefreshMigratable 惰性探测钥匙串里可迁移的条数。
	VaultRefreshMigratable()
	// VaultRequestUnlock 在锁定态打开解锁弹层，解锁后执行 todo（可为 nil）。
	VaultRequestUnlock(origin, what string)
	// VaultLockNow 立即锁定密码库。
	VaultLockNow()
	// VaultCreate 用表单里的主密码创建密码库。
	VaultCreate()
	// VaultRekey 修改主密码。
	VaultRekey()
	// VaultSetCustody 开启 / 关闭钥匙串托管。
	VaultSetCustody(on bool)
	// VaultSaveAutoLock 保存闲置自动锁定时长（下拉文案，如「15 分钟」）。
	VaultSaveAutoLock(value string)
	// VaultAskDelete 删除密码库前二次确认。
	VaultAskDelete()
	// VaultSubmitUnlock 提交解锁弹层里的主密码。
	VaultSubmitUnlock()
	// VaultCancelUnlock 关闭解锁弹层并丢弃待办。
	VaultCancelUnlock()
	// VaultUnlockFromKeychain 用钥匙串里托管的主密码解锁。
	VaultUnlockFromKeychain()
	// VaultKeychainMasterAvailable 报告能否用钥匙串一键解锁。
	VaultKeychainMasterAvailable() bool
}
