// 文件：deploy.go
// 功能：deploy --dry-run 参数解析、只读计划生成、文本与 JSON 输出。
//       不执行构建、SSH、rsync、远端命令，也不写部署历史或主数据。
// 作者：Portal
// 日期：2026-12-05

package cli

import (
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"cc.banmao.portal/portal/internal/deploy"
	"cc.banmao.portal/portal/internal/service"
	"cc.banmao.portal/portal/internal/storage"
)

// deployPlanOutput 是 dry-run 的稳定 JSON DTO，不包含构建和远端命令正文。
type deployPlanOutput struct {
	DryRun      bool                `json:"dryRun"`      // 恒为 true，便于调用方识别
	Project     deployProjectOutput `json:"project"`     // 项目标识
	Server      deployServerOutput  `json:"server"`      // 服务器与连接目标
	LocalSource string              `json:"localSource"` // 已验证存在的本地源目录
	ReleaseID   string              `json:"releaseId"`   // 本次计划的版本目录名
	ReleaseDir  string              `json:"releaseDir"`  // 远端 release 绝对路径
	CurrentDir  string              `json:"currentDir"`  // 远端 current 软链路径
	Stages      []deploy.Stage      `json:"stages"`      // 与 GUI 一致的阶段顺序和开关
	Config      deployConfigOutput  `json:"config"`      // 非敏感部署策略
}

// deployProjectOutput 描述预检中的项目。
type deployProjectOutput struct {
	ID   string `json:"id"`   // 项目稳定 ID
	Name string `json:"name"` // 项目显示名
	Path string `json:"path"` // 本地项目根
}

// deployServerOutput 描述预检中的服务器与远端目录。
type deployServerOutput struct {
	ID   string `json:"id"`   // 服务器稳定 ID
	Name string `json:"name"` // 服务器显示名
	Host string `json:"host"` // ssh Host 或别名
	Port int    `json:"port"` // ssh 端口，0 表示使用 ssh 配置
	User string `json:"user"` // ssh 用户，空表示使用 Host/ssh 配置
	Dir  string `json:"dir"`  // 项目覆盖或服务器默认的部署基目录
}

// deployConfigOutput 描述会影响阶段和上传行为的非敏感配置。
type deployConfigOutput struct {
	Source           string   `json:"source"`           // 上传源相对项目根的目录
	Excludes         []string `json:"excludes"`         // rsync 排除规则
	DeleteExtraneous bool     `json:"deleteExtraneous"` // 是否删除远端多余文件
	BuildConfigured  bool     `json:"buildConfigured"`  // 是否配置本地构建命令
	PostConfigured   bool     `json:"postConfigured"`   // 是否配置发布后命令
	HealthConfigured bool     `json:"healthConfigured"` // 是否配置健康检查命令
	AutoRollback     bool     `json:"autoRollback"`     // 健康检查失败是否自动回滚
	KeepReleases     int      `json:"keepReleases"`     // 保留版本数，0 表示不清理
}

