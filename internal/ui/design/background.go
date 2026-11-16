// 文件：internal/ui/design/background.go
// 功能：窗口背景的视觉资源与纯计算：内置预设表、十六进制颜色解析、
//       内容面板不透明度的底色计算。
// 作者：Portal
// 日期：2026-11-16

package design

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// 背景模式与图片填充方式的取值；与 domain.Background 的存储值一致。
const (
	BackdropAurora   = ""         // 内置极光（默认）
	BackdropPreset   = "preset"   // 内置预设
	BackdropSolid    = "solid"    // 纯色
	BackdropGradient = "gradient" // 双色渐变
	BackdropImage    = "image"    // 本地图片

	ImageFitCover   = "cover"   // 铺满，超出裁剪
	ImageFitContain = "contain" // 适应，完整显示
)

// Preset 是一套内置背景预设：浅色 / 深色各一组渐变与三团柔光。
type Preset struct {
	ID    string // 预设 ID，写入 domain.Background.Preset
	Label string // 设置页显示名
	// 渐变两端色。
	LightFrom, LightTo ui.Color
	DarkFrom, DarkTo   ui.Color
	// 三团柔光色，位置由绘制层统一决定。
	LightBlobs [3]ui.Color
	DarkBlobs  [3]ui.Color
}

// backdropPresets 是内置预设表；顺序即设置页里的展示顺序。
var backdropPresets = []Preset{
	{
		ID: "ocean", Label: "深海",
		LightFrom: ui.Hex("#E4F0F7"), LightTo: ui.Hex("#EAF1FA"),
		DarkFrom: ui.Hex("#061018"), DarkTo: ui.Hex("#08141F"),
		LightBlobs: [3]ui.Color{
			ui.RGBA(14, 165, 233, 0.10), ui.RGBA(6, 182, 212, 0.08), ui.RGBA(59, 130, 246, 0.07),
		},
		DarkBlobs: [3]ui.Color{
			ui.RGBA(14, 165, 233, 0.14), ui.RGBA(6, 182, 212, 0.11), ui.RGBA(37, 99, 235, 0.10),
		},
	},
	{
		ID: "sunrise", Label: "晨曦",
		LightFrom: ui.Hex("#FBEEE4"), LightTo: ui.Hex("#F8EDF2"),
		DarkFrom: ui.Hex("#170E0A"), DarkTo: ui.Hex("#1B1016"),
		LightBlobs: [3]ui.Color{
			ui.RGBA(249, 115, 22, 0.10), ui.RGBA(236, 72, 153, 0.08), ui.RGBA(234, 179, 8, 0.07),
		},
		DarkBlobs: [3]ui.Color{
			ui.RGBA(249, 115, 22, 0.13), ui.RGBA(236, 72, 153, 0.10), ui.RGBA(234, 179, 8, 0.08),
		},
	},
	{
		ID: "violet", Label: "紫夜",
		LightFrom: ui.Hex("#EFEAF9"), LightTo: ui.Hex("#F0ECF6"),
		DarkFrom: ui.Hex("#0B0716"), DarkTo: ui.Hex("#100B1D"),
		LightBlobs: [3]ui.Color{
			ui.RGBA(139, 92, 246, 0.11), ui.RGBA(99, 102, 241, 0.08), ui.RGBA(217, 70, 239, 0.06),
		},
		DarkBlobs: [3]ui.Color{
			ui.RGBA(139, 92, 246, 0.15), ui.RGBA(99, 102, 241, 0.11), ui.RGBA(217, 70, 239, 0.08),
		},
	},
	{
		ID: "forest", Label: "森野",
		LightFrom: ui.Hex("#E7F2EC"), LightTo: ui.Hex("#ECF3EE"),
		DarkFrom: ui.Hex("#07120D"), DarkTo: ui.Hex("#0A1510"),
		LightBlobs: [3]ui.Color{
			ui.RGBA(16, 185, 129, 0.10), ui.RGBA(20, 184, 166, 0.08), ui.RGBA(132, 204, 22, 0.06),
		},
		DarkBlobs: [3]ui.Color{
			ui.RGBA(16, 185, 129, 0.13), ui.RGBA(20, 184, 166, 0.10), ui.RGBA(132, 204, 22, 0.07),
		},
	},
	{
		ID: "graphite", Label: "石墨",
		LightFrom: ui.Hex("#ECEEF1"), LightTo: ui.Hex("#F2F3F5"),
		DarkFrom: ui.Hex("#0A0C10"), DarkTo: ui.Hex("#0E1116"),
		LightBlobs: [3]ui.Color{
			ui.RGBA(100, 116, 139, 0.10), ui.RGBA(71, 85, 105, 0.08), ui.RGBA(148, 163, 184, 0.06),
		},
		DarkBlobs: [3]ui.Color{
			ui.RGBA(100, 116, 139, 0.16), ui.RGBA(71, 85, 105, 0.12), ui.RGBA(148, 163, 184, 0.08),
		},
	},
}

