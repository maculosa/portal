package shell

import (
	"embed"

	"github.com/egoist/mygo/ui"
)

// 图标是随二进制发布的静态资源（ui/shell/icons/*.svg），在编译期嵌入。
// 新增图标 = 放一个 <名>.svg + 在下面的具名变量里加一行。
//
//go:embed icons/*.svg
var iconFS embed.FS

// 应用用到的全部图标。资源风格：24×24 viewBox、fill="none" + stroke="currentColor"，
// 描边宽度按渲染尺寸取值（图标栏 24px 用 1.7，设置分类列表 16px 用 2），
// 颜色由 ui.Icon 按文字色渲染；图标是装饰，名称由相邻文字与 Label 承担。
var (
	folderIcon   = mustIcon("folder")   // 图标栏：项目
	serverIcon   = mustIcon("server")   // 图标栏：服务器
	personIcon   = mustIcon("person")   // 图标栏：账号
	gearIcon     = mustIcon("gear")     // 图标栏：设置
	prefsIcon    = mustIcon("prefs")    // 设置分类：个人偏好（带旋钮的滑杆）
	ownersIcon   = mustIcon("owners")   // 设置分类：资产归属（楼宇）
	lockIcon     = mustIcon("lock")     // 设置分类：密码库（挂锁）
	backupIcon   = mustIcon("backup")   // 设置分类：备份与导出（归档箱）
	keyboardIcon = mustIcon("keyboard") // 设置分类：快捷键（键盘）
	aboutIcon    = mustIcon("about")    // 设置分类：关于 Portal（信息圈）
	resetIcon    = mustIcon("reset")    // 快捷键行：恢复该项默认键位
)

// mustIcon 读取并解析嵌入的图标资源。
//
// 参数：
//   - name：图标名，对应 icons/<name>.svg（不含扩展名）。
//
// 返回解析好的矢量图标。资源随二进制一起编译进来，读取或解析失败说明文件名写错
// 或文件内容坏了，属于开发期错误，因此直接 panic（越早暴露越好）。
func mustIcon(name string) *ui.SVG {
	data, err := iconFS.ReadFile("icons/" + name + ".svg")
	if err != nil {
		panic("ui/shell: 缺少图标资源 " + name + ".svg：" + err.Error())
	}
	s, err := ui.ParseSVG(data)
	if err != nil {
		panic("ui/shell: 图标 " + name + ".svg 解析失败：" + err.Error())
	}
	return s
}
