// 文件：state.go
// 功能：文档页的状态模型：文件列表、当前文件、编辑草稿、保存状态与预览缓存。
//       这里只描述数据与纯逻辑，不依赖 App 与页面构建。
// 作者：Portal
// 日期：2026-11-09

package doc

import (
	"time"

	"github.com/egoist/mygo/ui"

	"portal/internal/platform"
)

// 文档页的编辑模式。
const (
	ModeEdit    = 0 // 编辑
	ModePreview = 1 // 预览
)

// State 是一个项目在文档页的状态。
type State struct {
	Docs     []platform.Doc   // 扫描到的 Markdown 文件
	Loaded   bool             // 是否已扫描过
	Missing  bool             // 项目目录不存在（整页提示）
	ListErr  string           // 扫描失败说明
	Filter   string           // 文件过滤词（按相对路径子串，大小写不敏感）
	Selected string           // 当前文件的相对路径
	File     platform.DocFile // 打开的文件内容与基线指纹
	Draft    string           // 编辑草稿
	Loading  bool             // 正在读取当前文件
	OpenErr  string           // 打开失败说明（不存在 / 过大）
	Dirty    bool             // 有未保存改动
	Saving   bool             // 有一次保存正在进行
	Conflict bool             // 磁盘已被外部修改
	SaveErr  string           // 最近一次保存失败说明
	Mode     int              // ModeEdit / ModePreview
	List     ui.ListState     // 文件列表
	ListRow  int              // 列表选中行（每帧由 Selected 推出）
	Preview  ui.ListState     // 预览列表（按块懒渲染）

	seen      string           // 上一帧的草稿，用于判断输入是否停止
	seq       int              // 读取代号，用于丢弃过期结果
	at        time.Time        // 草稿最近一次变化的时间（防抖基准）
	parsedFor string           // 缓存对应的草稿内容
	blocks    []platform.Block // 草稿解析出的块（按内容缓存，避免每帧重解析）
}

// Truncated 报告文件列表是否达到扫描上限被截断。
//
// 返回：达到扫描上限时为 true。
func (s *State) Truncated() bool {
	return len(s.Docs) >= platform.DocScanLimit
}

// DocBlocks 返回草稿解析出的块：按草稿内容缓存，避免每帧重解析。
//
// 返回：当前草稿对应的块列表。
func (s *State) DocBlocks() []platform.Block {
	if s.parsedFor != s.Draft {
		s.blocks = platform.ParseMarkdown(s.Draft)
		s.parsedFor = s.Draft
	}
	return s.blocks
}
