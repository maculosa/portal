// 文件：controller.go
// 功能：各处表单的会话草稿与开关：标签、项目信息编辑态、归属、坚果云账号、
//       设置页选中分类，以及导出时的两个「包含密码」开关。均不进入持久化设置。
// 作者：Portal
// 日期：2026-11-10

package forms

// Controller 持有表单草稿与会话开关。
type Controller struct {
	TagDraft        string // 标签输入框草稿
	MetaEditing     string // 概览页「项目信息」正处于编辑态的项目 ID；空表示只读
	OwnerDraft      string // 归属清单输入框草稿（设置页）
	NutstoreAccount string // 坚果云账号输入框的会话镜像（改动即落盘）
	SettingsSection string // 设置窗口左侧选中的分类；空表示默认第一项

	// 设置页「导出」分区里两个「包含密码」开关：默认关、不持久化。
	ExportServersSecrets  bool
	ExportAccountsSecrets bool
}

// NewController 创建控制器。
//
// 参数：
//   - nutstoreAccount：启动时从设置恢复的坚果云账号。
//
// 返回：初始化完成的控制器。
func NewController(nutstoreAccount string) *Controller {
	return &Controller{NutstoreAccount: nutstoreAccount}
}

// Reset 清空表单草稿（从云端恢复后调用，草稿可能指向已不存在的数据）。
func (c *Controller) Reset() {
	c.TagDraft, c.MetaEditing, c.OwnerDraft = "", "", ""
}
