// 文件：badges_test.go
// 功能：服务器库页纯展示函数的单元测试：连接串摘要与归属下拉值转换。
// 作者：Portal
// 日期：2026-11-15

package servers

import (
	"testing"

	"cc.banmao.portal/portal/internal/ui/serverstate"
)

// TestServerConnString 验证连接串摘要按用户与端口是否存在拼接，非法端口忽略。
func TestServerConnString(t *testing.T) {
	cases := []struct {
		name string
		d    serverstate.Draft
		want string
	}{
		{"空主机", serverstate.Draft{}, ""},
		{"仅主机", serverstate.Draft{Host: " 10.0.0.1 "}, "10.0.0.1"},
		{"带用户", serverstate.Draft{Host: "10.0.0.1", User: "deploy"}, "deploy@10.0.0.1"},
		{"带端口", serverstate.Draft{Host: "10.0.0.1", Port: "22"}, "10.0.0.1:22"},
		{"完整", serverstate.Draft{Host: "10.0.0.1", User: "deploy", Port: "2222"}, "deploy@10.0.0.1:2222"},
		{"非法端口忽略", serverstate.Draft{Host: "10.0.0.1", Port: "abc"}, "10.0.0.1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := serverConnString(&tc.d); got != tc.want {
				t.Errorf("连接串应为 %q，得到 %q", tc.want, got)
			}
		})
	}
}

// TestOwnerChoice 验证归属值与下拉显示值互转，空值使用占位文本。
func TestOwnerChoice(t *testing.T) {
	if got := ownerChoiceLabel(""); got != ownerUnsetLabel {
		t.Errorf("空归属应显示占位，得到 %q", got)
	}
	if got := ownerChoiceLabel("公司 A"); got != "公司 A" {
		t.Errorf("非空归属应原样显示，得到 %q", got)
	}
	if got := ownerChoiceValue(ownerUnsetLabel); got != "" {
		t.Errorf("占位应还原为空串，得到 %q", got)
	}
	if got := ownerChoiceValue("公司 A"); got != "公司 A" {
		t.Errorf("非占位应原样返回，得到 %q", got)
	}
}
