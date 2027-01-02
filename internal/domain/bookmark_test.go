// 文件：internal/domain/bookmark_test.go
// 功能：书签纯规则测试：URL 归一化与判重键、书签归一化、分享有效期判断、大模型配置。
// 作者：Portal
// 日期：2026-12-31

package domain

import (
	"errors"
	"testing"
	"time"
)

// TestNormalizeBookmarkURL 验证地址归一化：补协议、小写 host、拒绝非法协议与空值。
func TestNormalizeBookmarkURL(t *testing.T) {
	cases := []struct {
		name    string
		in      string
		want    string
		wantErr error
	}{
		{name: "补 https", in: "example.com/a", want: "https://example.com/a"},
		{name: "保留 http", in: "http://Example.com/Path", want: "http://example.com/Path"},
		{name: "协议相对", in: "//example.com/x", want: "https://example.com/x"},
		{name: "空", in: "  ", wantErr: ErrBookmarkURLEmpty},
		{name: "非法协议", in: "javascript:alert(1)", wantErr: ErrBookmarkURLScheme},
		{name: "file 协议", in: "file:///etc/passwd", wantErr: ErrBookmarkURLScheme},
		{name: "缺少主机", in: "https://", wantErr: ErrBookmarkURLScheme},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := NormalizeBookmarkURL(tc.in)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("NormalizeBookmarkURL(%q) err=%v，期望 %v", tc.in, err, tc.wantErr)
			}
			if tc.wantErr == nil && got != tc.want {
				t.Errorf("NormalizeBookmarkURL(%q)=%q，期望 %q", tc.in, got, tc.want)
			}
		})
	}
}

// TestBookmarkKey 验证判重键忽略协议大小写、fragment 与末尾斜杠。
func TestBookmarkKey(t *testing.T) {
	a := BookmarkKey("HTTPS://Example.com/path/#top")
	b := BookmarkKey("https://example.com/path")
	if a != b {
		t.Errorf("判重键应一致：%q vs %q", a, b)
	}
}

// TestNormalizeBookmark 验证书签归一化：标题回落域名、文本截断、时间补齐。
func TestNormalizeBookmark(t *testing.T) {
	now := time.Date(2026, 12, 31, 9, 0, 0, 0, time.UTC)
	b := Bookmark{URL: " Example.com ", Title: "  ", Summary: " 一句话 ", Category: " 工具 "}
	NormalizeBookmark(&b, now)
	if b.URL != "https://example.com" || b.Title != "example.com" {
		t.Errorf("URL/标题归一化异常：%+v", b)
	}
	if b.Summary != "一句话" || b.Category != "工具" {
		t.Errorf("文本裁剪异常：%+v", b)
	}
	if !b.CreatedAt.Equal(now) {
		t.Errorf("CreatedAt 应补齐为 now：%v", b.CreatedAt)
	}
	long := make([]rune, MaxBookmarkTitle+10)
	for i := range long {
		long[i] = '字'
	}
	b2 := Bookmark{URL: "https://a.com", Title: string(long)}
	NormalizeBookmark(&b2, now)
	if got := len([]rune(b2.Title)); got != MaxBookmarkTitle {
		t.Errorf("标题应截断到 %d，得到 %d", MaxBookmarkTitle, got)
	}
}

// TestBookmarkDisplay 验证显示标题与域名回落。
func TestBookmarkDisplay(t *testing.T) {
	if got := (Bookmark{Title: "文档", URL: "https://x.com/a"}).DisplayTitle(); got != "文档" {
		t.Errorf("应优先显示标题：%q", got)
	}
	if got := (Bookmark{URL: "https://docs.x.com/a"}).DisplayTitle(); got != "docs.x.com" {
		t.Errorf("无标题应回落到域名：%q", got)
	}
	if got := (Bookmark{}).DisplayTitle(); got != "未命名书签" {
		t.Errorf("空书签应兜底：%q", got)
	}
	if got := (Bookmark{URL: "https://docs.x.com:8443/a"}).DisplayHost(); got != "docs.x.com" {
		t.Errorf("主机名应去掉端口：%q", got)
	}
}

// TestBookmarkSecretRoundTrip 验证敏感字段的取出、写回与清空。
func TestBookmarkSecretRoundTrip(t *testing.T) {
	b := Bookmark{ID: "b1", URL: "https://a.com", Title: "A", Summary: "摘要", Category: "工作", Hidden: true}
	sec := b.Sensitive()
	b.ClearSecret()
	if b.URL != "" || b.Title != "" || b.Summary != "" || b.Category != "" {
		t.Errorf("清空后敏感字段应全空：%+v", b)
	}
	if !b.Hidden || b.ID != "b1" {
		t.Errorf("清空不应影响元数据：%+v", b)
	}
	b.ApplySecret(sec)
	if b.URL != "https://a.com" || b.Title != "A" || b.Summary != "摘要" || b.Category != "工作" {
		t.Errorf("写回应还原敏感字段：%+v", b)
	}
}

