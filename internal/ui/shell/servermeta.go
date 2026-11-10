// 文件：servermeta.go
// 功能：服务器页的展示辅助：状态下拉与语义色、厂商 / 地区建议、标签建议。
//       状态与规格的纯逻辑已迁到 ui/shell/server，这里只保留页面适配。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	"slices"

	"github.com/egoist/mygo/ui"

	serverpkg "cc.banmao.portal/portal/internal/ui/shell/server"
)

// serverStatusNames 是状态下拉的显示名（与存储代码一一对应，映射在服务器模块里）。
var serverStatusNames = serverpkg.ServerStatusNames

// serverStatusName 返回状态代码的显示名；空与未知代码回落「运行中」。
func serverStatusName(code string) string { return serverpkg.ServerStatusName(code) }

// serverStatusColor 返回状态显示名对应的语义色（列表卡片与表单共用）。
func serverStatusColor(t *ui.Theme, name string) ui.Color {
	switch serverpkg.ServerStatusCode(name) {
	case domain.ServerStatusMaintenance:
		return t.Warning
	case domain.ServerStatusStopped:
		return t.TextMuted
	case domain.ServerStatusRetired:
		return t.Danger
	default:
		return t.Success
	}
}

// cloudVendors 是「云厂商」的下拉选项（以国内厂商为主，含「自建机房」「其他厂商」兜底）。
var cloudVendors = []string{
	"阿里云", "腾讯云", "华为云", "百度智能云", "京东云", "金山云",
	"天翼云", "移动云", "联通云", "火山引擎", "UCloud", "青云",
	"七牛云", "又拍云", "浪潮云", "华云数据", "自建机房", "其他厂商",
}

// commonRegions 是「地区」的输入建议（仅建议，允许自由填写）。
var commonRegions = []string{
	"华北（北京）", "华东（上海）", "华东（杭州）", "华东（南京）",
	"华南（广州）", "华南（深圳）", "西南（成都）", "西南（重庆）",
	"华中（武汉）", "西北（西安）", "香港", "新加坡", "东京", "首尔",
	"硅谷", "法兰克福", "其他地区",
}

// serverTagSuggestions 返回全部服务器已用过的标签（去重、保持出现顺序），供标签输入建议。
func (a *App) serverTagSuggestions() []string {
	var out []string
	for _, srv := range a.store.Servers() {
		for _, tag := range srv.Tags {
			if !slices.Contains(out, tag) {
				out = append(out, tag)
			}
		}
	}
	return out
}

// normalizeAddr 归一化地址：去掉首尾空白，无 scheme 时补 http://。
func normalizeAddr(url string) string { return serverpkg.NormalizeAddr(url) }
