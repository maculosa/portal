// 文件：internal/ui/design/background.go
// 功能：窗口背景的视觉资源与纯计算：内置预设表、十六进制颜色解析、
//       内容面板不透明度的底色计算。
// 作者：Portal
// 日期：2026-11-16

package design

import (
	"math"
	"strings"

	"github.com/egoist/mygo/ui"
)

// 背景模式与图片填充方式的取值；与 domain.Background 的存储值一致。
const (
	BackdropAurora       = ""             // 内置极光（默认）
	BackdropPreset       = "preset"       // 内置预设
	BackdropSolid        = "solid"        // 纯色
	BackdropGradient     = "gradient"     // 双色渐变
	BackdropImage        = "image"        // 本地图片
	BackdropGlass        = "glass"        // 不绘制背景，露出窗口的系统玻璃材质
	BackdropPaper        = "paper"        // 仿纸纹理
	BackdropFrosted      = "frosted"      // 窗口内磨砂玻璃
	BackdropBrutal       = "brutal"       // 新粗野主义
	BackdropIllustration = "illustration" // 矢量场景插画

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

// gradientPresets 独立于旧极光预设；选中时把具体端点色写入背景配置。
var gradientPresets = []Preset{
	{
		ID: "gradient-seasalt", Label: "海盐",
		LightFrom: ui.Hex("#C5EBEF"), LightTo: ui.Hex("#E6E9FC"),
		DarkFrom: ui.Hex("#123E49"), DarkTo: ui.Hex("#262C55"),
	},
	{
		ID: "gradient-sunset", Label: "落日",
		LightFrom: ui.Hex("#FFD39B"), LightTo: ui.Hex("#F5A7B8"),
		DarkFrom: ui.Hex("#713C28"), DarkTo: ui.Hex("#552846"),
	},
	{
		ID: "gradient-violet", Label: "紫霞",
		LightFrom: ui.Hex("#D7C2F5"), LightTo: ui.Hex("#F1D2EC"),
		DarkFrom: ui.Hex("#392758"), DarkTo: ui.Hex("#622F5B"),
	},
	{
		ID: "gradient-lime", Label: "青柠",
		LightFrom: ui.Hex("#E0EFA6"), LightTo: ui.Hex("#ADE7CA"),
		DarkFrom: ui.Hex("#3F4B20"), DarkTo: ui.Hex("#174E42"),
	},
}

// illustrationPresets 的三组 Blobs 色在插画中用作远景、近景及日月的实色。
// ID 同时决定矢量场景，不能随显示名改变。
var illustrationPresets = []Preset{
	{
		ID: "illustration-mountains", Label: "山峦",
		LightFrom: ui.Hex("#E5EFF5"), LightTo: ui.Hex("#C8DFDD"),
		DarkFrom: ui.Hex("#101E32"), DarkTo: ui.Hex("#25394C"),
		LightBlobs: [3]ui.Color{ui.Hex("#91B3B9"), ui.Hex("#436E76"), ui.Hex("#FFF0C4")},
		DarkBlobs:  [3]ui.Color{ui.Hex("#364F69"), ui.Hex("#182D40"), ui.Hex("#CEE0EC")},
	},
	{
		ID: "illustration-coast", Label: "海岸",
		LightFrom: ui.Hex("#CBEAF4"), LightTo: ui.Hex("#F6E4CD"),
		DarkFrom: ui.Hex("#10283C"), DarkTo: ui.Hex("#2E4055"),
		LightBlobs: [3]ui.Color{ui.Hex("#6DB8CA"), ui.Hex("#287F99"), ui.Hex("#FFF3D2")},
		DarkBlobs:  [3]ui.Color{ui.Hex("#2E617D"), ui.Hex("#153C55"), ui.Hex("#C8DDE7")},
	},
	{
		ID: "illustration-dunes", Label: "沙丘",
		LightFrom: ui.Hex("#F6D9B6"), LightTo: ui.Hex("#FAECD9"),
		DarkFrom: ui.Hex("#302439"), DarkTo: ui.Hex("#583B48"),
		LightBlobs: [3]ui.Color{ui.Hex("#DCA675"), ui.Hex("#AB714F"), ui.Hex("#FFF2CE")},
		DarkBlobs:  [3]ui.Color{ui.Hex("#886056"), ui.Hex("#503B40"), ui.Hex("#E8CDB8")},
	},
	{
		ID: "illustration-night-sky", Label: "夜空",
		LightFrom: ui.Hex("#617CA9"), LightTo: ui.Hex("#B1A3CC"),
		DarkFrom: ui.Hex("#080F26"), DarkTo: ui.Hex("#252B50"),
		LightBlobs: [3]ui.Color{ui.Hex("#777EA9"), ui.Hex("#394F79"), ui.Hex("#FFF4D9")},
		DarkBlobs:  [3]ui.Color{ui.Hex("#32385F"), ui.Hex("#121F3B"), ui.Hex("#F4EBD2")},
	},
}

// GradientPresets 返回恰好四套渐变预设，按设置页展示顺序排列。
func GradientPresets() []Preset { return append([]Preset(nil), gradientPresets...) }

// GradientPresetByID 查找渐变预设；不匹配旧极光或插画预设。
func GradientPresetByID(id string) (Preset, bool) { return findPreset(gradientPresets, id) }

// IllustrationPresets 返回恰好四套矢量插画预设。
func IllustrationPresets() []Preset { return append([]Preset(nil), illustrationPresets...) }

// IllustrationPresetByID 查找插画预设；未知 ID 返回零值、false。
func IllustrationPresetByID(id string) (Preset, bool) { return findPreset(illustrationPresets, id) }

func findPreset(presets []Preset, id string) (Preset, bool) {
	for _, p := range presets {
		if p.ID == id {
			return p, true
		}
	}
	return Preset{}, false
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

// NamedColor 是带中文名称的预设颜色。
type NamedColor struct {
	Name  string   // 中文名称
	Color ui.Color // 颜色值
}

// NamedColors 返回背景编辑用的中文命名色板。
//
// 返回：按暖到冷排列的预设颜色。
func NamedColors() []NamedColor {
	return []NamedColor{
		{"象牙白", ui.Hex("#F2EDE4")},
		{"暖沙色", ui.Hex("#D9C3A5")},
		{"晨曦金", ui.Hex("#E3B341")},
		{"晚霞橙", ui.Hex("#E8833A")},
		{"玫瑰粉", ui.Hex("#D96B8C")},
		{"薰衣草紫", ui.Hex("#8B7FD4")},
		{"星空蓝", ui.Hex("#22304A")},
		{"雾霾蓝", ui.Hex("#6B8AAE")},
		{"深海蓝", ui.Hex("#1F3A5F")},
		{"松石绿", ui.Hex("#3FA796")},
		{"森林绿", ui.Hex("#2F6B4F")},
		{"石墨灰", ui.Hex("#4A4F57")},
	}
}

// RGBToHSV 把颜色转换为色相（0~360）、饱和度与明度（0~1），忽略透明度。
//
// 参数：
//   - c：颜色。
//
// 返回：h、s、v。
func RGBToHSV(c ui.Color) (h, s, v float32) {
	r, g, b := float32(c.R)/255, float32(c.G)/255, float32(c.B)/255
	hi, lo := max(r, max(g, b)), min(r, min(g, b))
	d := hi - lo
	if d == 0 {
		return 0, 0, hi
	}
	switch hi {
	case r:
		h = 60 * float32(math.Mod(float64((g-b)/d), 6))
	case g:
		h = 60 * ((b-r)/d + 2)
	default:
		h = 60 * ((r-g)/d + 4)
	}
	if h < 0 {
		h += 360
	}
	if hi > 0 {
		s = d / hi
	}
	return h, s, hi
}

// HSVColor 把色相（0~360）、饱和度与明度（0~1）转换为不透明颜色。
//
// 参数：
//   - h、s、v：色相、饱和度、明度。
//
// 返回：不透明颜色。
func HSVColor(h, s, v float32) ui.Color {
	h = float32(math.Mod(float64(h), 360))
	if h < 0 {
		h += 360
	}
	s = min(max(s, 0), 1)
	v = min(max(v, 0), 1)
	c := v * s
	x := c * (1 - abs32(math.Mod(float64(h/60), 2)-1))
	var r, g, b float32
	switch {
	case h < 60:
		r, g = c, x
	case h < 120:
		r, g = x, c
	case h < 180:
		g, b = c, x
	case h < 240:
		g, b = x, c
	case h < 300:
		r, b = x, c
	default:
		r, b = c, x
	}
	m := v - c
	to8 := func(f float32) uint8 { return uint8(math.Round(float64(min(max(f+m, 0), 1)) * 255)) }
	return ui.RGB(to8(r), to8(g), to8(b))
}

// abs32 返回 float64 的绝对值并转回 float32，供 HSV 计算使用。
func abs32(v float64) float32 {
	if v < 0 {
		return float32(-v)
	}
	return float32(v)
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
