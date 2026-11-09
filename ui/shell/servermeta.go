package shell

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"portal/internal/storage"
)

// serverStatusNames 与 serverStatusCodes 一一对应：状态下拉的显示名与存储代码。
var (
	serverStatusNames = []string{"运行中", "维护中", "已停止", "已下线"}
	serverStatusCodes = []string{
		storage.ServerStatusRunning, storage.ServerStatusMaintenance,
		storage.ServerStatusStopped, storage.ServerStatusRetired,
	}
)

// serverStatusName 返回状态代码的显示名；空与未知代码回落「运行中」。
func serverStatusName(code string) string {
	if i := slices.Index(serverStatusCodes, code); i >= 0 {
		return serverStatusNames[i]
	}
	return serverStatusNames[0]
}

// serverStatusCode 返回显示名对应的存储代码；未知显示名回落「运行中」。
func serverStatusCode(name string) string {
	if i := slices.Index(serverStatusNames, name); i >= 0 {
		return serverStatusCodes[i]
	}
	return storage.ServerStatusRunning
}

// normalizeServerStatus 把已存的任意状态值规范成已知代码（空与未知回落「运行中」）。
func normalizeServerStatus(code string) string {
	if slices.Contains(serverStatusCodes, code) {
		return code
	}
	return storage.ServerStatusRunning
}

// serverStatusColor 返回状态显示名对应的语义色（列表卡片与表单共用）。
func serverStatusColor(t *ui.Theme, name string) ui.Color {
	switch serverStatusCode(name) {
	case storage.ServerStatusMaintenance:
		return t.Warning
	case storage.ServerStatusStopped:
		return t.TextMuted
	case storage.ServerStatusRetired:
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

// serverAssetSummary 返回页头的资产摘要（公司 · 厂商 · 地区，缺项跳过）；都为空时返回空串。
func serverAssetSummary(d *serverDraft) string {
	var parts []string
	for _, s := range []string{d.Company, d.Vendor, d.Region} {
		if s = strings.TrimSpace(s); s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, " · ")
}

// normalizeServerTags 整理标签：去空白、丢空串、去重（保持先后顺序）。
func normalizeServerTags(tags []string) []string {
	out := make([]string, 0, len(tags))
	for _, tag := range tags {
		tag = strings.TrimSpace(tag)
		if tag == "" || slices.Contains(out, tag) {
			continue
		}
		out = append(out, tag)
	}
	return out
}

// normalizeServerSpec 整理配置规格：逐项去空白。
func normalizeServerSpec(spec storage.ServerSpec) storage.ServerSpec {
	spec.CPU = strings.TrimSpace(spec.CPU)
	spec.Memory = strings.TrimSpace(spec.Memory)
	spec.Disk = strings.TrimSpace(spec.Disk)
	spec.Bandwidth = strings.TrimSpace(spec.Bandwidth)
	spec.OS = strings.TrimSpace(spec.OS)
	spec.Expiry = strings.TrimSpace(spec.Expiry)
	return spec
}
