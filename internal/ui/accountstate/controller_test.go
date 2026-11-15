// 文件：controller_test.go
// 功能：账号控制器打开域名动作的单元测试：只把合法的账号 ID 交给宿主。
// 作者：Portal
// 日期：2026-11-15

package accountstate

import (
	"testing"

	"cc.banmao.portal/portal/internal/domain"
)

// fakeHost 只实现本组用例用到的方法；其余契约由内嵌的 nil 接口占位。
type fakeHost struct {
	Host
	accounts map[string]*domain.Account
	opened   []string
}

// AccountByID 返回预置账号。
func (f *fakeHost) AccountByID(id string) (*domain.Account, bool) {
	acc, ok := f.accounts[id]
	return acc, ok
}

// OpenAccountURL 记录宿主收到的打开请求。
func (f *fakeHost) OpenAccountURL(id string) { f.opened = append(f.opened, id) }

// TestControllerOpenURL 验证有域名的账号交给宿主打开，空域名与不存在的账号被忽略。
func TestControllerOpenURL(t *testing.T) {
	host := &fakeHost{accounts: map[string]*domain.Account{
		"ok":    {ID: "ok", Name: "前台", URL: "admin.example.com"},
		"empty": {ID: "empty", Name: "宝塔"},
	}}
	ctl := NewController(host)

	ctl.OpenURL("ok")
	ctl.OpenURL("empty")
	ctl.OpenURL("missing")

	if len(host.opened) != 1 || host.opened[0] != "ok" {
		t.Errorf("应只打开有域名的账号 ok，实际为 %q", host.opened)
	}
}
