// 文件：internal/ui/pages/onboard/assets.go
// 功能：引导插图的加载：assets 包在编译期嵌入 PNG，init 时解码为 Bitmap 供 ui.Image 渲染。
// 作者：Portal
// 日期：2026-11-15

package onboard

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/assets"
)

// 引导插图：每一步对应一张。
var (
	welcomeBmp  *ui.Bitmap
	projectsBmp *ui.Bitmap
	serversBmp  *ui.Bitmap
	accountsBmp *ui.Bitmap
	finishBmp   *ui.Bitmap
)

func init() {
	welcomeBmp = decodeImg("onboard_welcome")
	projectsBmp = decodeImg("onboard_projects")
	serversBmp = decodeImg("onboard_servers")
	accountsBmp = decodeImg("onboard_accounts")
	finishBmp = decodeImg("onboard_finish")
}

// decodeImg 按前缀匹配嵌入的 PNG 文件并解码为 Bitmap。
//
// 参数：
//   - prefix：文件名前缀（不含时间戳后缀与扩展名）。
//
// 返回：解码后的位图。资源随二进制一起编译进来，缺失或解码失败属于开发期错误，
// 因此直接 panic（越早暴露越好）。
func decodeImg(prefix string) *ui.Bitmap {
	entries, err := assets.Onboard.ReadDir("onboard")
	if err != nil {
		panic("ui/pages/onboard: 读取引导插图目录失败：" + err.Error())
	}
	for _, e := range entries {
		if len(e.Name()) > len(prefix) && e.Name()[:len(prefix)+1] == prefix+"_" {
			data, err := assets.Onboard.ReadFile("onboard/" + e.Name())
			if err != nil {
				continue
			}
			bmp, err := ui.DecodeBitmap(data)
			if err != nil {
				continue
			}
			return bmp
		}
	}
	panic("ui/pages/onboard: 缺少引导插图 " + prefix + "_*.png")
}
