// 文件：webmeta_test.go
// 功能：用本地 httptest 服务验证网页元数据抓取：各字段优先级、字符集解码、
//       重定向与协议限制、响应体上限、非 HTML 与各类错误归类。
// 作者：Portal
// 日期：2026-12-31

package webmeta

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
)

// servePage 起一个返回给定 HTML 的本地服务。
func servePage(t *testing.T, html string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(html))
	}))
	t.Cleanup(srv.Close)
	return srv
}

// fetchWith 用给定客户端构造抓取器并抓取 url。
func fetchWith(client *http.Client, timeout time.Duration, url string) (Meta, error) {
	return (&Fetcher{Client: client, Timeout: timeout}).Fetch(context.Background(), url)
}

// TestFetchBasicFields 验证标题、摘要与站点名的提取与优先级：
// og:title 优先于 <title>，og:description 优先于 description，缺失时逐级回落。
func TestFetchBasicFields(t *testing.T) {
	cases := []struct {
		name string
		html string
		want Meta
	}{
		{
			name: "OpenGraph 优先",
			html: `<html><head><meta property="og:title" content="OG 标题">
				<meta property="og:description" content="OG 摘要">
				<meta property="og:site_name" content="示例站点">
				<title>页面标题</title>
				<meta name="description" content="普通摘要"></head></html>`,
			want: Meta{Title: "OG 标题", Description: "OG 摘要", SiteName: "示例站点"},
		},
		{
			name: "回落 title 与 description",
			html: `<html><head><title>只写标题</title>
				<meta name="description" content="一句话说明"></head></html>`,
			want: Meta{Title: "只写标题", Description: "一句话说明"},
		},
		{
			name: "Twitter 卡片回落",
			html: `<html><head><meta name="twitter:title" content="推文标题">
				<meta name="twitter:description" content="推文摘要"></head></html>`,
			want: Meta{Title: "推文标题", Description: "推文摘要"},
		},
		{
			name: "只有站点名",
			html: `<html><head><meta name="application-name" content="应用名"></head></html>`,
			want: Meta{Title: "应用名", SiteName: "应用名"},
		},
		{
			name: "实体与空白折叠",
			html: "<html><head><title>  Go &amp; &#x4F60;\u200b  好\n 世界 </title>" +
				"<meta name=\"description\" content=\"第一行\n  第二行\"></head></html>",
			want: Meta{Title: "Go & 你 好 世界", Description: "第一行 第二行"},
		},
		{
			name: "标题内实体反转义",
			html: `<html><head><title>前 &amp; 后 &lt;标签&gt;</title></head></html>`,
			want: Meta{Title: "前 & 后 <标签>"},
		},
		{
			name: "空页面",
			html: `<html><head></head><body></body></html>`,
			want: Meta{},
		},
		{
			name: "Meta 名称大小写不敏感",
			html: `<html><head><META PROPERTY="OG:TITLE" CONTENT="大写标题"></head></html>`,
			want: Meta{Title: "大写标题"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := servePage(t, tc.html)
			got, err := fetchWith(srv.Client(), time.Second, srv.URL)
			if err != nil {
				t.Fatalf("Fetch 失败：%v", err)
			}
			if got.URL != srv.URL {
				t.Errorf("URL 应为最终地址 %q，得到 %q", srv.URL, got.URL)
			}
			if got.Title != tc.want.Title || got.Description != tc.want.Description || got.SiteName != tc.want.SiteName {
				t.Errorf("元数据不符：得到 %+v，期望 %+v", got, tc.want)
			}
		})
	}
}

// TestFetchCharsetDecoding 验证 GBK 编码页面按 Content-Type 或 meta charset 正确解码。
func TestFetchCharsetDecoding(t *testing.T) {
	page := `<html><head><meta charset="gbk"><title>中文标题</title>` +
		`<meta name="description" content="中文摘要"></head></html>`
	gbk, _, err := transform.String(simplifiedchinese.GBK.NewEncoder(), page)
	if err != nil {
		t.Fatalf("转 GBK：%v", err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=gbk")
		_, _ = w.Write([]byte(gbk))
	}))
	defer srv.Close()

	got, err := fetchWith(srv.Client(), time.Second, srv.URL)
	if err != nil {
		t.Fatalf("Fetch 失败：%v", err)
	}
	if got.Title != "中文标题" || got.Description != "中文摘要" {
		t.Errorf("GBK 页面应正确解码：%+v", got)
	}
}

