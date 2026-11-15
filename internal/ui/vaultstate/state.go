// 文件：state.go
// 功能：保险库模块的会话状态：解锁弹层、设置页表单、迁移探测计数与错误文案。
//       加解密、文件读写等能力在 platform/keychain 与 service，视图在 ui/pages/vault。
// 作者：Portal
// 日期：2026-11-15

package vaultstate

import (
	"errors"
	"fmt"
	"time"

	"cc.banmao.portal/portal/internal/platform/keychain"
)

const (
	// FileName 是数据目录里的加密密码库文件名（与 service.VaultFileName 同源同值）。
	FileName = "vault.portalvault"
	// IdleCheck 是闲置检查的间隔。
	IdleCheck = 15 * time.Second
	// MinMasterLen 是新建 / 修改主密码的最小长度（按字符计）。
	MinMasterLen = 8
	// LabelWidth 是密码库表单行标签的宽度（DIP）。
	LabelWidth = 88
)

// 解锁弹层可能挂在两个窗口上：动作从哪儿发起，弹层就显示在哪儿。
const (
	OriginMain     = "main"
	OriginSettings = "settings"
)

// AutoLockOptions 是闲置自动锁定的可选项（分钟），与设置值一一对应。
var AutoLockOptions = []int{1, 5, 15, 30}

// UIState 是密码库解锁弹层与解锁后待执行动作的会话状态。
type UIState struct {
	UnlockOpen bool   // 解锁弹层是否显示
	Origin     string // 弹层挂在哪个窗口：main / settings
	What       string // 待办说明，如「复制「SSH 密码」」
	Draft      string // 主密码输入草稿
	Err        string // 弹层里的错误提示
	Busy       bool   // 解锁请求进行中
	Pending    func() // 解锁成功后执行一次的动作
}

// FormState 是设置窗口「密码库」分类的表单与会话状态。
// 表单值只在内存里，提交成功后才切换密码库；锁定时会丢弃改密草稿。
type FormState struct {
	CreateMaster  string // 创建：主密码
	CreateConfirm string // 创建：确认主密码
	OldMaster     string // 改密（锁定态）：当前主密码
	NewMaster     string // 改密：新主密码
	NewConfirm    string // 改密：确认新主密码
	Busy          bool   // 创建请求进行中
	Migrated      int    // 本次会话已从钥匙串迁移的条数
	Migratable    int    // 钥匙串里可迁移的条数（惰性探测）
	MigratableOK  bool   // 是否已完成探测（nil 密码库时缓存一次）
	MigratableRun bool   // 探测进行中
	MigratableSeq int    // 探测代号，用于丢弃过期结果
}

// ErrText 把密码库错误映射为界面文案；不拼接任何密码内容。
//
// 参数：
//   - err：密码库 / 钥匙串返回的错误。
//
// 返回：可直接展示的文案。
func ErrText(err error) string {
	switch {
	case errors.Is(err, keychain.ErrVaultAuth):
		return "主密码不正确或密码库文件已损坏"
	case errors.Is(err, keychain.ErrVaultFormat):
		return "密码库文件格式不正确或版本不受支持"
	case errors.Is(err, keychain.ErrVaultLocked):
		return "密码库已锁定，请先解锁"
	case errors.Is(err, keychain.ErrVaultNotExist):
		return "密码库文件不存在"
	case errors.Is(err, keychain.ErrVaultNotConfigured):
		return "密码库尚未创建"
	default:
		return err.Error()
	}
}

// AutoLockLabels 返回自动锁定下拉的选项文案（与 AutoLockOptions 一一对应）。
//
// 返回：如「5 分钟」的选项列表。
func AutoLockLabels() []string {
	labels := make([]string, 0, len(AutoLockOptions))
	for _, minutes := range AutoLockOptions {
		labels = append(labels, fmt.Sprintf("%d 分钟", minutes))
	}
	return labels
}

// AutoLockLabel 返回某分钟数对应的下拉文案。
//
// 参数：
//   - minutes：自动锁定时长（分钟）。
//
// 返回：如「5 分钟」的文案。
func AutoLockLabel(minutes int) string { return fmt.Sprintf("%d 分钟", minutes) }
