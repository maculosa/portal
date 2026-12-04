// 文件：run.go
// 功能：portalctl 参数解析、数据目录定位、只读查询与退出码处理。
//       不导入 mygo，不启动窗口，也不调用任何写操作。
// 作者：Portal
// 日期：2026-12-04

// Package cli 实现 portalctl 的命令行接口。
package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"cc.banmao.portal/portal/internal/service"
	"cc.banmao.portal/portal/internal/storage"
)

const (
	// exitOK 表示命令执行成功。
	exitOK = 0
	// exitFailure 表示数据读取或查询失败。
	exitFailure = 1
	// exitUsage 表示命令或参数使用错误。
	exitUsage = 2
	// defaultDeployLimit 是部署历史默认返回条数。
	defaultDeployLimit = 20
)

// usageText 是 portalctl 的完整用法说明。
const usageText = `Portal 只读命令行

用法：
  portalctl [--data-dir DIR] [--json] projects list
  portalctl [--data-dir DIR] [--json] servers list
  portalctl [--data-dir DIR] [--json] tasks list [--project ID]
  portalctl [--data-dir DIR] [--json] deploy history [--project ID] [--server ID] [--limit N]

选项：
  --data-dir DIR  Portal 数据目录；默认使用系统配置目录下的 Portal
  --json          输出 JSON 数组；空结果为 []
  -h, --help      显示帮助

说明：
  本工具只读取 portal.json、history.json 和 deploy-history.json，
  不读取钥匙串，不执行任务或部署，也不会修复/备份损坏的数据文件。
`

// globalOptions 保存所有子命令共用的参数。
type globalOptions struct {
	dataDir string // 显式数据目录；空表示自动定位
	json    bool   // 是否输出 JSON
}

// commandOptions 保存命令和命令专属过滤条件。
type commandOptions struct {
	kind      string // 规范化命令，如 projects.list
	projectID string // 项目过滤
	serverID  string // 服务器过滤
	limit     int    // 部署历史条数
	globals   globalOptions
}

// Run 执行一次 CLI 调用，所有输出都写入调用方提供的 writer。
//
// 参数：
//   - args：不含可执行文件名的命令行参数；
//   - stdout：正常结果与帮助输出；
//   - stderr：错误输出。
//
// 返回：进程退出码；0 成功，1 读取/查询失败，2 参数错误。
func Run(args []string, stdout, stderr io.Writer) int {
	if containsHelp(args) {
		return writeUsage(stdout, exitOK)
	}
	options, err := parseArgs(args)
	if err != nil {
		// stderr 已不可写时没有其他可靠通道，仍以用法错误码退出。
		_, _ = fmt.Fprintf(stderr, "portalctl: %v\n使用 --help 查看用法。\n", err)
		return exitUsage
	}
	if options.kind == "" {
		return writeUsage(stdout, exitOK)
	}
	if err := execute(options, stdout); err != nil {
		_, _ = fmt.Fprintf(stderr, "portalctl: %v\n", err)
		return exitFailure
	}
	return exitOK
}

// writeUsage 输出帮助文本，并在 stdout 写入失败时返回失败码。
//
// 参数：
//   - stdout：帮助输出目标；
//   - successCode：正常输出时返回的退出码。
//
// 返回：写入成功为 successCode，否则为 1。
func writeUsage(stdout io.Writer, successCode int) int {
	if _, err := fmt.Fprint(stdout, usageText); err != nil {
		return exitFailure
	}
	return successCode
}

// parseArgs 解析全局参数、命令和命令专属参数。
//
// 参数：
//   - args：原始命令行参数。
//
// 返回：
//   - 解析后的命令选项；
//   - 缺少参数、未知命令或非法 limit 时返回用法错误。
func parseArgs(args []string) (commandOptions, error) {
	globals, rest, err := extractGlobalFlags(args)
	if err != nil {
		return commandOptions{}, err
	}
	options := commandOptions{globals: globals, limit: defaultDeployLimit}
	if len(rest) == 0 {
		return options, nil
	}
	if len(rest) < 2 {
		return options, fmt.Errorf("缺少子命令，输入为 %q", strings.Join(rest, " "))
	}

	switch rest[0] + " " + rest[1] {
	case "projects list", "servers list":
		options.kind = rest[0] + ".list"
		if err := parseNoArgs(rest[2:]); err != nil {
			return options, err
		}
	case "tasks list":
		options.kind = "tasks.list"
		options.projectID, err = parseFilterFlags(rest[2:])
		if err != nil {
			return options, err
		}
	case "deploy history":
		options.kind = "deploy.history"
		options.projectID, options.serverID, options.limit, err = parseDeployFlags(rest[2:])
		if err != nil {
			return options, err
		}
	default:
		return options, fmt.Errorf("未知命令 %q；可用命令见 --help", strings.Join(rest[:min(2, len(rest))], " "))
	}
	return options, nil
}

