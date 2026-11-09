package platform

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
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

// scriptNamePattern 限制能拼进命令的 npm 脚本名：只允许字母、数字与 . _ - : @ /。
// 脚本名来自项目里的 package.json，含 ; & | $ 反引号 空白等字符时会被 shell 解释，
// 因此直接跳过这类名字，不让它们进入建议列表。
var scriptNamePattern = regexp.MustCompile(`^[A-Za-z0-9._:\-@/]+$`)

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
// 单个任务文件损坏或不可读时跳过它并把说明汇总成一条错误返回，其余来源照常解析；
// 文件不存在不算错误。
func Suggest(dir string) ([]Suggestion, error) {
	var out []Suggestion
	var problems []string
	appendSource := func(list []Suggestion, err error) {
		out = append(out, list...)
		if err != nil {
			problems = append(problems, err.Error())
		}
	}
	appendSource(suggestPackageScripts(dir))
	appendSource(suggestTargets(dir, "Makefile", "make ", "Makefile"))
	appendSource(suggestTargets(dir, "justfile", "just ", "justfile"))
	appendSource(suggestConventions(dir))
	if len(problems) == 0 {
		return dedupeSuggestions(out), nil
	}
	return dedupeSuggestions(out), errors.New(strings.Join(problems, "；"))
}

// packageJSON 是 package.json 里我们关心的部分。
type packageJSON struct {
	Scripts map[string]string `json:"scripts"`
}

// suggestPackageScripts 解析 package.json 的 scripts，按名字排序保证顺序稳定。
// 文件不存在时返回空，读取或解析失败时返回说明。
func suggestPackageScripts(dir string) ([]Suggestion, error) {
	data, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("package.json 读取失败：%w", err)
	}
	var pkg packageJSON
	if err := json.Unmarshal(data, &pkg); err != nil {
		return nil, fmt.Errorf("package.json 解析失败：%w", err)
	}
	if len(pkg.Scripts) == 0 {
		return nil, nil
	}
	names := make([]string, 0, len(pkg.Scripts))
	for name := range pkg.Scripts {
		if !scriptNamePattern.MatchString(name) {
			continue
		}
		names = append(names, name)
	}
	sort.Strings(names)

	runner := packageRunner(dir)
	out := make([]Suggestion, 0, len(names))
	for _, name := range names {
		out = append(out, Suggestion{Name: name, Command: runner + " run " + name, Source: "package.json"})
	}
	return out, nil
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
// 文件不存在时返回空，读取失败时返回说明。
func suggestTargets(dir, file, prefix, source string) ([]Suggestion, error) {
	data, err := os.ReadFile(filepath.Join(dir, file))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("%s 读取失败：%w", file, err)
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
	return out, nil
}

// suggestConventions 按标志文件给出各技术栈的惯用命令。
func suggestConventions(dir string) ([]Suggestion, error) {
	var out []Suggestion
	for _, c := range conventions {
		if !fileExists(filepath.Join(dir, c.marker)) {
			continue
		}
		for _, e := range c.entries {
			out = append(out, Suggestion{Name: e.name, Command: e.command, Source: c.source})
		}
	}
	return out, nil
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
