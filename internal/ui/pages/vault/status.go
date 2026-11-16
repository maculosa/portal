// 文件：status.go
// 功能：设置页「密码库」分类的四类小节：状态、主密码、闲置自动锁定与危险动作。
// 作者：Portal
// 日期：2026-11-15

package vault

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/vaultstate"
)

// StatusBody 构建「状态」小节：未创建 / 已锁定 / 已解锁 / 文件损坏。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力实现。
func StatusBody(c *ui.Context, h Host) {
	t := c.Theme()
	h.VaultRefreshMigratable()
	st := h.VaultStatus()
	switch {
	case st.Broken:
		ui.Text(c, "密码库文件无法读取").FontSize(design.FontBody)
		ui.Text(c, "文件格式不正确或版本不受支持；请从「备份与导出」恢复，或删除密码库后重新创建。").
			FontSize(design.FontSmall).TextColor(t.TextMuted)
	case !st.Created:
		ui.Text(c, "密码库尚未创建").FontSize(design.FontBody)
		ui.Text(c, "创建后密码只在本机以密文保存；主密码无法找回。").
			FontSize(design.FontSmall).TextColor(t.TextMuted)
		if n := st.Migratable; n > 0 {
			ui.Textf(c, "系统钥匙串里有 %d 项密码，创建密码库时会自动迁移。", n).
				FontSize(design.FontSmall).TextColor(t.TextMuted)
		}
	case st.Locked:
		ui.Text(c, "密码库已锁定").FontSize(design.FontBody)
		ui.Text(c, "输入主密码解锁后才能复制或保存密码。").
			FontSize(design.FontSmall).TextColor(t.TextMuted)
		ui.Row(c).Children(func() {
			if h.VaultButton(c, Button{
				Icon: lockOpenIcon, Text: "输入主密码解锁", Meaning: "输入主密码打开密码库", Primary: true,
			}).Clicked() {
				h.VaultRequestUnlock(vaultstate.OriginSettings, "查看密码库")
			}
			ui.Spacer(c)
		})
	default:
		ui.Text(c, "密码库已解锁").FontSize(design.FontBody)
		if last := st.LastUse; !last.IsZero() {
			ui.Textf(c, "上次使用：%s", last.Local().Format("2006-01-02 15:04")).
				FontSize(design.FontSmall).TextColor(t.TextMuted)
		}
		ui.Row(c).Children(func() {
			if h.VaultButton(c, Button{
				Icon: lockIcon, Text: "立即锁定密码库", Meaning: "立刻锁定密码库并清空内存中的主密码",
			}).Clicked() {
				h.VaultLockNow()
			}
			ui.Spacer(c)
		})
	}
	if n := st.Migrated; n > 0 {
		ui.Textf(c, "已从系统钥匙串迁移 %d 项。", n).FontSize(design.FontSmall).TextColor(t.TextMuted)
	}
}

// MasterBody 构建「主密码」小节：未创建显示创建表单，已有库显示改密与托管。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力实现。
func MasterBody(c *ui.Context, h Host) {
	st := h.VaultStatus()
	switch {
	case st.Broken:
		ui.Text(c, "密码库文件无法读取，无法修改主密码；请先从「备份与导出」恢复，或删除密码库后重新创建。").
			FontSize(design.FontSmall).TextColor(c.Theme().TextMuted)
	case !st.Created:
		createForm(c, h)
	default:
		rekeyForm(c, h)
		custodyRow(c, h)
	}
}

// AutoLockBody 构建「闲置自动锁定」小节。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力实现。
func AutoLockBody(c *ui.Context, h Host) {
	value := vaultstate.AutoLockLabel(h.VaultStatus().AutoLockMinutes)
	options := vaultstate.AutoLockLabels()
	if ui.Select(c, &value, options).Label("闲置自动锁定时间").Width(120).Changed() {
		h.VaultSaveAutoLock(value)
	}
	ui.Text(c, "闲置时间按上次使用密码库（解锁、复制、保存）算，浏览普通页面不会延长。").
		FontSize(design.FontSmall).TextColor(c.Theme().TextMuted)
}

// DangerBody 构建「危险动作」小节的说明：删除密码库的入口在小节标题右侧的 ⋯ 里。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力实现。
func DangerBody(c *ui.Context, h Host) {
	t := c.Theme()
	st := h.VaultStatus()
	if !st.Created && !st.Broken {
		ui.Text(c, "创建密码库后，删除入口会出现在小节标题右侧的 ⋯ 里。").
			FontSize(design.FontSmall).TextColor(t.TextMuted)
		return
	}
	ui.Text(c, "删除后所有密码将永久丢失；项目、服务器等元数据保留。删除入口在小节标题右侧的 ⋯ 里。").
		FontSize(design.FontSmall).TextColor(t.TextMuted)
}

// DangerAction 构建「危险动作」小节标题右侧的 ⋯：删除密码库收在这里，
// 没有密码库时不出现按钮。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力实现。
func DangerAction(c *ui.Context, h Host) {
	st := h.VaultStatus()
	if !st.Created && !st.Broken {
		return
	}
	h.VaultOverflowMenu(c, "更多密码库操作", "更多密码库操作", func(m *ui.Menu) {
		if m.Item("删除密码库").Chosen() {
			h.VaultAskDelete()
		}
	})
}
