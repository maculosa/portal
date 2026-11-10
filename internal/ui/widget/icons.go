// 文件：icons.go
// 功能：状态组件默认用到的两个图标（新建 / 重试）。
//       状态组件要能被任何页面复用，因此自带所需图标，不反向依赖 ui/shell 的图标表。
// 作者：Portal
// 日期：2026-11-09

package widget

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/assets"
)

// 状态组件在调用方未指定图标时的兜底图标。
var (
	plusIcon    = mustIcon("plus")    // 空态的默认主行动图标
	refreshIcon = mustIcon("refresh") // 错误态的默认重试图标
)

// mustIcon 读取并解析嵌入的图标资源。
//
// 参数：
//   - name：图标名，对应 icons/<name>.svg（不含扩展名）。
//
// 返回解析好的矢量图标。资源随二进制一起编译进来，读取或解析失败说明文件名写错
// 或文件内容坏了，属于开发期错误，因此直接 panic（越早暴露越好）。
func mustIcon(name string) *ui.SVG {
	data, err := assets.Icons.ReadFile("icons/" + name + ".svg")
	if err != nil {
		panic("ui/widget: 缺少图标资源 " + name + ".svg：" + err.Error())
	}
	s, err := ui.ParseSVG(data)
	if err != nil {
		panic("ui/widget: 图标 " + name + ".svg 解析失败：" + err.Error())
	}
	return s
}
