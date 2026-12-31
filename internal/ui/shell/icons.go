package shell

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/icon"
)

// 图标是随二进制发布的静态资源（assets/icons/*.svg），在编译期嵌入。
// 新增图标 = 放一个 <名>.svg + 在下面的具名变量与 allIcons 里各加一行。

// 应用用到的全部图标。资源风格：24×24 viewBox、fill="none" + stroke="currentColor"，
// 描边宽度按渲染尺寸取值（图标栏 24px 用 1.7，设置分类列表 16px 用 2），
// 颜色由 ui.Icon 按文字色渲染；图标是装饰，名称由相邻文字与 Label 承担。
//
// 除早期手绘的 11 个之外，其余图标取自 Lucide（ISC 许可）并统一规范化：
// 24×24 viewBox、stroke-width 2、圆角端点。
//
// portal 是彩色品牌 Logo（512×512 源文件），不参与功能图标的 24×24 尺寸校验。
var (
	folderIcon   = mustIcon("folder")   // 图标栏：项目
	serverIcon   = mustIcon("server")   // 图标栏：服务器
	personIcon   = mustIcon("person")   // 图标栏：账号
	gearIcon     = mustIcon("gear")     // 图标栏：设置
	sunIcon      = mustIcon("sun")      // 图标栏：今日
	inboxIcon    = mustIcon("inbox")    // 图标栏：收件箱
	notebookIcon = mustIcon("notebook") // 图标栏：笔记
	chartIcon    = mustIcon("chart")    // 图标栏：回顾
	prefsIcon    = mustIcon("prefs")    // 设置分类：个人偏好（带旋钮的滑杆）
	ownersIcon   = mustIcon("owners")   // 设置分类：资产归属（楼宇）
	lockIcon     = mustIcon("lock")     // 设置分类：密码库（挂锁）
	backupIcon   = mustIcon("backup")   // 设置分类：备份与导出（归档箱）
	keyboardIcon = mustIcon("keyboard") // 设置分类：快捷键（键盘）
	aboutIcon    = mustIcon("about")    // 设置分类：关于 Portal（信息圈）
	resetIcon    = mustIcon("reset")    // 快捷键行：恢复该项默认键位

	searchIcon      = mustIcon("search")       // 搜索
	plusIcon        = mustIcon("plus")         // 新建 / 添加
	playIcon        = mustIcon("play")         // 运行
	stopIcon        = mustIcon("stop")         // 停止
	refreshIcon     = mustIcon("refresh")      // 刷新 / 重新加载
	copyIcon        = mustIcon("copy")         // 复制
	editIcon        = mustIcon("edit")         // 编辑
	trashIcon       = mustIcon("trash")        // 删除
	ellipsisIcon    = mustIcon("ellipsis")     // 更多操作
	closeIcon       = mustIcon("close")        // 关闭 / 取消 / 移除
	checkIcon       = mustIcon("check")        // 确认 / 保存
	arrowUpIcon     = mustIcon("arrow-up")     // 上移
	arrowDownIcon   = mustIcon("arrow-down")   // 下移
	arrowLeftIcon   = mustIcon("arrow-left")   // 返回
	arrowRightIcon  = mustIcon("arrow-right")  // 继续 / 前进
	chevronUpIcon   = mustIcon("chevron-up")   // 展开
	chevronDownIcon = mustIcon("chevron-down") // 折叠
	pinIcon         = mustIcon("pin")          // 置顶
	folderOpenIcon  = mustIcon("folder-open")  // 在访达中显示 / 选择文件夹
	terminalIcon    = mustIcon("terminal")     // 在终端中打开
	externalIcon    = mustIcon("external")     // 在外部打开
	undoIcon        = mustIcon("undo")         // 回滚 / 恢复默认
	slidersIcon     = mustIcon("sliders")      // 参数设置
	rocketIcon      = mustIcon("rocket")       // 一键部署
	historyIcon     = mustIcon("history")      // 历史
	eraserIcon      = mustIcon("eraser")       // 清空
	eyeIcon         = mustIcon("eye")          // 显示 / 预览
	eyeOffIcon      = mustIcon("eye-off")      // 隐藏
	downloadIcon    = mustIcon("download")     // 导出 / 下载
	uploadIcon      = mustIcon("upload")       // 导入 / 上传
	archiveIcon     = mustIcon("archive")      // 备份
	plugIcon        = mustIcon("plug")         // 测试连接
	unlinkIcon      = mustIcon("unlink")       // 解除引用
	branchIcon      = mustIcon("branch")       // Git 分支
	commitIcon      = mustIcon("commit")       // Git 提交
	listChecksIcon  = mustIcon("list-checks")  // 批量选择
	squareCheckIcon = mustIcon("square-check") // 全选
	keyIcon         = mustIcon("key")          // 密码 / 凭据
	lockOpenIcon    = mustIcon("lock-open")    // 解锁
	helpIcon        = mustIcon("help")         // 帮助 / 未知动作兜底
	saveIcon        = mustIcon("save")         // 保存
	clockIcon       = mustIcon("clock")        // 定时 / 耗时
	fileTextIcon    = mustIcon("file-text")    // 文档
	bookmarkIcon    = mustIcon("bookmark")     // 图标栏：书签
	starIcon        = mustIcon("star")         // 收藏
	shareIcon       = mustIcon("share")        // 限时分享
	imageIcon       = mustIcon("image")        // 海报卡片
	flameIcon       = mustIcon("flame")        // 常用
	logoIcon        = mustIcon("portal")       // Logo
)

