// 文件：internal/domain/server.go
// 功能：服务器及其面板、规格的领域模型（纯数据结构，零 IO、零 UI、零文件系统）。
// 作者：Portal
// 日期：2026-11-10

package domain

import "time"

// Server 是一台可执行远端命令的服务器；凭据不在这里，全部交给系统 ssh。
type Server struct {
	// ID 是稳定标识（NewID 生成），项目引用与界面路由都用它。
	ID string `json:"id"`
	// Name 是显示名，如「生产 web 1」。
	Name string `json:"name"`
	// Host 是 ssh 目标：~/.ssh/config 别名，或 user@host 形式。
	Host string `json:"host"`
	// Port 是 ssh 端口；0 表示由 ssh 决定（含配置文件里的 Port）。
	Port int `json:"port,omitempty"`
	// User 是登录用户；空表示由 Host 或 ssh 配置决定。
	User string `json:"user,omitempty"`
	// Dir 是默认远端工作目录，可为空。
	Dir string `json:"dir,omitempty"`
	// Notes 是备注文本（Markdown），可为空。
	Notes string `json:"notes,omitempty"`
	// Panels 是这台服务器上登记的管理面板（宝塔 / 1Panel 等），可为空切片。
	// 面板的密码存在系统钥匙串里，不落盘。
	Panels []Panel `json:"panels,omitempty"`

	// 以下为资产信息（可空）：记录这台机器是谁的、在哪、什么规格。

	// Vendor 是云厂商或机房，如「阿里云」「腾讯云」「自建机房」，可为空。
	Vendor string `json:"vendor,omitempty"`
	// Region 是机房所在地区，如「华东1（杭州）」「香港」，可为空。
	Region string `json:"region,omitempty"`
	// Company 是这台服务器所属的公司 / 业务方，如「宸阳」，可为空。
	Company string `json:"company,omitempty"`
	// Tags 是资产标签集合，可为空切片。
	Tags []string `json:"tags,omitempty"`
	// Spec 是配置规格（CPU / 内存 / 磁盘 / 带宽 / 系统 / 到期时间），可为空。
	Spec ServerSpec `json:"spec,omitzero"`
	// Status 是人工维护的运行状态，存稳定代码（见 ServerStatus* 常量）；
	// 空（含旧数据与未知代码）一律按 ServerStatusRunning 处理。
	Status string `json:"status,omitempty"`
	// PinnedAt 是最近一次置顶的时间，零值表示未置顶；服务器侧栏把置顶的排在最前。
	PinnedAt time.Time `json:"pinnedAt,omitzero"`
}

// 服务器状态：存进 JSON 的稳定值，界面负责中文显示与颜色。
const (
	ServerStatusRunning     = "running"     // 运行中
	ServerStatusMaintenance = "maintenance" // 维护中
	ServerStatusStopped     = "stopped"     // 已停止
	ServerStatusRetired     = "retired"     // 已下线
)

// ServerSpec 是一台服务器的配置规格；字段是宽松文本（不做单位校验），全部可空。
type ServerSpec struct {
	// CPU 是 CPU 核数，如「2」。
	CPU string `json:"cpu,omitempty"`
	// Memory 是内存大小（GB），如「4」。
	Memory string `json:"memory,omitempty"`
	// Disk 是磁盘大小（GB），如「80」。
	Disk string `json:"disk,omitempty"`
	// Bandwidth 是带宽（Mbps），如「5」。
	Bandwidth string `json:"bandwidth,omitempty"`
	// OS 是操作系统，如「CentOS 7.9」。
	OS string `json:"os,omitempty"`
	// Expiry 是到期时间（YYYY-MM-DD 文本），如「2026-12-31」。
	Expiry string `json:"expiry,omitempty"`
}

// Panel 是服务器上一个管理面板的登记信息；密码放在系统钥匙串里，不落盘。
type Panel struct {
	// ID 是稳定标识（NewID 生成），钥匙串以它定位密码。
	ID string `json:"id"`
	// Kind 是面板类型，存稳定代码（见 PanelKind* 常量）。
	Kind string `json:"kind"`
	// Label 是显示名；空时界面按 Kind 取默认名。
	Label string `json:"label,omitempty"`
	// URL 是面板地址（含端口与安全入口），可为空。
	URL string `json:"url,omitempty"`
	// Account 是面板登录账号，可为空。
	Account string `json:"account,omitempty"`
}

// 面板类型：存进 JSON 的稳定值，界面负责中文显示。
const (
	PanelKindBT     = "bt"     // 宝塔面板
	PanelKind1Panel = "1panel" // 1Panel
	PanelKindOther  = "other"  // 其他面板
)