// extractGlobalFlags 从任意参数位置提取 --json 与 --data-dir。
// 位于 --project/--server/--limit 后的下一个 token 是该选项的值，不当作全局参数。
//
// 参数：
//   - args：原始参数。
//
// 返回：全局选项、剩余参数和解析错误。
func extractGlobalFlags(args []string) (globalOptions, []string, error) {
	var globals globalOptions
	rest := make([]string, 0, len(args))
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			rest = append(rest, args[index+1:]...)
			break
		}
		if isValueOfLocalFlag(rest, arg) {
			rest = append(rest, arg)
			continue
		}
		switch {
		case arg == "--json":
			globals.json = true
		case arg == "--data-dir":
			if index+1 >= len(args) {
				return globals, nil, fmt.Errorf("--data-dir 缺少目录参数")
			}
			index++
			globals.dataDir = args[index]
			if globals.dataDir == "" {
				return globals, nil, fmt.Errorf("--data-dir 不能为空")
			}
		case strings.HasPrefix(arg, "--data-dir="):
			globals.dataDir = strings.TrimPrefix(arg, "--data-dir=")
			if globals.dataDir == "" {
				return globals, nil, fmt.Errorf("--data-dir 不能为空")
			}
		default:
			rest = append(rest, arg)
		}
	}
	return globals, rest, nil
}

// isValueOfLocalFlag 判断当前 token 是否是前一个本地选项的值。
//
// 参数：
//   - rest：已保留的参数；
//   - arg：当前 token。
//
// 返回：若前一个参数是需要值的本地选项则为 true。
func isValueOfLocalFlag(rest []string, arg string) bool {
	if len(rest) == 0 || !strings.HasPrefix(arg, "-") {
		return false
	}
	switch rest[len(rest)-1] {
	case "--project", "-project", "--server", "-server", "--limit", "-limit":
		return true
	default:
		return false
	}
}

// parseNoArgs 确认无过滤命令没有额外位置参数或未知选项。
//
// 参数：
//   - args：子命令之后的参数。
//
// 返回：存在多余参数时返回错误。
func parseNoArgs(args []string) error {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("多余参数：%s", strings.Join(fs.Args(), " "))
	}
	return nil
}

