// 文件：serverroute.go
// 功能：全局服务器模块的路由路径与侧栏高亮判定。
// 作者：Portal
// 日期：2026-11-15

package shell

// serverNewRoute 是「新建服务器」的路由路径（与 /s/{id} 共用处理分支）。
const serverNewRoute = "/s/new"

// serverRoute 返回全局服务器页的路由路径（两个页签共用同一路由）。
//
// 参数：
//   - id：服务器 ID。
//
// 返回：服务器页的路由路径。
func serverRoute(id string) string { return "/s/" + id }

// serverPageSelected 报告 path 是否落在某台服务器页，供侧栏高亮。
//
// 参数：
//   - path：当前路由路径；
//   - id：服务器 ID。
//
// 返回：命中时为 true。
func serverPageSelected(path, id string) bool {
	return path == serverRoute(id)
}
