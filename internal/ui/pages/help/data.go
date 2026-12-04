// 文件：data.go
// 功能：使用帮助页的静态条目与筛选逻辑：主题分组、常用快捷键、故障排查。
//       只包含展示数据，不含会话状态与副作用。
// 作者：Portal
// 日期：2026-11-25

package help

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/icon"
)

var (
	folderOpenIcon = icon.Must("folder-open") // 「打开文档」按钮
	helpIcon       = icon.Must("help")        // 「报告问题」按钮与故障排查条目
	searchIcon     = icon.Must("search")      // 搜索框前缀
	externalIcon   = icon.Must("external")    // 外链箭头
	rocketIcon     = icon.Must("rocket")      // 快速开始
	keyboardIcon   = icon.Must("keyboard")    // 快捷键
	terminalIcon   = icon.Must("terminal")    // 项目与任务
	serverIcon     = icon.Must("server")      // 服务器与部署
	keyIcon        = icon.Must("key")         // 账号与密码库
	backupIcon     = icon.Must("backup")      // 备份与恢复
)

// State 是帮助页的会话状态，由外壳持有。
type State struct {
	Query    string // 搜索词，同时过滤主题、快捷键与故障排查
	Selected string // 当前选中的主题标题
}

// Section 是一个帮助主题（左侧侧栏的条目）。
type Section struct {
	Title  string // 条目名称
	Desc   string // 条目说明
	Group  string // 所属分组：入门 / 使用 / 维护
	Icon   *ui.SVG
	Detail string // 主题详情，用于搜索结果摘要
}

// sections 是全部帮助主题，顺序与侧栏一致。
var sections = []Section{
	{Title: "快速开始", Desc: "5 分钟跑通第一个任务", Group: "入门", Icon: rocketIcon,
		Detail: "添加项目、配置任务、运行并查看输出。"},
	{Title: "快捷键", Desc: "键盘命令与面板", Group: "入门", Icon: keyboardIcon,
		Detail: "命令面板、页签切换、页内搜索与浮层关闭。"},
	{Title: "项目与任务", Desc: "目录、分组、定时与批量", Group: "使用", Icon: terminalIcon,
		Detail: "项目目录、任务分组、定时运行与批量执行。"},
	{Title: "服务器与部署", Desc: "SSH、rsync 与失败回滚", Group: "使用", Icon: serverIcon,
		Detail: "服务器凭据、远端命令、部署参数与历史回滚。"},
	{Title: "账号与密码库", Desc: "凭据存储、自动填充与解锁", Group: "使用", Icon: keyIcon,
		Detail: "账号字段、自动填充、关联项目与密码库解锁。"},
	{Title: "备份与恢复", Desc: "坚果云 WebDAV · 保留 7 份", Group: "维护", Icon: backupIcon,
		Detail: "备份只上传密文，按版本保留最近 7 份。"},
	{Title: "故障排查", Desc: "启动、连接与权限问题", Group: "维护", Icon: helpIcon,
		Detail: "mygo 缺失、SSH 被拒、上传失败与密码库无法解锁。"},
}

// shortcutRow 是一行快捷键说明。
type shortcutRow struct {
	Label string   // 动作名称
	Keys  []string // 键帽，按顺序显示
}

// shortcutRows 是帮助页列出的常用快捷键。
var shortcutRows = []shortcutRow{
	{Label: "打开命令面板", Keys: []string{"⌘", "K"}},
	{Label: "切换项目页签", Keys: []string{"⌘", "1", "…", "6"}},
	{Label: "打开账号管理", Keys: []string{"⌘", "⇧", "A"}},
	{Label: "打开设置", Keys: []string{"⌘", ","}},
	{Label: "页面内搜索", Keys: []string{"⌘", "F"}},
	{Label: "关闭浮层", Keys: []string{"esc"}},
}

// troubleItem 是一条故障排查说明。
type troubleItem struct {
	Title  string // 问题
	Detail string // 处理办法
	Icon   *ui.SVG
}

// troubleItems 是按出现频率排序的故障排查条目。
var troubleItems = []troubleItem{
	{Title: "启动时提示找不到 mygo", Detail: "确认 Go 版本与 go.mod 一致，执行 go tool mygo version 检查工具链。", Icon: terminalIcon},
	{Title: "SSH 连接超时或密钥被拒", Detail: "先在本地终端执行同一条 ssh 命令；确认密钥已加入 ssh-agent 与服务器 authorized_keys。", Icon: plugIcon},
	{Title: "部署失败在「上传」阶段", Detail: "Windows 需安装 rsync；确认远端目录可写、磁盘空间充足。", Icon: uploadIcon},
	{Title: "密码库无法解锁", Detail: "检查系统钥匙串是否可用；忘记主密码只能从备份恢复。", Icon: lockIcon},
}

var (
	plugIcon   = icon.Must("plug")
	uploadIcon = icon.Must("upload")
	lockIcon   = icon.Must("lock")
)

// Sections 返回全部帮助主题，供外壳构建侧栏。
func Sections() []Section { return sections }

// filteredShortcuts 返回匹配搜索词的快捷键行。
//
// 参数：
//   - query：搜索词，大小写不敏感。
func filteredShortcuts(query string) []shortcutRow {
	q := strings.TrimSpace(strings.ToLower(query))
	if q == "" {
		return shortcutRows
	}
	out := make([]shortcutRow, 0, len(shortcutRows))
	for _, r := range shortcutRows {
		if strings.Contains(strings.ToLower(r.Label+" "+strings.Join(r.Keys, "")), q) {
			out = append(out, r)
		}
	}
	return out
}

// filteredTroubles 返回匹配搜索词的故障排查条目。
//
// 参数：
//   - query：搜索词，大小写不敏感。
func filteredTroubles(query string) []troubleItem {
	q := strings.TrimSpace(strings.ToLower(query))
	if q == "" {
		return troubleItems
	}
	out := make([]troubleItem, 0, len(troubleItems))
	for _, it := range troubleItems {
		if strings.Contains(strings.ToLower(it.Title+" "+it.Detail), q) {
			out = append(out, it)
		}
	}
	return out
}
