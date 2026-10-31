package shell

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestIconAssets 验证静态图标资源：代码引用的图标都已装载且尺寸为 24×24，
// 且 icons/ 目录里的每个 <名>.svg 都有代码引用（不留没人用的死资源）。
func TestIconAssets(t *testing.T) {
	referenced := map[string]*ui.SVG{
		"folder": folderIcon, "server": serverIcon, "person": personIcon, "gear": gearIcon,
		"prefs": prefsIcon, "owners": ownersIcon, "backup": backupIcon, "about": aboutIcon,
		"keyboard": keyboardIcon, "reset": resetIcon, "lock": lockIcon,
	}
	for name, ic := range referenced {
		if ic == nil {
			t.Errorf("图标 %s 未装载", name)
			continue
		}
		if w, h := ic.Size(); w != 24 || h != 24 {
			t.Errorf("图标 %s 的尺寸应为 24×24，得到 %v×%v", name, w, h)
		}
	}
	entries, err := fs.ReadDir(iconFS, "icons")
	if err != nil {
		t.Fatalf("读取图标目录：%v", err)
	}
	if len(entries) != len(referenced) {
		t.Errorf("icons/ 里有 %d 个资源，代码只引用 %d 个", len(entries), len(referenced))
	}
	for _, e := range entries {
		if name := strings.TrimSuffix(e.Name(), ".svg"); referenced[name] == nil {
			t.Errorf("图标资源 %s 没有代码引用", e.Name())
		}
	}
}
