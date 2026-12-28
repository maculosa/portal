// 文件：internal/platform/docs/exclude.go
// 功能：项目文档额外排除目录规则的规范化、匹配与扫描后过滤纯函数（仅用标准库）。
// 作者：Portal
// 日期：2026-12-28

package docs

import (
	"fmt"
	"path"
	"strings"
)

// NormalizeExcludeRule 规范化一条文档排除目录规则：去除首尾空白、反斜杠转斜杠、
// 去掉开头 ./ 与结尾 /，并用 path.Clean 归一内部空段与 . 段（如 a//b → a/b、a/./b → a/b）。
// 规范化后不含 / 的纯名称规则（如 docs、./docs/）表示匹配任意层级同名目录；
// 含 / 的规则表示相对项目根的目录路径。
//
// 参数：
//   - rule：原始规则文本，如 tmp、docs/草稿、a//b。
//
// 返回：规范化后的规则；规范化后为空、.、..、以 .. 段开头（原始规则含 .. 段也拒绝）或绝对路径时返回错误。
func NormalizeExcludeRule(rule string) (string, error) {
	s := strings.TrimSpace(strings.ReplaceAll(rule, `\`, "/"))
	if strings.HasPrefix(s, "/") {
		return "", fmt.Errorf("排除目录不能是绝对路径：%s", rule)
	}
	for _, seg := range strings.Split(s, "/") {
		if seg == ".." {
			return "", fmt.Errorf("排除目录不能包含 .. 段：%s", rule)
		}
	}
	for strings.HasPrefix(s, "./") {
		s = strings.TrimPrefix(s, "./")
	}
	s = strings.TrimRight(s, "/")
	s = path.Clean(s)
	if s == "" || s == "." || s == ".." || strings.HasPrefix(s, "../") || strings.HasPrefix(s, "/") {
		return "", fmt.Errorf("排除目录不能为空或项目根目录：%s", rule)
	}
	return s, nil
}

// NormalizeExcludeRules 批量规范化排除规则并去重（保留首次出现顺序）。
//
// 参数：
//   - rules：原始规则列表。
//
// 返回：去重后的规范化规则；任一规则非法时返回对应的错误。
func NormalizeExcludeRules(rules []string) ([]string, error) {
	seen := make(map[string]bool, len(rules))
	out := make([]string, 0, len(rules))
	for _, raw := range rules {
		rule, err := NormalizeExcludeRule(raw)
		if err != nil {
			return nil, err
		}
		if !seen[rule] {
			seen[rule] = true
			out = append(out, rule)
		}
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

// ExcludedRel 判断相对项目根的目录路径是否命中任一额外排除规则。
// 不含 / 的规则匹配路径中任意一级同名目录；含 / 的规则只匹配该相对路径本身及其下级目录。
//
// 参数：
//   - relDir：相对项目根的目录路径（斜杠分隔；根目录传空串或 .）。
//   - excludes：排除规则列表（未规范化的项会被跳过）。
//
// 返回：命中任一有效规则返回 true。
func ExcludedRel(relDir string, excludes []string) bool {
	if len(excludes) == 0 {
		return false
	}
	dir := strings.TrimPrefix(strings.ReplaceAll(relDir, `\`, "/"), "./")
	dir = strings.Trim(dir, "/")
	if dir == "" || dir == "." {
		return false
	}
	for _, raw := range excludes {
		rule, err := NormalizeExcludeRule(raw)
		if err != nil {
			continue
		}
		if strings.Contains(rule, "/") {
			if dir == rule || strings.HasPrefix(dir, rule+"/") {
				return true
			}
			continue
		}
		for _, seg := range strings.Split(dir, "/") {
			if seg == rule {
				return true
			}
		}
	}
	return false
}

// FilterExcluded 对 List 结果做排除规则后过滤，供只实现 List 的 DocReader 回退使用。
// 目录为空时会从 Rel 推导相对目录，兼容只填 Rel 的假实现。
//
// 参数：
//   - list：扫描得到的文档列表。
//   - excludes：额外排除规则列表。
//
// 返回：不在被排除目录下的文档列表（保持原有顺序；excludes 为空时原样返回）。
func FilterExcluded(list []Doc, excludes []string) []Doc {
	if len(excludes) == 0 || len(list) == 0 {
		return list
	}
	out := make([]Doc, 0, len(list))
	for _, d := range list {
		if !ExcludedRel(docDir(d), excludes) {
			out = append(out, d)
		}
	}
	return out
}

// ListWithExcludes 用统一规则扫描文档：reader 支持 ListExcluding 时直接下推给扫描器跳过目录，
// 否则先调用 List 再用 FilterExcluded 后过滤（fakeDocs 等旧实现无需改动）。
//
// 参数：
//   - reader：文档扫描器。
//   - root：项目根目录路径。
//   - excludes：额外排除规则列表。
//
// 返回：排除后的文档列表；扫描器返回的错误原样返回。
func ListWithExcludes(reader DocReader, root string, excludes []string) ([]Doc, error) {
	if ex, ok := reader.(interface {
		ListExcluding(root string, excludes []string) ([]Doc, error)
	}); ok {
		return ex.ListExcluding(root, excludes)
	}
	list, err := reader.List(root)
	if err != nil {
		return nil, err
	}
	return FilterExcluded(list, excludes), nil
}

// docDir 返回文档的相对目录（斜杠分隔），兼容只填了 Rel 的 Doc。
func docDir(d Doc) string {
	if d.Dir != "" {
		return d.Dir
	}
	dir := path.Dir(d.Rel)
	if dir == "." {
		return ""
	}
	return dir
}