// parseFilterFlags 解析 tasks list 的 --project 参数。
//
// 参数：
//   - args：子命令之后的参数。
//
// 返回：项目 ID 与解析错误。
func parseFilterFlags(args []string) (string, error) {
	fs := flag.NewFlagSet("tasks list", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	projectID := fs.String("project", "", "项目 ID")
	if err := fs.Parse(args); err != nil {
		return "", err
	}
	if fs.NArg() != 0 {
		return "", fmt.Errorf("多余参数：%s", strings.Join(fs.Args(), " "))
	}
	return *projectID, nil
}

// parseDeployFlags 解析部署历史的 --project、--server 和 --limit。
//
// 参数：
//   - args：history 之后的参数。
//
// 返回：项目 ID、服务器 ID、条数和解析错误。
func parseDeployFlags(args []string) (projectID, serverID string, limit int, err error) {
	fs := flag.NewFlagSet("deploy history", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	project := fs.String("project", "", "项目 ID")
	server := fs.String("server", "", "服务器 ID")
	limitValue := fs.String("limit", strconv.Itoa(defaultDeployLimit), "最多返回条数")
	if err := fs.Parse(args); err != nil {
		return "", "", 0, err
	}
	if fs.NArg() != 0 {
		return "", "", 0, fmt.Errorf("多余参数：%s", strings.Join(fs.Args(), " "))
	}
	limit, err = strconv.Atoi(*limitValue)
	if err != nil || limit <= 0 {
		return "", "", 0, fmt.Errorf("--limit 必须是正整数，得到 %q", *limitValue)
	}
	return *project, *server, limit, nil
}

// containsHelp 判断参数中是否包含帮助标志。
//
// 参数：
//   - args：原始命令行参数。
//
// 返回：包含 -h 或 --help 时为 true。
func containsHelp(args []string) bool {
	for _, arg := range args {
		if arg == "-h" || arg == "--help" {
			return true
		}
	}
	return false
}

// execute 定位数据目录、只读加载并执行对应查询和输出。
//
// 参数：
//   - options：已解析的命令选项；
//   - stdout：表格或 JSON 输出目标。
//
// 返回：目录定位、文件读取、参数过滤或输出写入错误。
func execute(options commandOptions, stdout io.Writer) error {
	dir, err := resolveDataDir(options.globals.dataDir)
	if err != nil {
		return err
	}
	store, err := storage.LoadReadOnly(dir)
	if err != nil {
		return err
	}
	core := service.New(store)

	switch options.kind {
	case "projects.list":
		return writeResult(stdout, options.globals.json, core.ListProjects(), writeProjects)
	case "servers.list":
		return writeResult(stdout, options.globals.json, core.ListServers(), writeServers)
	case "tasks.list":
		items, err := core.ListTasks(options.projectID)
		if err != nil {
			return err
		}
		return writeResult(stdout, options.globals.json, items, writeTasks)
	case "deploy.history":
		items, err := core.ListDeployHistory(service.DeployHistoryFilter{
			ProjectID: options.projectID,
			ServerID:  options.serverID,
		}, options.limit)
		if err != nil {
			return err
		}
		return writeResult(stdout, options.globals.json, items, writeDeployHistory)
	default:
		return fmt.Errorf("不支持的命令：%s", options.kind)
	}
}

// resolveDataDir 确定 Portal 数据目录，并验证目录确实存在。
//
// 参数：
//   - explicit：用户通过 --data-dir 指定的目录；空表示自动定位。
//
// 返回：
//   - 可用于读取的目录路径；
//   - 显式目录不存在、不是目录或系统配置目录不可用时返回错误。
func resolveDataDir(explicit string) (string, error) {
	if explicit != "" {
		dir, err := filepath.Abs(explicit)
		if err != nil {
			return "", fmt.Errorf("解析 --data-dir 失败：%w", err)
		}
		return existingDataDir(dir)
	}
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("定位系统配置目录失败：%w；请使用 --data-dir", err)
	}
	candidates := dataDirCandidates(configDir)
	if dir, ok := firstExistingDataDir(candidates); ok {
		return dir, nil
	}
	return "", fmt.Errorf("未找到 Portal 数据目录，已尝试 %s；请使用 --data-dir 指定", strings.Join(candidates, "、"))
}

// dataDirCandidates 返回系统配置目录下按优先级排列的 Portal 目录。
//
// 参数：
//   - configDir：os.UserConfigDir 返回值。
//
// 返回：大写打包目录与小写开发目录的候选路径。
func dataDirCandidates(configDir string) []string {
	return []string{filepath.Join(configDir, "Portal"), filepath.Join(configDir, "portal")}
}

// findDefaultDataDir 在配置目录中查找第一个实际存在的 Portal 数据目录。
//
// 参数：
//   - configDir：系统配置目录。
//
// 返回：命中的目录；两个候选都不存在时 ok 为 false。
func findDefaultDataDir(configDir string) (dir string, ok bool) {
	return firstExistingDataDir(dataDirCandidates(configDir))
}

// firstExistingDataDir 返回候选列表中第一个存在且为目录的路径。
//
// 参数：
//   - candidates：待检查路径。
//
// 返回：首个有效目录及是否命中。
func firstExistingDataDir(candidates []string) (string, bool) {
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate, true
		}
	}
	return "", false
}

// existingDataDir 验证显式数据目录存在且为目录。
//
// 参数：
//   - dir：已转为绝对路径的数据目录。
//
// 返回：原目录或读取状态错误。
func existingDataDir(dir string) (string, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return "", fmt.Errorf("数据目录不可访问 %s：%w", dir, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("--data-dir 不是目录：%s", dir)
	}
	return dir, nil
}

// newJSONEncoder 创建禁用 HTML 转义、带稳定缩进的 JSON 编码器。
//
// 参数：
//   - stdout：JSON 输出目标。
//
// 返回：配置好的编码器。
func newJSONEncoder(stdout io.Writer) *json.Encoder {
	encoder := json.NewEncoder(stdout)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	return encoder
}

// writeResult 在 JSON 与文本表格之间选择输出方式。
//
// 参数：
//   - stdout：输出目标；
//   - asJSON：是否输出 JSON；
//   - items：任意非 nil 列表；
//   - writeTable：文本表格写入函数。
//
// 返回：序列化或写入错误。
func writeResult[T any](stdout io.Writer, asJSON bool, items []T, writeTable func(io.Writer, []T) error) error {
	if asJSON {
		encoder := newJSONEncoder(stdout)
		if err := encoder.Encode(items); err != nil {
			return fmt.Errorf("写入 JSON 失败：%w", err)
		}
		return nil
	}
	if err := writeTable(stdout, items); err != nil {
		return fmt.Errorf("写入表格失败：%w", err)
	}
	return nil
}
