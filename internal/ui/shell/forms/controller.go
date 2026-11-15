// 文件：controller.go
// 功能：各处表单的会话草稿与开关：标签、项目信息编辑态，以及设置域的
//       归属草稿、坚果云账号、设置页选中分类与导出开关。均不进入持久化设置。
// 作者：Portal
// 日期：2026-11-10

package forms

import "cc.banmao.portal/portal/internal/ui/settingsstate"

// Controller 持有表单草稿与会话开关。
type Controller struct {
	TagDraft    string // 标签输入框草稿
	MetaEditing string // 概览页「项目信息」正处于编辑态的项目 ID；空表示只读

	// 设置域的会话状态（分类、归属草稿、坚果云账号镜像、导出含密码开关）。
	settingsstate.FormState
}

// NewController 创建控制器。
//
// 参数：
//   - nutstoreAccount：启动时从设置恢复的坚果云账号。
//
// 返回：初始化完成的控制器。
func NewController(nutstoreAccount string) *Controller {
	return &Controller{FormState: settingsstate.FormState{NutstoreAccount: nutstoreAccount}}
}

// Reset 清空表单草稿（从云端恢复后调用，草稿可能指向已不存在的数据）。
func (c *Controller) Reset() {
	c.TagDraft, c.MetaEditing, c.OwnerDraft = "", "", ""
}
