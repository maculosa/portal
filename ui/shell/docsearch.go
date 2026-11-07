// 文件：docsearch.go
// 功能：全局文档正文搜索：把各项目里的 Markdown 正文读成进程内索引，
//       供命令面板（⌘K）按内容检索，命中后跳到对应项目的文档页并打开文件。
//       索引按需在后台构建一次；文档保存后丢弃，下次搜索重建。
// 作者：Portal
// 日期：2026-11-07

package shell

import "strings"

// 文档搜索的降噪参数：避免一个项目的大量文件淹没其他结果。
const (
	docSearchPerProject = 3  // 单个项目最多返回的文档命中条数
	docSearchLimit      = 20 // 全局最多返回的文档候选条数
)

// docSearchEntry 是一份已读入正文的文档。
type docSearchEntry struct {
	ProjectID   string // 所属项目 ID
	ProjectName string // 项目显示名，用于结果标题
	Rel         string // 相对项目根的文件路径
	Text        string // 文件正文
}

// docSearchState 是文档正文索引的状态。
type docSearchState struct {
	built    bool             // 索引是否已构建完成
	building bool             // 是否正在后台构建
	entries  []docSearchEntry // 构建完成的索引
}

// docSearchHit 是一条文档正文命中。
type docSearchHit struct {
	ProjectID   string // 所属项目 ID
	ProjectName string // 项目显示名
	Rel         string // 相对路径
	Snippet     string // 命中词附近的片段
}

// ensureDocSearchIndex 在首次需要时后台构建文档正文索引。
// 索引只构建一次；构建完成或失败都会重绘界面，让正在输入的结果补上。
func (a *App) ensureDocSearchIndex() {
	if a.docSearch.built || a.docSearch.building {
		return
	}
	a.docSearch.building = true
	projects := a.store.Projects()
	var entries []docSearchEntry
	a.asyncRun(func() error {
		for _, p := range projects {
			docs, err := a.docs.List(p.Path)
			if err != nil {
				continue // 目录不存在或不可读：跳过这个项目，不影响其余项目
			}
			for _, d := range docs {
				file, err := a.docs.Read(p.Path, d.Rel)
				if err != nil {
					continue // 读取失败或超过大小上限：跳过这一份
				}
				entries = append(entries, docSearchEntry{
					ProjectID:   p.ID,
					ProjectName: p.Name,
					Rel:         d.Rel,
					Text:        file.Content,
				})
			}
		}
		return nil
	}, func(error) {
		a.docSearch.entries = entries
		a.docSearch.building = false
		a.docSearch.built = true
		a.invalidate()
	})
}

// invalidateDocSearch 丢弃已构建的索引，下次搜索时重建。
// 文档保存后调用，避免搜索到修改前的正文。
func (a *App) invalidateDocSearch() {
	a.docSearch = docSearchState{}
}

// searchDocEntries 在索引里做大小写不敏感的子串匹配。
//
// 参数：
//   - query：用户输入；空串直接返回 nil。
//   - entries：文档正文索引。
//   - perProject：单个项目最多返回的条数。
//   - limit：全局最多返回的条数。
//
// 返回：按索引顺序排列的命中（每个项目先到先得）。
func searchDocEntries(query string, entries []docSearchEntry, perProject, limit int) []docSearchHit {
	q := normalizePaletteText(query)
	if q == "" || perProject <= 0 || limit <= 0 {
		return nil
	}
	perProjectCount := map[string]int{}
	var hits []docSearchHit
	for _, entry := range entries {
		if perProjectCount[entry.ProjectID] >= perProject {
			continue
		}
		if !strings.Contains(normalizePaletteText(entry.Text), q) {
			continue
		}
		perProjectCount[entry.ProjectID]++
		hits = append(hits, docSearchHit{
			ProjectID:   entry.ProjectID,
			ProjectName: entry.ProjectName,
			Rel:         entry.Rel,
			Snippet:     paletteSnippet(entry.Text, q),
		})
		if len(hits) >= limit {
			break
		}
	}
	return hits
}

// paletteDocCandidates 把命中的文档包装成命令面板候选。
// 标题是「项目名 · 相对路径」，说明直接放命中片段，既展示来源也参与排序匹配。
//
// 参数：
//   - query：用户输入。
//
// 返回：文档候选；索引尚未构建时返回 nil（构建完成后会重绘补上）。
func (a *App) paletteDocCandidates(query string) []paletteCandidate {
	a.ensureDocSearchIndex()
	hits := searchDocEntries(query, a.docSearch.entries, docSearchPerProject, docSearchLimit)
	if len(hits) == 0 {
		return nil
	}
	out := make([]paletteCandidate, 0, len(hits))
	for _, hit := range hits {
		out = append(out, paletteCandidate{
			ID:       "doc:" + hit.ProjectID + ":" + hit.Rel,
			Category: paletteGroupProject,
			Title:    hit.ProjectName + " · " + hit.Rel,
			Detail:   hit.Snippet,
		})
	}
	return out
}
