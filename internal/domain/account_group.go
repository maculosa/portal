// 文件：account_group.go
// 功能：账号管理侧栏的分组规范化、聚合与显示顺序（零 IO、零 UI）。
// 作者：Portal
// 日期：2026-12-07

package domain

import (
	"sort"
	"strings"
)

// AccountUngroupedTitle 是未分组账号在侧栏中的分组标题，也是保留的分组名。
const AccountUngroupedTitle = "未分组"

// AccountGroup 是一个普通账号分组及其组内账号。
// 成员：Name 为规范化后的分组名，空串表示未分组；Accounts 保持传入清单中的相对顺序。
type AccountGroup struct {
	Name     string
	Accounts []Account
}

// NormalizeAccountGroup 清理账号分组名的首尾空白；空白与内置标题「未分组」
// 统一视为未分组，避免自定义分组和系统分段重名。
//
// 参数：
//   - group：原始分组名。
//
// 返回：规范化后的分组名；未分组为空串。
func NormalizeAccountGroup(group string) string {
	name := strings.TrimSpace(group)
	if name == AccountUngroupedTitle {
		return ""
	}
	return name
}

// AccountGroupNames 返回账号库中正在使用的分组名（去重、按名称升序）。
//
// 参数：
//   - accounts：全局账号库。
//
// 返回：不含未分组的分组名列表。
func AccountGroupNames(accounts []Account) []string {
	seen := make(map[string]bool)
	for _, acc := range accounts {
		name := NormalizeAccountGroup(acc.Group)
		if name != "" {
			seen[name] = true
		}
	}
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// AccountSections 生成账号管理列表的分区：置顶账号单独成区，其余按分组聚合。
// 命名分组按名称升序排列，未分组始终置底；置顶账号不再出现在普通分组中。
// 组内保持账号在传入清单里的相对顺序（即用户拖拽维护的顺序）。
//
// 参数：
//   - accounts：全局账号库，按保存顺序传入。
//
// 返回：
//   - pinned：置顶账号；
//   - groups：普通分组，未分组（若有）在最后。
func AccountSections(accounts []Account) (pinned []Account, groups []AccountGroup) {
	indexByName := make(map[string]int)
	ungrouped := -1
	for _, acc := range accounts {
		if !acc.PinnedAt.IsZero() {
			pinned = append(pinned, acc)
			continue
		}
		name := NormalizeAccountGroup(acc.Group)
		if name == "" {
			if ungrouped < 0 {
				ungrouped = len(groups)
				groups = append(groups, AccountGroup{})
			}
			groups[ungrouped].Accounts = append(groups[ungrouped].Accounts, acc)
			continue
		}
		index, ok := indexByName[name]
		if !ok {
			index = len(groups)
			indexByName[name] = index
			groups = append(groups, AccountGroup{Name: name})
		}
		groups[index].Accounts = append(groups[index].Accounts, acc)
	}

	// 只排序命名分组，未分组的位置单独保留在末尾。必须使用独立切片：
	// 复用 groups[:0] 会在遍历时覆盖后面尚未读取的分组。
	named := make([]AccountGroup, 0, len(groups))
	for i, group := range groups {
		if i != ungrouped {
			named = append(named, group)
		}
	}
	sort.Slice(named, func(i, j int) bool { return named[i].Name < named[j].Name })
	if ungrouped >= 0 {
		ungroupedGroup := groups[ungrouped]
		groups = append(named, AccountGroup{Accounts: ungroupedGroup.Accounts})
	} else {
		groups = named
	}
	return pinned, groups
}
