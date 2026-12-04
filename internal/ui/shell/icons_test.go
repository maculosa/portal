package shell

import (
	"io/fs"
	"strings"
	"testing"

	"cc.banmao.portal/portal/assets"
)

// brandIcons 是彩色品牌资源，不套用功能图标的 24×24 规范。
var brandIcons = map[string]bool{"portal": true}

// TestIconAssets 验证静态图标资源：代码引用的功能图标都已装载且尺寸为 24×24，
// 且 icons/ 目录里的每个 <名>.svg 都有代码引用（不留没人用的死资源）。
// 品牌 Logo 允许使用大尺寸画布，显示时由调用方指定缩放。
func TestIconAssets(t *testing.T) {
	for name, ic := range allIcons {
		if ic == nil {
			t.Errorf("图标 %s 未装载", name)
			continue
		}
		if !brandIcons[name] {
			if w, h := ic.Size(); w != 24 || h != 24 {
				t.Errorf("图标 %s 的尺寸应为 24×24，得到 %v×%v", name, w, h)
			}
		}
	}
	entries, err := fs.ReadDir(assets.Icons, "icons")
	if err != nil {
		t.Fatalf("读取图标目录：%v", err)
	}
	if len(entries) != len(allIcons) {
		t.Errorf("icons/ 里有 %d 个资源，代码只引用 %d 个", len(entries), len(allIcons))
	}
	for _, e := range entries {
		if name := strings.TrimSuffix(e.Name(), ".svg"); allIcons[name] == nil {
			t.Errorf("图标资源 %s 没有代码引用", e.Name())
		}
	}
}
