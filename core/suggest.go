package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Suggestion 是一条可导入的任务建议。
type Suggestion struct {
	// Name 是建议的任务名。
	Name string
	// Command 是建议的命令行。
	Command string
	// Source 是来源说明，如 package.json、Makefile、惯用命令（Go）。
	Source string
}

// targetPattern 匹配 Makefile 目标与 justfile 配方行：
// 行首是名字，紧跟冒号，且冒号后不是等号（排除 `VAR := x` 这类赋值）。
var targetPattern = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9._/-]*):([^=]|$)`)

// conventionEntry 是一条惯用命令。
type conventionEntry struct {
	name    string
	command string
}

// convention 是一组按标志文件触发的惯用命令。
type convention struct {
	marker  string
	source  string
	entries []conventionEntry
}

// conventions 是常见技术栈的惯用命令；标志文件存在时才给出。
var conventions = []convention{
	{"go.mod", "惯用命令（Go）", []conventionEntry{
		{"构建", "go build ./..."},
		{"测试", "go test ./..."},
		{"运行", "go run ."},
	}},
	{"Cargo.toml", "惯用命令（Rust）", []conventionEntry{
		{"构建", "cargo build"},
		{"测试", "cargo test"},
		{"运行", "cargo run"},
	}},
	{"pubspec.yaml", "惯用命令（Flutter）", []conventionEntry{
		{"运行", "flutter run"},
		{"测试", "flutter test"},
		{"构建", "flutter build macos"},
	}},
}

// Suggest 解析 dir 下项目里的任务定义，返回可导入的任务建议。
// 结果是即时的只读快照，不落盘；显式任务文件（package.json / Makefile / justfile）
// 优先于惯用命令，按命令去重。
func Suggest(dir string) []Suggestion {
	var out []Suggestion
	out = append(out, suggestPackageScripts(dir)...)
	out = append(out, suggestTargets(dir, "Makefile", "make ", "Makefile")...)
	out = append(out, suggestTargets(dir, "justfile", "just ", "justfile")...)
	out = append(out, suggestConventions(dir)...)
	return dedupeSuggestions(out)
}

// packageJSON 是 package.json 里我们关心的部分。
type packageJSON struct {
	Scripts map[string]string `json:"scripts"`
}

// suggestPackageScripts 解析 package.json 的 scripts，按名字排序保证顺序稳定。
func suggestPackageScripts(dir string) []Suggestion {
	data, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		return nil
	}
	var pkg packageJSON
	if err := json.Unmarshal(data, &pkg); err != nil || len(pkg.Scripts) == 0 {
		return nil
	}
	names := make([]string, 0, len(pkg.Scripts))
	for name := range pkg.Scripts {
		names = append(names, name)
	}
	sort.Strings(names)

	runner := packageRunner(dir)
	out := make([]Suggestion, 0, len(names))
	for _, name := range names {
		out = append(out, Suggestion{Name: name, Command: runner + " run " + name, Source: "package.json"})
	}
	return out
}

// packageRunner 按锁文件判断包管理器，默认 npm。
func packageRunner(dir string) string {
	switch {
	case fileExists(filepath.Join(dir, "pnpm-lock.yaml")):
		return "pnpm"
	case fileExists(filepath.Join(dir, "yarn.lock")):
		return "yarn"
	default:
		return "npm"
	}
}

// suggestTargets 从 Makefile 或 justfile 这类行式任务文件里提取目标。
// 行扫描是简化处理：条件、包含等复杂语法不解析。
func suggestTargets(dir, file, prefix, source string) []Suggestion {
	data, err := os.ReadFile(filepath.Join(dir, file))
	if err != nil {
		return nil
	}
	var out []Suggestion
	seen := make(map[string]bool)
	for _, line := range strings.Split(string(data), "\n") {
		m := targetPattern.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil || seen[m[1]] {
			continue
		}
		seen[m[1]] = true
		out = append(out, Suggestion{Name: m[1], Command: prefix + m[1], Source: source})
	}
	return out
}

// suggestConventions 按标志文件给出各技术栈的惯用命令。
func suggestConventions(dir string) []Suggestion {
	var out []Suggestion
	for _, c := range conventions {
		if !fileExists(filepath.Join(dir, c.marker)) {
			continue
		}
		for _, e := range c.entries {
			out = append(out, Suggestion{Name: e.name, Command: e.command, Source: c.source})
		}
	}
	return out
}

// dedupeSuggestions 按命令去重，保留首次出现。
func dedupeSuggestions(list []Suggestion) []Suggestion {
	seen := make(map[string]bool, len(list))
	out := make([]Suggestion, 0, len(list))
	for _, s := range list {
		if s.Command == "" || seen[s.Command] {
			continue
		}
		seen[s.Command] = true
		out = append(out, s)
	}
	return out
}

// fileExists 报告路径是否存在。
func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