// allIcons 是图标名到资源的登记表：测试据此校验「资源文件与代码引用一一对应」，
// 新增图标时只改这一处与上面的具名变量。
var allIcons = map[string]*ui.SVG{
	"folder": folderIcon, "server": serverIcon, "person": personIcon, "gear": gearIcon,
	"sun": sunIcon, "inbox": inboxIcon, "notebook": notebookIcon, "chart": chartIcon,
	"prefs": prefsIcon, "owners": ownersIcon, "lock": lockIcon, "backup": backupIcon,
	"keyboard": keyboardIcon, "about": aboutIcon, "reset": resetIcon,

	"search": searchIcon, "plus": plusIcon, "play": playIcon, "stop": stopIcon,
	"refresh": refreshIcon, "copy": copyIcon, "edit": editIcon, "trash": trashIcon,
	"ellipsis": ellipsisIcon, "close": closeIcon, "check": checkIcon,
	"arrow-up": arrowUpIcon, "arrow-down": arrowDownIcon, "arrow-left": arrowLeftIcon,
	"arrow-right": arrowRightIcon, "chevron-up": chevronUpIcon, "chevron-down": chevronDownIcon,
	"pin": pinIcon, "folder-open": folderOpenIcon, "terminal": terminalIcon,
	"external": externalIcon, "undo": undoIcon, "sliders": slidersIcon, "rocket": rocketIcon,
	"history": historyIcon, "eraser": eraserIcon, "eye": eyeIcon, "eye-off": eyeOffIcon,
	"download": downloadIcon, "upload": uploadIcon, "archive": archiveIcon, "plug": plugIcon,
	"unlink": unlinkIcon, "branch": branchIcon, "commit": commitIcon,
	"list-checks": listChecksIcon, "square-check": squareCheckIcon, "key": keyIcon,
	"lock-open": lockOpenIcon, "help": helpIcon, "save": saveIcon, "clock": clockIcon,
	"file-text": fileTextIcon,
	"bookmark":  bookmarkIcon, "star": starIcon, "share": shareIcon,
	"image": imageIcon, "flame": flameIcon,
	"portal": logoIcon,
}

// mustIcon 读取并解析嵌入的图标资源。
//
// 参数：
//   - name：图标名，对应 icons/<name>.svg（不含扩展名）。
//
// 返回解析好的矢量图标。资源随二进制一起编译进来，读取或解析失败说明文件名写错
// 或文件内容坏了，属于开发期错误，因此直接 panic（越早暴露越好）。
func mustIcon(name string) *ui.SVG {
	return icon.Must(name)
}
