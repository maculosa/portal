// 文件：search.go
// 功能：全局文档正文搜索：把各项目里的 Markdown 正文读成进程内索引，
//       供命令面板（⌘K）按内容检索，命中后跳到对应项目的文档页并打开文件。
//       索引按需在后台构建一次；文档保存后丢弃，下次搜索重建。
// 作者：Portal
// 日期：2026-11-09

package docstate

import (
	"strings"

	"cc.banmao.portal/portal/internal/platform/docs"
	"cc.banmao.portal/portal/internal/platform/text"
)

// SearchEntry 是一份已读入正文的文档。
type SearchEntry struct {
	ProjectID   string // 所属项目 ID
	ProjectName string // 项目显示名，用于结果标题
	Rel         string // 相对项目根的文件路径
	Text        string // 文件正文
}

// SearchState 是文档正文索引的状态。
type SearchState struct {
	Built    bool          // 索引是否已构建完成
	Building bool          // 是否正在后台构建
	Entries  []SearchEntry // 构建完成的索引
}

// SearchHit 是一条文档正文命中。
type SearchHit struct {
	ProjectID   string // 所属项目 ID
	ProjectName string // 项目显示名
	Rel         string // 相对路径
	Snippet     string // 命中词附近的片段
}

// SearchState 返回正文索引状态指针（测试与诊断读取用）。
//
// 返回：与控制器同生命周期的状态指针。
func (c *Controller) SearchState() *SearchState { return &c.search }

// EnsureSearchIndex 在首次需要时后台构建文档正文索引。
// 索引只构建一次；构建完成或失败都会重绘界面，让正在输入的结果补上。
func (c *Controller) EnsureSearchIndex() {
	if c.search.Built || c.search.Building {
		return
	}
	c.search.Building = true
	gen := c.searchGen
	projects := c.host.Projects()
	var entries []SearchEntry
	c.host.AsyncRun(func() error {
		reader := c.host.DocReader()
		for _, p := range projects {
			list, err := docs.ListWithExcludes(reader, p.Path, p.DocExcludeDirs)
			if err != nil {
				continue // 目录不存在或不可读：跳过这个项目，不影响其余项目
			}
			for _, d := range list {
				file, err := reader.Read(p.Path, d.Rel)
				if err != nil {
					continue // 读取失败或超过大小上限：跳过这一份
				}
				entries = append(entries, SearchEntry{
					ProjectID:   p.ID,
					ProjectName: p.Name,
					Rel:         d.Rel,
					Text:        file.Content,
				})
			}
		}
		return nil
	}, func(error) {
		if c.searchGen != gen {
			return // 索引已被作废：丢弃过期结果，避免覆盖新的排除规则
		}
		c.search.Entries = entries
		c.search.Building = false
		c.search.Built = true
		c.host.Invalidate()
	})
}

// InvalidateSearch 丢弃已构建的索引，下次搜索时重建。
// 文档保存后调用，避免搜索到修改前的正文。代号自增使在途的旧构建结果不会回写。
func (c *Controller) InvalidateSearch() {
	c.searchGen++
	c.search = SearchState{}
}

// Search 在索引里做大小写不敏感的子串匹配。
//
// 参数：
//   - query：用户输入；空串直接返回 nil。
//   - perProject：单个项目最多返回的条数。
//   - limit：全局最多返回的条数。
//
// 返回：按索引顺序排列的命中（每个项目先到先得）。
func (c *Controller) Search(query string, perProject, limit int) []SearchHit {
	return SearchEntries(query, c.search.Entries, perProject, limit)
}

// SearchEntries 在索引里做大小写不敏感的子串匹配。
//
// 参数：
//   - query：用户输入；空串直接返回 nil。
//   - entries：文档正文索引。
//   - perProject：单个项目最多返回的条数。
//   - limit：全局最多返回的条数。
//
// 返回：按索引顺序排列的命中（每个项目先到先得）。
func SearchEntries(query string, entries []SearchEntry, perProject, limit int) []SearchHit {
	q := text.NormalizeQuery(query)
	if q == "" || perProject <= 0 || limit <= 0 {
		return nil
	}
	perProjectCount := map[string]int{}
	var hits []SearchHit
	for _, entry := range entries {
		if perProjectCount[entry.ProjectID] >= perProject {
			continue
		}
		if !strings.Contains(text.NormalizeQuery(entry.Text), q) {
			continue
		}
		perProjectCount[entry.ProjectID]++
		hits = append(hits, SearchHit{
			ProjectID:   entry.ProjectID,
			ProjectName: entry.ProjectName,
			Rel:         entry.Rel,
			Snippet:     text.Snippet(entry.Text, q),
		})
		if len(hits) >= limit {
			break
		}
	}
	return hits
}