// parseDeployPlanFlags 解析 deploy <server> --project <project> --dry-run。
// 只接受显式 --project；高风险策略只能读取项目配置，不提供命令行覆盖。
//
// 参数：
//   - args：deploy 之后的参数。
//
// 返回：服务器引用、项目引用、是否 dry-run 和解析错误。
func parseDeployPlanFlags(args []string) (server, project string, dryRun bool, err error) {
	args = reorderFlagsBeforeArgs(args, "--project")
	fs := flag.NewFlagSet("deploy", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	projectValue := fs.String("project", "", "项目 ID 或唯一名称（必填）")
	dryRunValue := fs.Bool("dry-run", false, "只输出部署计划，不执行")
	if err := fs.Parse(args); err != nil {
		return "", "", false, err
	}
	if fs.NArg() != 1 {
		return "", "", false, fmt.Errorf("deploy 需要一个 <服务器> 参数，得到 %s", strings.Join(fs.Args(), " "))
	}
	if strings.TrimSpace(*projectValue) == "" {
		return "", "", false, fmt.Errorf("deploy 必须显式提供 --project <项目 ID 或名称>")
	}
	return fs.Arg(0), *projectValue, *dryRunValue, nil
}

// executeDeployPlan 只读加载数据、构造并校验计划，然后输出。
//
// 参数：
//   - options：已解析的 deploy 参数；
//   - stdout：文本或 JSON 输出。
//
// 返回：数据读取、项目/服务器解析、静态配置、本地目录或输出写入错误。
func executeDeployPlan(options commandOptions, stdout io.Writer) error {
	dir, err := resolveDataDir(options.globals.dataDir)
	if err != nil {
		return err
	}
	store, err := storage.LoadReadOnly(dir)
	if err != nil {
		return err
	}
	core := service.New(store)
	plan, err := core.NewDeployPlan(options.projectID, options.serverArg, time.Now())
	if err != nil {
		return err
	}
	if strings.TrimSpace(plan.ProjectDir) == "" {
		return fmt.Errorf("项目 %s 的本地目录为空", plan.ProjectID)
	}
	if err := plan.CheckLocalSource(); err != nil {
		return err
	}
	output := makeDeployPlanOutput(plan)
	if options.globals.json {
		encoder := newJSONEncoder(stdout)
		if err := encoder.Encode(output); err != nil {
			return fmt.Errorf("写入部署预检 JSON 失败：%w", err)
		}
		return nil
	}
	return writeDeployPlanText(stdout, output)
}

// makeDeployPlanOutput 把共享计划转换为稳定、无命令正文的 DTO。
//
// 参数：
//   - plan：已校验的共享部署计划。
//
// 返回：预检输出对象，Excludes 为空时规范化为空数组。
func makeDeployPlanOutput(plan *deploy.Plan) deployPlanOutput {
	excludes := plan.Excludes
	if excludes == nil {
		excludes = []string{}
	}
	return deployPlanOutput{
		DryRun:  true,
		Project: deployProjectOutput{ID: plan.ProjectID, Name: plan.ProjectName, Path: plan.ProjectDir},
		Server: deployServerOutput{ID: plan.ServerID, Name: plan.ServerName,
			Host: plan.Target.Host, Port: plan.Target.Port, User: plan.Target.User, Dir: plan.Target.Dir},
		LocalSource: plan.Local, ReleaseID: plan.ReleaseID,
		ReleaseDir: plan.ReleaseDir, CurrentDir: plan.CurrentDir,
		Stages: plan.Stages(),
		Config: deployConfigOutput{
			Source: plan.Source, Excludes: excludes, DeleteExtraneous: plan.Delete,
			BuildConfigured: plan.Build != "", PostConfigured: plan.Post != "",
			HealthConfigured: plan.Health != "", AutoRollback: plan.AutoRoll,
			KeepReleases: plan.Keep,
		},
	}
}

// writeDeployPlanText 输出人类可读的阶段、目录与策略。
//
// 参数：
//   - stdout：输出目标；
//   - output：预检 DTO。
//
// 返回：写入错误。
func writeDeployPlanText(stdout io.Writer, output deployPlanOutput) error {
	var builder strings.Builder
	fmt.Fprintln(&builder, "部署预检：不会执行构建、SSH、rsync、远端命令或写入历史")
	fmt.Fprintf(&builder, "项目：%s（%s）\n", output.Project.Name, output.Project.ID)
	fmt.Fprintf(&builder, "服务器：%s（%s）\n", output.Server.Name, output.Server.ID)
	fmt.Fprintf(&builder, "本地源目录：%s\n", output.LocalSource)
	fmt.Fprintf(&builder, "远端目录：%s\n", output.Server.Dir)
	fmt.Fprintf(&builder, "release：%s\n", output.ReleaseDir)
	fmt.Fprintf(&builder, "current：%s\n", output.CurrentDir)
	builder.WriteString("阶段：\n")
	for _, stage := range output.Stages {
		state := "跳过"
		if stage.Enabled {
			state = "将执行"
		}
		fmt.Fprintf(&builder, "  [%s] %s — %s\n", state, stage.Name, stage.Description)
	}
	fmt.Fprintf(&builder, "策略：删除远端多余文件=%t；健康失败自动回滚=%t；保留版本数=%d；排除规则=%d 条\n",
		output.Config.DeleteExtraneous, output.Config.AutoRollback,
		output.Config.KeepReleases, len(output.Config.Excludes))
	_, err := io.WriteString(stdout, builder.String())
	if err != nil {
		return fmt.Errorf("写入部署预检文本失败：%w", err)
	}
	return nil
}
