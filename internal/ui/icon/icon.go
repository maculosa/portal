// 文件：icon.go
// 功能：读取内嵌图标资源并解析为 SVG，供应用外壳与页面视图共用。
//       图标是随二进制发布的静态资源（assets/icons/*.svg），编译期嵌入。
// 作者：Portal
// 日期：2026-11-15

package icon

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/assets"
)

// Must 读取并解析内嵌的图标资源。
//
// 参数：
//   - name：图标名，对应 assets/icons/<name>.svg（不含扩展名）。
//
// 返回：解析好的矢量图标。资源随二进制一起编译进来，读取或解析失败说明文件名
// 写错或文件内容坏了，属于开发期错误，因此直接 panic（越早暴露越好）。
func Must(name string) *ui.SVG {
	data, err := assets.Icons.ReadFile("icons/" + name + ".svg")
	if err != nil {
		panic("ui/icon: 缺少图标资源 " + name + ".svg：" + err.Error())
	}
	s, err := ui.ParseSVG(data)
	if err != nil {
		panic("ui/icon: 图标 " + name + ".svg 解析失败：" + err.Error())
	}
	return s
}
