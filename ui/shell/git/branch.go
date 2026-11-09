// 文件：branch.go
// 功能：Git 分支面板的行构造与索引：本地 / 远程分节、名称过滤、展示排序，
//       以及正在查看的分支与选中提交在列表中的行号换算。
//       这里只放无状态的纯函数，不依赖 App 与页面状态。
// 作者：Portal
// 日期：2026-11-09

package git

import (
	"strings"

	"portal/internal/platform"
)

// BranchItem 是分支面板中的一行：Title 非空表示分节标题，否则 Branch 是一个分支。
type BranchItem struct {
	Title  string          // 分节标题（「本地」「远程」）；非空时该行是标题，不可选
	Branch platform.Branch // 分支；Title 为空时有效
}

// BranchItems 生成分支面板的行：本地与远程各自带一个分节标题。
//
// 参数：
//   - branches：git 返回的分支列表（时间倒序）。
//
// 返回：按本地、远程分节排布的行。
func BranchItems(branches []platform.Branch) []BranchItem {
	return BranchItemsFiltered(branches, "", nil)
}

// BranchItemsFiltered 生成分支面板的行：先按过滤词筛选分支（名称子串，大小写不敏感），
// 再按本地 / 远程分节排布；折叠的分节只保留标题行（点击标题可再展开）。
//
// 参数：
//   - branches：分支列表；
//   - filter：名称过滤词，空字符串表示不过滤；
//   - collapsed：分节折叠状态，键为「本地」「远程」。
//
// 返回：过滤并分节后的行。
func BranchItemsFiltered(branches []platform.Branch, filter string, collapsed map[string]bool) []BranchItem {
	rows := BranchRows(FilterBranches(branches, filter))
	locals := 0
	for _, b := range rows {
		if b.Local {
			locals++
		}
	}
	var items []BranchItem
	if locals > 0 {
		items = append(items, BranchItem{Title: "本地"})
		if !collapsed["本地"] {
			for _, b := range rows[:locals] {
				items = append(items, BranchItem{Branch: b})
			}
		}
	}
	if len(rows) > locals {
		items = append(items, BranchItem{Title: "远程"})
		if !collapsed["远程"] {
			for _, b := range rows[locals:] {
				items = append(items, BranchItem{Branch: b})
			}
		}
	}
	return items
}

// FilterBranches 按名称子串过滤分支（大小写不敏感）；过滤词为空时原样返回。
//
// 参数：
//   - branches：分支列表；
//   - filter：名称过滤词。
//
// 返回：名称包含过滤词的分支。
func FilterBranches(branches []platform.Branch, filter string) []platform.Branch {
	needle := strings.ToLower(strings.TrimSpace(filter))
	if needle == "" {
		return branches
	}
	var out []platform.Branch
	for _, b := range branches {
		if strings.Contains(strings.ToLower(b.Name), needle) {
			out = append(out, b)
		}
	}
	return out
}

// BranchRows 排布分支面板的展示顺序：本地在前、远程在后，各自保持 git 的时间倒序。
//
// 参数：
//   - branches：分支列表。
//
// 返回：本地在前、远程在后的分支列表。
func BranchRows(branches []platform.Branch) []platform.Branch {
	rows := make([]platform.Branch, 0, len(branches))
	for _, b := range branches {
		if b.Local {
			rows = append(rows, b)
		}
	}
	for _, b := range branches {
		if !b.Local {
			rows = append(rows, b)
		}
	}
	return rows
}

// BranchItemIndex 返回正在查看的分支在面板中的行号；空名字表示跟随当前 HEAD。
//
// 参数：
//   - items：分支面板的行；
//   - branch：正在查看的分支名，空字符串表示当前 HEAD。
//
// 返回：行号；找不到时返回 -1。
func BranchItemIndex(items []BranchItem, branch string) int {
	for i, item := range items {
		if item.Title != "" {
			continue
		}
		if branch == "" && item.Branch.Current {
			return i
		}
		if branch != "" && item.Branch.Name == branch {
			return i
		}
	}
	return -1
}

// CommitRowIndex 返回选中提交在列表中的行号；不在列表里（或被过滤掉）时返回 -1。
//
// 参数：
//   - commits：提交列表；
//   - hash：选中提交的哈希，空字符串表示未选中。
//
// 返回：行号；找不到时返回 -1。
func CommitRowIndex(commits []platform.Commit, hash string) int {
	if hash == "" {
		return -1
	}
	for i, commit := range commits {
		if commit.Hash == hash {
			return i
		}
	}
	return -1
}
