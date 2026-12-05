// 文件：internal/ui/palettestate/docs.go
// 功能：把文档正文搜索结果转换为命令面板候选，并限制单项目与全局条数。
// 作者：Portal
// 日期：2026-12-05

package palettestate

import "cc.banmao.portal/portal/internal/ui/docstate"

// 文档搜索的降噪参数：避免一个项目的大量文件淹没其他结果。
const (
	docSearchPerProject = 3  // 单个项目最多返回的文档命中条数
	docSearchLimit      = 20 // 全局最多返回的文档候选条数
)

// docCandidates 触发文档索引构建并把命中包装成命令面板候选。
// 标题是「项目名 · 相对路径」，说明直接放命中片段，既展示来源也参与排序匹配。
//
// 参数：
//   - docs：文档页控制器；
//   - query：用户输入。
//
// 返回：文档候选；索引尚未构建时可能为空，构建完成后由 shell 重绘补上。
func docCandidates(docs *docstate.Controller, query string) []Candidate {
	docs.EnsureSearchIndex()
	hits := docs.Search(query, docSearchPerProject, docSearchLimit)
	if len(hits) == 0 {
		return nil
	}
	out := make([]Candidate, 0, len(hits))
	for _, hit := range hits {
		out = append(out, Candidate{
			ID:       "doc:" + hit.ProjectID + ":" + hit.Rel,
			Category: GroupProject,
			Title:    hit.ProjectName + " · " + hit.Rel,
			Detail:   hit.Snippet,
		})
	}
	return out
}
