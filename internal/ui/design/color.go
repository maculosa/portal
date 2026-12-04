package design

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// CSS number 不接受 Go 特有的十六进制浮点数、下划线、NaN/Inf 或尾随小数点。
var colorNumberPattern = regexp.MustCompile(`^[+-]?(?:[0-9]*\.[0-9]+|[0-9]+)(?:e[+-]?[0-9]+)?$`)

func ParseColor(s string) (ui.Color, bool) {
	if c, ok := ParseHexColor(s); ok {
		return c, true
	}
	s = strings.ToLower(strings.TrimSpace(s))
	if (!strings.HasPrefix(s, "rgb(") && !strings.HasPrefix(s, "hsl(")) || !strings.HasSuffix(s, ")") {
		return ui.Color{}, false
	}
	body := s[4 : len(s)-1]
	comma := strings.Contains(body, ",")
	var parts []string
	if comma {
		parts = strings.Split(body, ",")
		for i := range parts {
			parts[i] = strings.Trim(parts[i], " \t\r\n\f")
		}
	} else {
		parts = strings.FieldsFunc(body, func(r rune) bool {
			return r == ' ' || r == '\t' || r == '\r' || r == '\n' || r == '\f'
		})
	}
	if len(parts) != 3 {
		return ui.Color{}, false
	}
	if s[:3] == "rgb" {
		var rgb [3]uint8
		percent := strings.HasSuffix(parts[0], "%")
		for i, part := range parts {
			isPercent := strings.HasSuffix(part, "%")
			if comma && isPercent != percent {
				return ui.Color{}, false
			}
			limit := 255.0
			if isPercent {
				part = strings.TrimSuffix(part, "%")
				limit = 100
			}
			v, ok := parseColorNumber(part)
			if !ok || v < 0 || v > limit {
				return ui.Color{}, false
			}
			if isPercent {
				v = v / 100 * 255
			}
			rgb[i] = uint8(math.Round(v))
		}
		return ui.RGB(rgb[0], rgb[1], rgb[2]), true
	}

	h, ok := parseColorHue(parts[0])
	if !ok {
		return ui.Color{}, false
	}
	var sl [2]float64
	for i, part := range parts[1:] {
		if !strings.HasSuffix(part, "%") {
			return ui.Color{}, false
		}
		v, ok := parseColorNumber(strings.TrimSuffix(part, "%"))
		if !ok || v < 0 || v > 100 {
			return ui.Color{}, false
		}
		sl[i] = v / 100
	}
	// HSL -> HSV，复用已有的有界转换；此时所有运算均为有限值。
	chroma := 2 * sl[0] * math.Min(sl[1], 1-sl[1])
	v := sl[1] + chroma/2
	saturation := 0.0
	if v > 0 {
		saturation = chroma / v
	}
	return HSVColor(float32(h), float32(saturation), float32(v)), true
}

func parseColorNumber(s string) (float64, bool) {
	if !colorNumberPattern.MatchString(s) {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	return v, err == nil && !math.IsNaN(v) && !math.IsInf(v, 0)
}

func parseColorHue(s string) (float64, bool) {
	period := 360.0
	switch {
	case strings.HasSuffix(s, "deg"):
		s = strings.TrimSuffix(s, "deg")
	case strings.HasSuffix(s, "turn"):
		s = strings.TrimSuffix(s, "turn")
		period = 1
	case strings.HasSuffix(s, "rad"):
		s = strings.TrimSuffix(s, "rad")
		period = 2 * math.Pi
	}
	h, ok := parseColorNumber(s)
	if !ok {
		return 0, false
	}
	// 先按原单位取模再缩放，避免巨大但有限的 turn/rad 在换算时溢出。
	h = math.Mod(h, period) / period * 360
	if h < 0 {
		h += 360
	}
	return h, true
}

// FormatRGB 返回形如 rgb(10, 116, 232) 的文本，忽略透明度。
func FormatRGB(c ui.Color) string {
	return fmt.Sprintf("rgb(%d, %d, %d)", c.R, c.G, c.B)
}

// 保留三位小数，使颜色往返转换的 RGB 通道误差不超过 1。
func FormatHSL(c ui.Color) string {
	h, _, _ := RGBToHSV(c)
	r, g, b := float64(c.R)/255, float64(c.G)/255, float64(c.B)/255
	hi, lo := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
	l := (hi + lo) / 2
	s := 0.0
	if hi != lo {
		s = (hi - lo) / (1 - math.Abs(2*l-1))
	}
	return fmt.Sprintf("hsl(%s, %s%%, %s%%)", formatColorNumber(float64(h)), formatColorNumber(s*100), formatColorNumber(l*100))
}

func formatColorNumber(v float64) string {
	return strings.TrimRight(strings.TrimRight(strconv.FormatFloat(v, 'f', 3, 64), "0"), ".")
}
