// 文件：command.go
// 功能：服务器页签的命令、部署参数、信息条与输出区。
// 作者：Portal
// 日期：2026-11-15

package server

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/remotestate"
	"cc.banmao.portal/portal/internal/ui/serverstate"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// remoteTargetText 返回信息条显示的目标：deploy@host:22（端口为 0 时省略）。
//
// 参数：
//   - srv：服务器。
//
// 返回：用户@主机:端口形式的摘要。
func remoteTargetText(srv *domain.Server) string { return serverstate.TargetText(srv) }

// dirInput 构建项目在这台服务器上的远端目录输入：留空时用服务器的默认目录。
// 就地写入项目引用并落盘（与项目名称的编辑方式一致）。
func dirInput(c *ui.Context, h Host, p *domain.Project, srv *domain.Server) {
	i := remotestate.RefIndex(p, srv.ID)
	if i < 0 {
		return
	}
	input := ui.TextInput(c, &p.Servers[i].Dir).
		Placeholder("远端目录：留空用服务器的默认目录（" + dirOrLogin(srv.Dir) + "）").
		Label("项目远端目录").Font("monospace").FillWidth()
	if input.Changed() {
		h.Persist()
	}
}

// dirOrLogin 返回服务器默认目录的说明文案：为空时表示远端登录目录。
//
// 参数：
//   - dir：服务器的默认远端目录。
//
// 返回：用于占位符的目录说明。
func dirOrLogin(dir string) string {
	if dir == "" {
		return "登录目录"
	}
	return dir
}

// historyRow 构建历史下拉：每台服务器最近执行的命令，选中即填入命令输入。
func historyRow(c *ui.Context, s *remotestate.State, serverID string) {
	t := c.Theme()
	hist := s.History[serverID]
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "最近").FontSize(12).TextColor(t.TextMuted)
		if len(hist) == 0 {
			// 历史为空时下拉不可用，只作提示。
			none := "暂无历史"
			ui.Select(c, &none, []string{none}).Label("历史命令").Disabled(true)
			return
		}
		if ui.Select(c, &s.HistorySel, hist).Label("历史命令").Changed() {
			s.Cmd = s.HistorySel
		}
	})
}

// deployParams 构建部署参数区：构建命令、上传内容、排除规则、删除开关与发布后命令。
func deployParams(c *ui.Context, h Host, p *domain.Project, s *remotestate.State, srv *domain.Server) {
	i := remotestate.RefIndex(p, srv.ID)
	if i < 0 {
		return
	}
	ref := &p.Servers[i]
	s.SyncExcludesDraft(srv.ID, ref)
	ui.Column(c).Padding(10).Radius(c.Theme().Radius).Border(1, c.Theme().Border).Children(func() {
		ui.Form(c, func() {
			// 注意：Field 的内容列是垂直布局，TextInput 必须用 FillWidth 撑宽；
			// 用 Grow(1) 会在垂直方向生效，输入框宽度塌陷为 0 而不可见。
			ui.Field(c, "构建命令", func() {
				if ui.TextInput(c, &ref.Build).Placeholder("在项目根执行，留空跳过").
					Font("monospace").FillWidth().Changed() {
					h.Persist()
				}
			})
			ui.Field(c, "上传内容", func() {
				if ui.TextInput(c, &ref.Source).Placeholder("项目内相对目录，留空为项目根").
					Font("monospace").FillWidth().Changed() {
					h.Persist()
				}
			})
			ui.Field(c, "排除规则", func() {
				area := ui.TextArea(c, &s.ExcludesDraft).Placeholder("每行一条，如 node_modules、*.log").
					Font("monospace").Height(60).Grow(1)
				if area.Changed() {
					ref.Excludes = domain.ParseEnvLines(s.ExcludesDraft)
					h.Persist()
				}
			})
			ui.Field(c, "删除远端多余文件", func() {
				if ui.Checkbox(c, &ref.DeleteExtraneous, "不可逆：会删掉远端目录里不在本地内容中的文件").
					Changed() {
					h.Persist()
				}
			})
			ui.Field(c, "发布后命令", func() {
				if ui.TextInput(c, &ref.Post).Placeholder("在远端目录内执行，留空跳过").
					Font("monospace").FillWidth().Changed() {
					h.Persist()
				}
			})
			ui.Field(c, "健康检查命令", func() {
				if ui.TextInput(c, &ref.Health).
					Placeholder("在 current 内执行，非 0 退出即失败；留空跳过，建议自带超时").
					Font("monospace").FillWidth().Changed() {
					h.Persist()
				}
			})
			ui.Field(c, "健康检查失败自动回滚", func() {
				if ui.Checkbox(c, &ref.AutoRollback, "失败时把 current 切回上一个发布版本").
					Changed() {
					h.Persist()
				}
			})
			ui.Field(c, "保留版本数", func() {
				s.SyncKeepDraft(srv.ID, ref)
				if ui.NumberInput(c, &s.KeepDraft, 0, 100, 1).Changed() {
					ref.KeepReleases = int(s.KeepDraft)
					h.Persist()
				}
				widget.FieldHint(c, "0 表示不清理；当前版本与上一个版本始终保留")
			})
		})
	})
}
