// 文件：update.go
// 功能：应用版本的读取；关于页的版本行与「检查更新」入口在 ui/pages/settings。
// 作者：Portal
// 日期：2026-11-05

package shell

import (
	"github.com/egoist/mygo"
)

// appVersion 返回 mygo 打包注入的应用版本（与 Info.plist、mygo.json 的 version 一致）；
// 本地开发未注入时回落为 "dev"。
//
// 返回：版本号文本；未注入时为 "dev"。
func appVersion() string {
	v := mygo.App.Version()
	if v == "" {
		return "dev"
	}
	return v
}
