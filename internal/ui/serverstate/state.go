// 文件：ui/serverstate/state.go
// 功能：服务器模块的状态模型：服务器表单草稿、面板草稿、连接测试结果，
//       以及状态 / 面板类型 / 端口等纯逻辑辅助。这里不依赖 App 与页面构建。
// 作者：Portal
// 日期：2026-11-09

package serverstate

import (
	"cc.banmao.portal/portal/internal/domain"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// 服务器页页签：状态驱动，切换只改内存状态、不推路由。
const (
	TabDetail = "detail" // 详情：连接 / 凭据 / 归属 / 配置 / 备注
	TabPanels = "panels" // 管理面板：面板卡片单独成页
)

// 服务器模块的快捷键动作 ID；键位在外壳注册。
const (
	ActionNew      = "server.new"      // 新建服务器
	ActionSave     = "server.save"     // 保存服务器
	ActionTerminal = "server.terminal" // 在终端中打开
	ActionTest     = "server.test"     // 测试连接
	ActionPin      = "server.pin"      // 置顶 / 取消置顶
	ActionRemove   = "server.remove"   // 删除服务器
)

// 状态显示名与存储代码一一对应（顺序一致，下标互相映射）。
var (
	// ServerStatusNames 是「状态」下拉的显示名。
	ServerStatusNames = []string{"运行中", "维护中", "已停止", "已下线"}
	// ServerStatusCodes 是与显示名对应的存储代码。
	ServerStatusCodes = []string{
		domain.ServerStatusRunning, domain.ServerStatusMaintenance,
		domain.ServerStatusStopped, domain.ServerStatusRetired,
	}
)

// 面板类型的下拉显示名与存储代码一一对应。
var (
	// PanelKindNames 是「面板类型」下拉的显示名。
	PanelKindNames = []string{"宝塔", "1Panel", "其他"}
	// PanelKindCodes 是与显示名对应的存储代码。
	PanelKindCodes = []string{domain.PanelKindBT, domain.PanelKind1Panel, domain.PanelKindOther}
)

// Draft 是全服务器页面的表单草稿。
// 端口与密码保持字符串便于输入：端口保存时解析，密码只在内存里、随「保存」写入钥匙串。
type Draft struct {
	ForID string // 草稿所属：服务器 ID 或 "new"
	Name  string
	Host  string
	Port  string
	User  string
	Dir   string
	// Notes 是备注草稿（Markdown），随「保存」落盘。
	Notes string
	// SSHPassword 是 SSH 密码草稿：非空时随「保存」写入钥匙串。
	SSHPassword string
	// Panels 是面板草稿；面板的增删改（含删除）都随「保存」生效。
	Panels []PanelDraft
	// ShowRefs 是引用清单的展开状态；只存在草稿里，不落盘。
	ShowRefs bool

	// 以下为资产信息草稿，随「保存」落盘。

	// Vendor / Region / Company 是云厂商 / 地区 / 所属公司，可空。
	Vendor  string
	Region  string
	Company string
	// Tags 是标签草稿；新增与移除都随「保存」生效。
	Tags []string
	// Spec 是配置规格草稿（CPU / 内存 / 磁盘 / 带宽 / 系统 / 到期时间）。
	Spec domain.ServerSpec
	// Status 是状态草稿（下拉的显示名），保存时转回存储代码。
	Status string
}

// PanelDraft 是面板卡片的编辑草稿；密码只在内存里，不进数据文件。
type PanelDraft struct {
	ID      string // 稳定标识：与钥匙串引用名绑定，不再变化
	Kind    string // 类型：下拉的显示名（保存时转回代码）
	Label   string // 显示名（可空，界面按类型取默认名）
	URL     string
	Account string
	// Password 是密码草稿：非空时随「保存」写入钥匙串。
	Password string
	// Expanded 是字段区的展开状态；只存在草稿里，不落盘（重进页面恢复折叠）。
	Expanded bool
}

// Test 是一台服务器「测试连接」的最近一次结果（只在内存里，重启后清空）。
type Test struct {
	Running bool          // 正在测试
	At      time.Time     // 完成时刻
	Elapsed time.Duration // 往返耗时
	Err     string        // 失败原因；空表示成功
}

// ServerStatusName 返回状态代码的显示名；空与未知代码回落「运行中」。
//
// 参数：
//   - code：存储里的状态代码。
//
// 返回：对应的显示名。
func ServerStatusName(code string) string {
	if i := slices.Index(ServerStatusCodes, code); i >= 0 {
		return ServerStatusNames[i]
	}
	return ServerStatusNames[0]
}

// ServerStatusCode 返回显示名对应的存储代码；未知显示名回落「运行中」。
//
// 参数：
//   - name：下拉的显示名。
//
// 返回：对应的存储代码。
func ServerStatusCode(name string) string {
	if i := slices.Index(ServerStatusNames, name); i >= 0 {
		return ServerStatusCodes[i]
	}
	return domain.ServerStatusRunning
}

// NormalizeServerStatus 把已存的任意状态值规范成已知代码（空与未知回落「运行中」）。
//
// 参数：
//   - code：任意已存状态值。
//
// 返回：已知的状态代码。
func NormalizeServerStatus(code string) string {
	if slices.Contains(ServerStatusCodes, code) {
		return code
	}
	return domain.ServerStatusRunning
}

// PanelKindName 返回类型代码在界面上的显示名；未知代码回落为「其他」。
//
// 参数：
//   - kind：存储里的面板类型代码。
//
// 返回：对应的显示名。
func PanelKindName(kind string) string {
	if i := slices.Index(PanelKindCodes, kind); i >= 0 {
		return PanelKindNames[i]
	}
	return PanelKindNames[len(PanelKindNames)-1]
}

// PanelKindCode 返回显示名对应的类型代码；未知显示名回落为「其他」。
//
// 参数：
//   - name：下拉的显示名。
//
// 返回：对应的存储代码。
func PanelKindCode(name string) string {
	if i := slices.Index(PanelKindNames, name); i >= 0 {
		return PanelKindCodes[i]
	}
	return domain.PanelKindOther
}

// PanelKindDefaultName 返回类型代码的默认显示名（显示名留空时使用）。
//
// 参数：
//   - kind：存储里的面板类型代码。
//
// 返回：默认显示名。
func PanelKindDefaultName(kind string) string {
	switch kind {
	case domain.PanelKindBT:
		return "宝塔面板"
	case domain.PanelKind1Panel:
		return "1Panel"
	default:
		return "面板"
	}
}

// PanelName 返回面板草稿的显示名：留空时按类型取默认名。
//
// 参数：
//   - p：面板草稿。
//
// 返回：用于界面与提示的面板名。
func PanelName(p PanelDraft) string {
	if p.Label != "" {
		return p.Label
	}
	return PanelKindDefaultName(PanelKindCode(p.Kind))
}

// NormalizeAddr 归一化地址：去掉首尾空白，无 scheme 时补 http://。
// 面板地址与项目账号的域名共用。
//
// 参数：
//   - url：原始地址。
//
// 返回：归一化后的地址。
func NormalizeAddr(url string) string {
	url = strings.TrimSpace(url)
	if url == "" || strings.Contains(url, "://") {
		return url
	}
	return "http://" + url
}

// TargetText 返回服务器的目标摘要：user@host:port（用户与端口为空时对应段落省略）。
//
// 参数：
//   - srv：服务器。
//
// 返回：可直接展示的目标摘要。
func TargetText(srv *domain.Server) string {
	text := srv.Host
	if srv.User != "" {
		text = srv.User + "@" + text
	}
	if srv.Port > 0 {
		text += ":" + strconv.Itoa(srv.Port)
	}
	return text
}

// ParsePort 解析端口输入：空表示由 ssh 决定，非法或越界返回可读错误。
// 参数：
//   - text：端口输入框的文本。
//
// 返回：端口号（空输入为 0）与解析错误。
func ParsePort(text string) (int, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, nil
	}
	port, err := strconv.Atoi(text)
	if err != nil || port < 1 || port > 65535 {
		return 0, fmt.Errorf("端口需为 1-65535 的数字")
	}
	return port, nil
}