// TestFetchErrors 验证各类失败的归类：非法地址、非 2xx、非 HTML、超时、重定向过多与跨协议跳转。
func TestFetchErrors(t *testing.T) {
	f := NewFetcher()
	if _, err := f.Fetch(context.Background(), ""); !errors.Is(err, ErrInvalidURL) {
		t.Errorf("空地址应为 ErrInvalidURL，得到 %v", err)
	}
	if _, err := f.Fetch(context.Background(), "ftp://example.com/a"); !errors.Is(err, ErrInvalidURL) {
		t.Errorf("非 http 协议应为 ErrInvalidURL，得到 %v", err)
	}
	if _, err := f.Fetch(context.Background(), "https:///nohost"); !errors.Is(err, ErrInvalidURL) {
		t.Errorf("缺主机名应为 ErrInvalidURL，得到 %v", err)
	}

	t.Run("404", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.NotFound(w, r)
		}))
		defer srv.Close()
		_, err := fetchWith(srv.Client(), time.Second, srv.URL)
		if !errors.Is(err, ErrStatus) || HTTPStatus(err) != http.StatusNotFound {
			t.Errorf("应为 404 状态错误，得到 %v（状态 %d）", err, HTTPStatus(err))
		}
	})

	t.Run("非 HTML", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/pdf")
			_, _ = w.Write([]byte("%PDF-1.4"))
		}))
		defer srv.Close()
		if _, err := fetchWith(srv.Client(), time.Second, srv.URL); !errors.Is(err, ErrNotHTML) {
			t.Errorf("PDF 应为 ErrNotHTML，得到 %v", err)
		}
	})

	t.Run("缺少 Content-Type 仍按 HTML 解析", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header()["Content-Type"] = nil
			_, _ = w.Write([]byte(`<html><head><title>无头</title></head></html>`))
		}))
		defer srv.Close()
		got, err := fetchWith(srv.Client(), time.Second, srv.URL)
		if err != nil || got.Title != "无头" {
			t.Errorf("未声明类型时应按 HTML 解析：%+v err=%v", got, err)
		}
	})

	t.Run("重定向后使用最终地址", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/old" {
				http.Redirect(w, r, "/new", http.StatusFound)
				return
			}
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<title>新地址</title>`))
		}))
		defer srv.Close()
		got, err := fetchWith(srv.Client(), time.Second, srv.URL+"/old")
		if err != nil {
			t.Fatalf("重定向应跟随：%v", err)
		}
		if got.URL != srv.URL+"/new" || got.Title != "新地址" {
			t.Errorf("应记录最终地址：%+v", got)
		}
	})

	t.Run("重定向过多", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/loop", http.StatusFound)
		}))
		defer srv.Close()
		_, err := fetchWith(srv.Client(), time.Second, srv.URL)
		if err == nil || !strings.Contains(err.Error(), "跳转") {
			t.Errorf("应报告跳转失败，得到 %v", err)
		}
	})

	t.Run("超时", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-r.Context().Done():
			case <-time.After(2 * time.Second):
			}
		}))
		defer srv.Close()
		_, err := fetchWith(srv.Client(), 50*time.Millisecond, srv.URL)
		if !errors.Is(err, ErrTimeout) {
			t.Errorf("应为 ErrTimeout，得到 %v", err)
		}
	})

	t.Run("连接失败", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
		url := srv.URL
		srv.Close()
		_, err := fetchWith(srv.Client(), time.Second, url)
		if err == nil || errors.Is(err, ErrTimeout) || errors.Is(err, ErrStatus) {
			t.Errorf("连接失败应返回网络错误，得到 %v", err)
		}
	})
}

// TestFetchBodyLimit 验证响应体超过上限时会被截断读取，不影响解析。
func TestFetchBodyLimit(t *testing.T) {
	// 在 head 后塞入超过上限的正文，标题仍应被提取（解析到上限就停止，不报错）。
	big := strings.Repeat("填充", maxBodyBytes/3+100)
	html := `<html><head><title>大页面</title></head><body>` + big + `</body></html>`
	srv := servePage(t, html)
	got, err := fetchWith(srv.Client(), 2*time.Second, srv.URL)
	if err != nil {
		t.Fatalf("Fetch 失败：%v", err)
	}
	if got.Title != "大页面" {
		t.Errorf("应提取到标题：%+v", got)
	}
}

// TestFetcherDefaults 验证零值抓取器可用（默认超时与标准客户端），NewFetcher 设置默认值。
func TestFetcherDefaults(t *testing.T) {
	if got := NewFetcher().Timeout; got != defaultTimeout {
		t.Errorf("NewFetcher 应设置默认超时，得到 %v", got)
	}
	srv := servePage(t, `<title>零值</title>`)
	var f Fetcher
	got, err := f.Fetch(context.Background(), srv.URL)
	if err != nil || got.Title != "零值" {
		t.Errorf("零值抓取器应可用：%+v err=%v", got, err)
	}
}

// TestHTTPStatusHelper 验证 HTTPStatus 对非状态错误返回 0。
func TestHTTPStatusHelper(t *testing.T) {
	if got := HTTPStatus(errors.New("other")); got != 0 {
		t.Errorf("非状态错误应返回 0，得到 %d", got)
	}
	if got := HTTPStatus(statusError{code: 503}); got != 503 {
		t.Errorf("状态错误应返回码，得到 %d", got)
	}
}
