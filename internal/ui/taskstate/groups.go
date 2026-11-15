// 文件：groups.go
// 功能：任务分组的界面状态操作——切换分组折叠（只记在内存里）。
//       分组与组内排序的纯业务规则已迁至 internal/domain/task.go。
// 作者：Portal
// 日期：2026-11-09

package taskstate

// ToggleGroup 切换某个分组的折叠状态（只记在内存里，不写入 portal.json）。
//
// 参数：
//   - group：分组规范名。
func (s *State) ToggleGroup(group string) {
	if s.Collapsed == nil {
		s.Collapsed = map[string]bool{}
	}
	s.Collapsed[group] = !s.Collapsed[group]
}