// NormalizeTags 整理标签：去空白、丢空串、去重（保持先后顺序）。
//
// 参数：
//   - tags：原始标签。
//
// 返回：整理后的标签。
func NormalizeTags(tags []string) []string {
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

// NormalizeSpec 整理配置规格：逐项去空白。
//
// 参数：
//   - spec：原始配置规格。
//
// 返回：整理后的配置规格。
func NormalizeSpec(spec domain.ServerSpec) domain.ServerSpec {
	spec.CPU = strings.TrimSpace(spec.CPU)
	spec.Memory = strings.TrimSpace(spec.Memory)
	spec.Disk = strings.TrimSpace(spec.Disk)
	spec.Bandwidth = strings.TrimSpace(spec.Bandwidth)
	spec.OS = strings.TrimSpace(spec.OS)
	spec.Expiry = strings.TrimSpace(spec.Expiry)
	return spec
}

// AssetSummary 返回页头的资产摘要（公司 · 厂商 · 地区，缺项跳过）；都为空时返回空串。
//
// 参数：
//   - d：服务器草稿。
//
// 返回：用「 · 」连接的资产摘要。
func AssetSummary(d *Draft) string {
	var parts []string
	for _, s := range []string{d.Company, d.Vendor, d.Region} {
		if s = strings.TrimSpace(s); s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, " · ")
}

// draftHasPassword 报告服务器草稿里是否有待写入的密码。
//
// 参数：
//   - d：服务器草稿。
//
// 返回：存在非空密码时为 true。
func draftHasPassword(d *Draft) bool {
	if d.SSHPassword != "" {
		return true
	}
	for _, p := range d.Panels {
		if p.Password != "" {
			return true
		}
	}
	return false
}

// samePanelDrafts 报告面板草稿与已存面板是否一致：逐项比较 ID、类型代码、
// 去空白的显示名与账号，以及规范化后的地址（顺序与保存时一致，按位比较）。
//
// 参数：
//   - drafts：面板草稿；
//   - saved：已存面板。
//
// 返回：逐位一致时为 true。
func samePanelDrafts(drafts []PanelDraft, saved []domain.Panel) bool {
	if len(drafts) != len(saved) {
		return false
	}
	for i := range drafts {
		d, p := drafts[i], saved[i]
		if d.ID != p.ID || PanelKindCode(d.Kind) != p.Kind ||
			strings.TrimSpace(d.Label) != p.Label ||
			NormalizeAddr(d.URL) != p.URL ||
			strings.TrimSpace(d.Account) != p.Account {
			return false
		}
	}
	return true
}

// normalizePanels 把面板草稿整理成存储结构：去空白、地址补 scheme、类型转回代码。
//
// 参数：
//   - d：服务器草稿（会被就地整理）。
//
// 返回：可写入存储的面板列表。
func normalizePanels(d *Draft) []domain.Panel {
	if len(d.Panels) == 0 {
		return nil
	}
	panels := make([]domain.Panel, 0, len(d.Panels))
	for i := range d.Panels {
		p := &d.Panels[i]
		p.Label = strings.TrimSpace(p.Label)
		p.URL = NormalizeAddr(p.URL)
		p.Account = strings.TrimSpace(p.Account)
		panels = append(panels, domain.Panel{
			ID: p.ID, Kind: PanelKindCode(p.Kind), Label: p.Label, URL: p.URL, Account: p.Account,
		})
	}
	return panels
}

// elapsedText 把耗时格式化为紧凑文案：0.4s、12s、3m20s。
//
// 参数：
//   - d：耗时。
//
// 返回：紧凑文案。
func elapsedText(d time.Duration) string {
	switch {
	case d < time.Second:
		return fmt.Sprintf("%.1fs", d.Seconds())
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	default:
		return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
	}
}