// BackdropPresets 返回全部内置预设；调用方只读，不得修改返回的切片。
//
// 返回：按展示顺序排列的预设。
func BackdropPresets() []Preset { return backdropPresets }

// BackdropPresetByID 按 ID 查找内置预设。
//
// 参数：
//   - id：预设 ID。
//
// 返回：匹配的预设；找不到时返回零值且 ok 为 false。
func BackdropPresetByID(id string) (Preset, bool) {
	for _, p := range backdropPresets {
		if p.ID == id {
			return p, true
		}
	}
	return Preset{}, false
}

// ParseHexColor 安全解析 #rgb 或 #rrggbb 颜色。
//
// 参数：
//   - s：颜色文本，允许前后空白与可选的 # 前缀。
//
// 返回：解析出的颜色；格式非法时 ok 为 false（不会 panic）。
func ParseHexColor(s string) (ui.Color, bool) {
	h := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(h) != 3 && len(h) != 6 {
		return ui.Color{}, false
	}
	digit := func(b byte) (uint8, bool) {
		switch {
		case b >= '0' && b <= '9':
			return b - '0', true
		case b >= 'a' && b <= 'f':
			return b - 'a' + 10, true
		case b >= 'A' && b <= 'F':
			return b - 'A' + 10, true
		default:
			return 0, false
		}
	}
	if len(h) == 3 {
		var rgb [3]uint8
		for i := range rgb {
			d, ok := digit(h[i])
			if !ok {
				return ui.Color{}, false
			}
			rgb[i] = d * 17
		}
		return ui.RGB(rgb[0], rgb[1], rgb[2]), true
	}
	var rgb [3]uint8
	for i := range rgb {
		hi, ok := digit(h[i*2])
		if !ok {
			return ui.Color{}, false
		}
		lo, ok := digit(h[i*2+1])
		if !ok {
			return ui.Color{}, false
		}
		rgb[i] = hi<<4 | lo
	}
	return ui.RGB(rgb[0], rgb[1], rgb[2]), true
}

// FormatHex 把颜色格式化成 #RRGGBB，忽略透明度（透明度由背景设置单独控制）。
//
// 参数：
//   - c：颜色。
//
// 返回：形如 #0A74E8 的文本。
func FormatHex(c ui.Color) string {
	const digits = "0123456789ABCDEF"
	out := []byte{'#', 0, 0, 0, 0, 0, 0}
	values := [3]uint8{c.R, c.G, c.B}
	for i, v := range values {
		out[1+i*2] = digits[v>>4]
		out[2+i*2] = digits[v&0x0F]
	}
	return string(out)
}

// ContentSurfaceAlpha 返回指定不透明度的内容面板底色。
// alpha < 0 时沿用主题默认值；0 表示完全透明；否则只替换透明度，保留原有 RGB，避免偏色。
//
// 参数：
//   - t：当前主题；
//   - alpha：目标不透明度（0~1），负数表示未设置。
//
// 返回：内容面板底色。
func ContentSurfaceAlpha(t *ui.Theme, alpha float32) ui.Color {
	if alpha < 0 {
		return ContentSurface(t)
	}
	base := ContentSurface(t)
	return ui.RGBA(base.R, base.G, base.B, alpha)
}
