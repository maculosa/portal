// 文件：ui/shell/exec/buffer.go
// 功能：运行输出缓冲与相关上限常量。
// 作者：Portal
// 日期：2026-11-09

package exec

import (
	"slices"
	"strings"
	"sync"
	"time"
)

// 运行与输出组件的共用参数与上限（任务页与服务器页共用）。
const (
	OutputLimit   = 5000                   // 每次运行保留的输出行数上限
	OutputDrop    = 1000                   // 达到上限时一次丢弃的旧行数（摊销开销）
	OutputArchive = OutputLimit * 2        // 被丢弃的旧行最多再留这么多，供「展开」回看
	PaintInterval = 100 * time.Millisecond // 输出写入触发的重绘间隔
)

// Buffer 是一次运行输出的环形缓冲，读取协程与视图共用。
type Buffer struct {
	mu      sync.Mutex
	Lines   []string // 当前展示的窗口（最多 OutputLimit 行）
	Archive []string // 被挤出窗口的更早行，供「展开」时回看（最多 OutputArchive 行）
}

// Append 追加一行；超过上限时按批丢弃最早的行，
// 被丢弃的行转存进 archive，界面据此给出「已隐藏更早 N 行」的提示。
//
// 参数：line 是要追加的一行输出。
// 返回：无。
func (b *Buffer) Append(line string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.Lines) >= OutputLimit {
		b.archiveLines(b.Lines[:OutputDrop])
		b.Lines = append(b.Lines[:0], b.Lines[OutputDrop:]...)
	}
	b.Lines = append(b.Lines, line)
}

// archiveLines 把一批行转存进 archive；archive 超过上限时同样按批丢弃最旧的，
// 避免长时间运行的命令把内存撑大。
//
// 参数：dropped 是被挤出展示窗口的一批行。
// 返回：无。
func (b *Buffer) archiveLines(dropped []string) {
	b.Archive = append(b.Archive, dropped...)
	if extra := len(b.Archive) - OutputArchive; extra > 0 {
		b.Archive = append(b.Archive[:0], b.Archive[extra:]...)
	}
}

// LinesSnapshot 返回当前展示窗口的副本（视图渲染与复制用）。
//
// 返回：当前展示窗口的行副本。
func (b *Buffer) LinesSnapshot() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.Lines)
}

// FullSnapshot 返回「展开」后的完整输出：更早的转存行在前，当前窗口在后。
//
// 返回：转存行与当前窗口拼接后的行副本。
func (b *Buffer) FullSnapshot() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]string, 0, len(b.Archive)+len(b.Lines))
	out = append(out, b.Archive...)
	out = append(out, b.Lines...)
	return out
}

// HiddenCount 返回被挤出展示窗口、仍可展开回看的行数。
//
// 返回：转存区的行数。
func (b *Buffer) HiddenCount() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.Archive)
}

// Text 返回整段输出的纯文本，供复制到剪贴板（含被折叠的更早输出）。
//
// 返回：完整输出按行拼接的文本。
func (b *Buffer) Text() string {
	return strings.Join(b.FullSnapshot(), "\n")
}

// Reset 清空输出，连同转存的历史一起丢弃。
//
// 返回：无。
func (b *Buffer) Reset() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.Lines, b.Archive = nil, nil
}
