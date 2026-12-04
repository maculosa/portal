// 文件：serverlib_view_test.go
// 功能：验证全局服务器库页头与右侧卡片：指标胶囊、连接健康、关联项目与备注。
// 作者：Portal
// 日期：2026-11-25

package shell

import (
	"testing"

	"cc.banmao.portal/portal/internal/domain"
	"github.com/egoist/mygo/ui"
)

// TestServerLibraryHeaderAndSideCards 验证服务器库页头徽标与右栏三张卡片。
func TestServerLibraryHeaderAndSideCards(t *testing.T) {
	app, s := testApp(t, config{})
	srv := s.AddServer(domain.Server{Name: "生产 web 1", Host: "43.139.10.21", User: "deploy"})
	app.router.Push(serverRoute(srv.ID))
	tt := ui.NewTester(app.View, 1200, 900)
	tt.Frame()

	for _, want := range []string{"服务器", "台在线", "SSH 会话复用", "连接健康", "关联项目", "备注", "运行中", "目录", "管理入口", "最近部署", "SSH 终端"} {
		if !tt.HasText(want) {
			t.Errorf("服务器库页缺少「%s」", want)
		}
	}
	if !tt.HasText("还没有项目引用这台服务器") {
		t.Errorf("未关联项目时应显示空提示")
	}
}
