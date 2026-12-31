// 文件：internal/ui/pages/settings/bookmark_llm_text_test.go
// 功能：验证「大模型」与「书签与分享」两小节的纯文案函数：
//       llmKeyHint 的四种状态与 bookmarkShareStatusText 的三段输出。
// 作者：Portal
// 日期：2026-12-31

package settings

import (
	"strings"
	"testing"
)

// TestLLMKeyHint 验证 API Key 状态提示按优先级取分支：
// 密码存储不可用 > 密码库锁定 > 已保存 > 未保存。
func TestLLMKeyHint(t *testing.T) {
	const store = "系统钥匙串"
	cases := []struct {
		name string
		s    LLMStatus
		want string
	}{
		{
			name: "密码存储不可用",
			s:    LLMStatus{SecretAvailable: false, VaultLocked: true, HasKey: true},
			want: "当前平台不支持" + store + "，无法保存 API Key；大模型调用会保持关闭。",
		},
		{
			name: "密码库锁定",
			s:    LLMStatus{SecretAvailable: true, VaultLocked: true, HasKey: true},
			want: "密码库已锁定：解锁后才能读取或更换 API Key。",
		},
		{
			name: "已保存",
			s:    LLMStatus{SecretAvailable: true, HasKey: true},
			want: "已保存 API Key（密文存于" + store + "，界面上不再显示）。",
		},
		{
			name: "未保存",
			s:    LLMStatus{SecretAvailable: true},
			want: "尚未保存 API Key；不填也能用离线推荐。",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := llmKeyHint(tc.s, store); got != tc.want {
				t.Fatalf("llmKeyHint(%+v) = %q，期望 %q", tc.s, got, tc.want)
			}
		})
	}
}

// TestBookmarkShareStatusText 验证分享服务状态文案的三种运行态与链接计数。
func TestBookmarkShareStatusText(t *testing.T) {
	cases := []struct {
		name string
		b    BookmarkStatus
		want string
	}{
		{
			name: "运行中带地址且无链接",
			b:    BookmarkStatus{ShareRunning: true, ShareAddr: "127.0.0.1:18080", ShareLinks: 0},
			want: "分享服务正在运行（127.0.0.1:18080） · 当前有效分享链接 0 条",
		},
		{
			name: "运行中但地址为空",
			b:    BookmarkStatus{ShareRunning: true, ShareLinks: 3},
			want: "分享服务正在运行 · 当前有效分享链接 3 条",
		},
		{
			name: "未启动",
			b:    BookmarkStatus{ShareRunning: false, ShareAddr: "127.0.0.1:18080", ShareLinks: 2},
			want: "分享服务未启动（生成分享链接时自动启动） · 当前有效分享链接 2 条",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := bookmarkShareStatusText(tc.b)
			if got != tc.want {
				t.Fatalf("bookmarkShareStatusText(%+v) = %q，期望 %q", tc.b, got, tc.want)
			}
		})
	}

	// 三段文案都应含「分享服务」与「当前有效分享链接」，避免拼接漏段。
	for _, b := range []BookmarkStatus{
		{ShareRunning: true, ShareAddr: "127.0.0.1:18080", ShareLinks: 1},
		{},
	} {
		got := bookmarkShareStatusText(b)
		if !strings.Contains(got, "分享服务") || !strings.Contains(got, "当前有效分享链接") {
			t.Fatalf("状态文案缺少固定片段：%q", got)
		}
	}
}
