// 文件：accountgroup_prompt.go
// 功能：账号分组的新建 / 重命名弹层（名称输入、校验错误与提交动作）。
// 作者：Portal
// 日期：2026-12-07

package shell

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
)

// accountGroupPrompt 渲染账号分组命名弹层。
// 回车提交，Esc 或点击外部取消；空名、保留名和重名错误由控制器写回并显示。
//
// 参数：
//   - c：当前帧上下文。
func (a *App) accountGroupPrompt(c *ui.Context) {
	ctl := a.accountCtl
	prompt := ctl.Lib().GroupPrompt
	if !prompt.Open {
		return
	}
	if !prompt.Renaming {
		if _, ok := a.store.AccountByID(prompt.AccountID); !ok {
			ctl.CloseGroupPrompt()
			return
		}
	}

	t := c.Theme()
	open := true
	submit, cancel := false, false
	title, action := "新建分组", "创建分组"
	if prompt.Renaming {
		title, action = "重命名分组", "保存分组"
	}
	ui.Modal(c, &open, func() {
		ui.Text(c, title).FontSize(design.FontHeading).FontWeight(600)
		ui.Text(c, "分组用于整理账号管理侧栏；不会改变项目内的账号引用。").
			FontSize(design.FontSmall).TextColor(t.TextMuted)
		input := ui.TextInput(c, &ctl.Lib().GroupPrompt.Name).
			Placeholder("如：客户环境、生产、个人").Label("分组名称").
			Width(320).AutoFocus()
		if input.Changed() {
			ctl.Lib().GroupPrompt.Err = ""
		}
		if input.Submitted() {
			submit = true
		}
		if err := ctl.Lib().GroupPrompt.Err; err != "" {
			ui.Text(c, err).FontSize(design.FontSmall).TextColor(t.Danger)
		}
		ui.Row(c).Gap(design.SpaceSM).Justify(ui.End).Children(func() {
			if a.iconButton(c, buttonSpec{
				icon: closeIcon, text: "取消", label: "取消分组",
				meaning: "关闭分组命名窗口",
			}).Clicked() {
				cancel = true
			}
			if a.iconButton(c, buttonSpec{
				icon: plusIcon, text: action, label: action,
				meaning: "确认分组名称", primary: true,
			}).Clicked() {
				submit = true
			}
		})
	})
	switch {
	case cancel || !open:
		ctl.CloseGroupPrompt()
	case submit:
		ctl.SubmitGroupPrompt()
	}
}
