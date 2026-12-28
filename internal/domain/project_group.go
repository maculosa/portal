// 文件：internal/domain/project_group.go
// 功能：项目内任务、服务器引用与账号引用分组的注册、规范化、重命名、解散与指派纯规则（零 IO）。
// 作者：Portal
// 日期：2026-12-28

package domain

import (
	"fmt"
	"sort"
	"strings"
)

// NormalizeProjectGroup 规范化项目内的分组名：去除首尾空白，空串与保留名「未分组」
// 统一返回空串表示未分组。
//
// 参数：
//   - name：原始分组名。
//
// 返回：规范化后的分组名；未分组返回空串。
func NormalizeProjectGroup(name string) string {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" || trimmed == UngroupedTitle {
		return ""
	}
	return trimmed
}

// mergeGroupNames 合并注册表与成员实际使用的分组名，去重并按名称升序返回。
//
// 参数：
//   - registry：注册表中的分组名（可含空项或带空白的旧数据）。
//   - used：成员当前使用的分组名。
//
// 返回：不含「未分组」、按名称升序的独立分组名切片。
func mergeGroupNames(registry, used []string) []string {
	seen := make(map[string]bool, len(registry)+len(used))
	for _, raw := range registry {
		if name := NormalizeProjectGroup(raw); name != "" {
			seen[name] = true
		}
	}
	for _, raw := range used {
		if name := NormalizeProjectGroup(raw); name != "" {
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

// normalizeGroupInput 校验新建或重命名的目标分组名。
//
// 参数：
//   - raw：用户输入的原始分组名。
//
// 返回：规范化后的非空分组名；为空或等于保留名「未分组」时返回错误。
func normalizeGroupInput(raw string) (string, error) {
	name := NormalizeProjectGroup(raw)
	if name == "" {
		return "", fmt.Errorf("分组名不能为空，也不能使用保留名「%s」", UngroupedTitle)
	}
	return name, nil
}

// containsGroup 判断分组名是否已存在。
func containsGroup(names []string, target string) bool {
	for _, name := range names {
		if name == target {
			return true
		}
	}
	return false
}

// rewriteRegistry 在注册表内把旧分组名替换为新分组名（新名为空串表示移除），返回去重后的注册表。
func rewriteRegistry(registry []string, oldNorm, newNorm string) []string {
	out := make([]string, 0, len(registry)+1)
	seen := make(map[string]bool, len(registry)+1)
	replaced := false
	for _, raw := range registry {
		name := NormalizeProjectGroup(raw)
		if name == "" {
			continue
		}
		if name == oldNorm {
			replaced = true
			if newNorm == "" || seen[newNorm] {
				continue
			}
			name = newNorm
		}
		if !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	if newNorm != "" && !replaced && !seen[newNorm] {
		out = append(out, newNorm)
	}
	return out
}

// groupRenameTarget 校验重命名的目标名，并处理新旧同名无操作与重名冲突。
func groupRenameTarget(existing []string, oldNorm, rawNew string) (string, bool, error) {
	if oldNorm == "" || !containsGroup(existing, oldNorm) {
		return "", false, fmt.Errorf("分组不存在：%s", strings.TrimSpace(oldNorm))
	}
	newName, err := normalizeGroupInput(rawNew)
	if err != nil {
		return "", false, err
	}
	if newName == oldNorm {
		return newName, false, nil
	}
	if containsGroup(existing, newName) {
		return "", false, fmt.Errorf("分组已存在：%s", newName)
	}
	return newName, true, nil
}

// TaskGroupNames 返回项目任务分组名列表：注册表与任务实际使用分组的去重并集，按名称升序，不含未分组。
//
// 返回：按名称升序排列的分组名切片。
func (p Project) TaskGroupNames() []string {
	used := make([]string, 0, len(p.Tasks))
	for _, t := range p.Tasks {
		used = append(used, t.Group)
	}
	return mergeGroupNames(p.TaskGroups, used)
}

// CreateTaskGroup 新建项目任务分组（允许尚无任务的空分组）。
//
// 参数：
//   - name：分组名（首尾空白会被去除）。
//
// 返回：分组名为空、为保留名「未分组」或与已有分组重名时返回错误。
func (p *Project) CreateTaskGroup(name string) error {
	norm, err := normalizeGroupInput(name)
	if err != nil {
		return err
	}
	if containsGroup(p.TaskGroupNames(), norm) {
		return fmt.Errorf("分组已存在：%s", norm)
	}
	p.TaskGroups = append(p.TaskGroups, norm)
	return nil
}

// RenameTaskGroup 重命名项目任务分组，并同步替换所有匹配任务的 Group 字段。
//
// 参数：
//   - oldName：原分组名；
//   - newName：新分组名（规范化后与原名相同时视为无操作）。
//
// 返回：原名不存在、新名为空/保留名或新名与其他分组重名时返回错误。
func (p *Project) RenameTaskGroup(oldName, newName string) error {
	oldNorm := NormalizeProjectGroup(oldName)
	target, changed, err := groupRenameTarget(p.TaskGroupNames(), oldNorm, newName)
	if err != nil || !changed {
		return err
	}
	p.TaskGroups = rewriteRegistry(p.TaskGroups, oldNorm, target)
	for i := range p.Tasks {
		if NormalizeProjectGroup(p.Tasks[i].Group) == oldNorm {
			p.Tasks[i].Group = target
		}
	}
	return nil
}

// DissolveTaskGroup 解散项目任务分组：从注册表移除并清空匹配任务的 Group，绝不删除任务本身。
//
// 参数：
//   - name：要解散的分组名。
//
// 返回：是否有注册表项或成员分组被清理。
func (p *Project) DissolveTaskGroup(name string) bool {
	oldNorm := NormalizeProjectGroup(name)
	if oldNorm == "" {
		return false
	}
	changed := false
	next := rewriteRegistry(p.TaskGroups, oldNorm, "")
	if len(next) != len(p.TaskGroups) {
		changed = true
	}
	p.TaskGroups = next
	for i := range p.Tasks {
		if NormalizeProjectGroup(p.Tasks[i].Group) == oldNorm {
			p.Tasks[i].Group = ""
			changed = true
		}
	}
	return changed
}

// AssignTaskGroup 把指定任务指派到目标分组；目标分组非空且不在注册表时自动登记。
// 目标分组为空或「未分组」时把任务移到未分组。
//
// 参数：
//   - taskID：任务 ID；
//   - group：目标分组名。
//
// 返回：任务 ID 不存在时返回错误。
func (p *Project) AssignTaskGroup(taskID, group string) error {
	for i := range p.Tasks {
		if p.Tasks[i].ID != taskID {
			continue
		}
		target := NormalizeProjectGroup(group)
		p.Tasks[i].Group = target
		if target != "" && !containsGroup(mergeGroupNames(p.TaskGroups, nil), target) {
			p.TaskGroups = append(p.TaskGroups, target)
		}
		return nil
	}
	return fmt.Errorf("任务不存在：%s", taskID)
}

// ServerGroupNames 返回项目服务器引用分组名列表：注册表与实际使用分组的去重并集，升序且不含未分组。
//
// 返回：按名称升序排列的分组名切片。
func (p Project) ServerGroupNames() []string {
	used := make([]string, 0, len(p.Servers))
	for _, ref := range p.Servers {
		used = append(used, ref.Group)
	}
	return mergeGroupNames(p.ServerGroups, used)
}

// CreateServerGroup 新建项目服务器引用分组（仅本项目内生效）。
//
// 参数：
//   - name：分组名。
//
// 返回：分组名为空、为保留名或与已有分组重名时返回错误。
func (p *Project) CreateServerGroup(name string) error {
	norm, err := normalizeGroupInput(name)
	if err != nil {
		return err
	}
	if containsGroup(p.ServerGroupNames(), norm) {
		return fmt.Errorf("分组已存在：%s", norm)
	}
	p.ServerGroups = append(p.ServerGroups, norm)
	return nil
}

// RenameServerGroup 重命名项目服务器引用分组，并同步替换匹配服务器引用的 Group。
//
// 参数：
//   - oldName：原分组名；
//   - newName：新分组名。
//
// 返回：原名不存在、新名为空/保留名或新名重名时返回错误。
func (p *Project) RenameServerGroup(oldName, newName string) error {
	oldNorm := NormalizeProjectGroup(oldName)
	target, changed, err := groupRenameTarget(p.ServerGroupNames(), oldNorm, newName)
	if err != nil || !changed {
		return err
	}
	p.ServerGroups = rewriteRegistry(p.ServerGroups, oldNorm, target)
	for i := range p.Servers {
		if NormalizeProjectGroup(p.Servers[i].Group) == oldNorm {
			p.Servers[i].Group = target
		}
	}
	return nil
}

// DissolveProjectServerGroup 解散项目服务器引用分组：清空引用上的分组标记，不删除服务器引用或全局服务器。
//
// 参数：
//   - name：要解散的分组名。
//
// 返回：是否有注册表项或引用分组被清理。
func (p *Project) DissolveProjectServerGroup(name string) bool {
	oldNorm := NormalizeProjectGroup(name)
	if oldNorm == "" {
		return false
	}
	changed := false
	next := rewriteRegistry(p.ServerGroups, oldNorm, "")
	if len(next) != len(p.ServerGroups) {
		changed = true
	}
	p.ServerGroups = next
	for i := range p.Servers {
		if NormalizeProjectGroup(p.Servers[i].Group) == oldNorm {
			p.Servers[i].Group = ""
			changed = true
		}
	}
	return changed
}

// AssignServerGroup 把项目中指定服务器引用指派到目标分组（未分组传空串或「未分组」），
// 目标分组非空且不在注册表时自动登记。
//
// 参数：
//   - serverID：全局服务器 ID（即引用上的 ServerID）；
//   - group：目标分组名。
//
// 返回：项目中没有该服务器引用时返回错误。
func (p *Project) AssignServerGroup(serverID, group string) error {
	for i := range p.Servers {
		if p.Servers[i].ServerID != serverID {
			continue
		}
		target := NormalizeProjectGroup(group)
		p.Servers[i].Group = target
		if target != "" && !containsGroup(mergeGroupNames(p.ServerGroups, nil), target) {
			p.ServerGroups = append(p.ServerGroups, target)
		}
		return nil
	}
	return fmt.Errorf("项目未引用该服务器：%s", serverID)
}

// AccountGroupNames 返回项目账号引用分组名列表：注册表与实际使用分组的去重并集，升序且不含未分组。
//
// 返回：按名称升序排列的分组名切片。
func (p Project) AccountGroupNames() []string {
	used := make([]string, 0, len(p.Accounts))
	for _, ref := range p.Accounts {
		used = append(used, ref.Group)
	}
	return mergeGroupNames(p.AccountGroups, used)
}

// CreateAccountGroup 新建项目账号引用分组（仅本项目内生效，不影响全局 Account.Group）。
//
// 参数：
//   - name：分组名。
//
// 返回：分组名为空、为保留名或与已有分组重名时返回错误。
func (p *Project) CreateAccountGroup(name string) error {
	norm, err := normalizeGroupInput(name)
	if err != nil {
		return err
	}
	if containsGroup(p.AccountGroupNames(), norm) {
		return fmt.Errorf("分组已存在：%s", norm)
	}
	p.AccountGroups = append(p.AccountGroups, norm)
	return nil
}

// RenameAccountGroup 重命名项目账号引用分组，并同步替换匹配账号引用的 Group，不改动全局账号分组。
//
// 参数：
//   - oldName：原分组名；
//   - newName：新分组名。
//
// 返回：原名不存在、新名为空/保留名或新名重名时返回错误。
func (p *Project) RenameAccountGroup(oldName, newName string) error {
	oldNorm := NormalizeProjectGroup(oldName)
	target, changed, err := groupRenameTarget(p.AccountGroupNames(), oldNorm, newName)
	if err != nil || !changed {
		return err
	}
	p.AccountGroups = rewriteRegistry(p.AccountGroups, oldNorm, target)
	for i := range p.Accounts {
		if NormalizeProjectGroup(p.Accounts[i].Group) == oldNorm {
			p.Accounts[i].Group = target
		}
	}
	return nil
}

// DissolveProjectAccountGroup 解散项目账号引用分组：清空引用上的分组标记，不删除账号引用或修改全局分组。
//
// 参数：
//   - name：要解散的分组名。
//
// 返回：是否有注册表项或引用分组被清理。
func (p *Project) DissolveProjectAccountGroup(name string) bool {
	oldNorm := NormalizeProjectGroup(name)
	if oldNorm == "" {
		return false
	}
	changed := false
	next := rewriteRegistry(p.AccountGroups, oldNorm, "")
	if len(next) != len(p.AccountGroups) {
		changed = true
	}
	p.AccountGroups = next
	for i := range p.Accounts {
		if NormalizeProjectGroup(p.Accounts[i].Group) == oldNorm {
			p.Accounts[i].Group = ""
			changed = true
		}
	}
	return changed
}

// AssignAccountGroup 把项目中指定账号引用指派到目标分组（未分组传空串或「未分组」），
// 目标分组非空且不在注册表时自动登记；绝不修改全局 Account.Group。
//
// 参数：
//   - accountID：全局账号 ID（即引用上的 AccountID）；
//   - group：目标分组名。
//
// 返回：项目中没有该账号引用时返回错误。
func (p *Project) AssignAccountGroup(accountID, group string) error {
	for i := range p.Accounts {
		if p.Accounts[i].AccountID != accountID {
			continue
		}
		target := NormalizeProjectGroup(group)
		p.Accounts[i].Group = target
		if target != "" && !containsGroup(mergeGroupNames(p.AccountGroups, nil), target) {
			p.AccountGroups = append(p.AccountGroups, target)
		}
		return nil
	}
	return fmt.Errorf("项目未引用该账号：%s", accountID)
}