// TestBookmarkShareActive 验证分享的撤销、过期与次数判断。
func TestBookmarkShareActive(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	active := BookmarkShare{Token: "t", ExpiresAt: now.Add(time.Hour), MaxVisits: 2}
	if !active.Active(now) {
		t.Error("未过期未超次数应有效")
	}
	if (BookmarkShare{Revoked: true}).Active(now) {
		t.Error("已撤销应无效")
	}
	if (BookmarkShare{ExpiresAt: now}).Active(now) {
		t.Error("到期时刻应视为过期")
	}
	if (BookmarkShare{MaxVisits: 1, Visits: 1}).Exhausted() == false {
		t.Error("次数达上限应耗尽")
	}
	if (BookmarkShare{}).Active(now) == false {
		t.Error("永久且不限次数应有效")
	}
}

// TestLLMSettings 验证大模型配置的归一化与「配置齐全」判断。
func TestLLMSettings(t *testing.T) {
	s := LLMSettings{
		Enabled: true, Provider: " deepseek ", Endpoint: " https://api.example.com/v1/ ", Model: " m ",
	}
	n := s.Normalize()
	if n.Provider != "deepseek" || n.Endpoint != "https://api.example.com/v1" || n.Model != "m" {
		t.Errorf("归一化异常：%+v", n)
	}
	if !n.Configured() {
		t.Error("三项齐备应视为已配置")
	}
	if (LLMSettings{Enabled: true, Endpoint: "https://x", Model: ""}).Configured() {
		t.Error("缺模型不应视为已配置")
	}
	if (LLMSettings{Enabled: false, Endpoint: "https://x", Model: "m"}).Configured() {
		t.Error("未启用不应视为已配置")
	}
	// 厂商标记不参与「配置齐全」判断：自定义与预设只看启用、地址与模型名。
	if !(LLMSettings{Enabled: true, Provider: LLMProviderCustom, Endpoint: "https://x", Model: "m"}).Configured() {
		t.Error("自定义厂商填齐地址与模型名也应视为已配置")
	}
	if (LLMSettings{Enabled: true, Provider: "deepseek", Endpoint: "https://x", Model: ""}).Configured() {
		t.Error("只有厂商标记但缺模型不应视为已配置")
	}
}

// TestBookmarkSettingsDefaults 验证书签配置的默认有效期与次数上限。
func TestBookmarkSettingsDefaults(t *testing.T) {
	var s BookmarkSettings
	if got := s.EffectiveShareTTL(); got != DefaultShareTTLMinutes {
		t.Errorf("默认有效期应为 %d，得到 %d", DefaultShareTTLMinutes, got)
	}
	if got := s.EffectiveShareMaxVisits(); got != 0 {
		t.Errorf("默认不限次数，得到 %d", got)
	}
	if got := (BookmarkSettings{ShareMaxVisits: -3}).EffectiveShareMaxVisits(); got != 0 {
		t.Errorf("负数应按不限处理，得到 %d", got)
	}
	if got := FormatShareExpiry(BookmarkShare{}); got != "永久有效" {
		t.Errorf("永久分享文案异常：%q", got)
	}
	// 展示方式：默认与未知值都回落卡片视图，列显示原样生效。
	if got := s.EffectiveLayout(); got != BookmarkLayoutCards {
		t.Errorf("默认展示方式应为卡片视图，得到 %q", got)
	}
	if got := (BookmarkSettings{Layout: "nonsense"}).EffectiveLayout(); got != BookmarkLayoutCards {
		t.Errorf("未知展示方式应回落卡片视图，得到 %q", got)
	}
	if got := (BookmarkSettings{Layout: BookmarkLayoutList}).EffectiveLayout(); got != BookmarkLayoutList {
		t.Errorf("列显示应原样生效，得到 %q", got)
	}
}

// TestDefaultBookmarkCategories 验证默认分类返回新切片。
func TestDefaultBookmarkCategories(t *testing.T) {
	a := DefaultBookmarkCategories()
	a[0] = "改过"
	if b := DefaultBookmarkCategories(); b[0] == "改过" {
		t.Error("默认分类应每次返回新切片")
	}
	if NormalizeCategoryName("  工作  ") != "工作" {
		t.Error("分类名应去空白")
	}
}
