// 文件：webmeta.go
// 功能：抓取网页 HTML 并提取标题、摘要与站点名，供书签新建 / 编辑时自动填充。
//
//	只接受 http/https 链接，限制重定向次数、响应体大小与请求超时；
//	按 Content-Type 与页面 meta charset 自动解码（兼容 GBK 等中文站点），
//	优先使用 Open Graph / Twitter 卡片信息，其次 <title> 与 description。
//
// 作者：Portal
// 日期：2026-12-31

package webmeta

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
)

const (
	// defaultTimeout 是单次抓取的默认超时：识别书签信息不值得让弹层等太久。
	defaultTimeout = 8 * time.Second
	// maxBodyBytes 是响应体最多读取的字节数（多数网页的 head 都在前几十 KB 内）。
	maxBodyBytes = 512 << 10
	// maxRedirects 是最多跟随的重定向次数。
	maxRedirects = 5
	// userAgent 是请求使用的 User-Agent：带浏览器标识，避免被简单规则拦截。
	userAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Safari/537.36 Portal/1.0"
	// acceptHeader 表示只关心网页正文。
	acceptHeader = "text/html,application/xhtml+xml;q=0.9,*/*;q=0.5"
	// acceptLanguage 优先请求中文页面。
	acceptLanguage = "zh-CN,zh;q=0.9,en;q=0.8"
)

// 抓取错误值；界面据此给出可读提示。
var (
	// ErrInvalidURL 表示地址不是合法的 http/https 链接，或重定向到了其它协议。
	ErrInvalidURL = errors.New("platform: webmeta 地址无效")
	// ErrTimeout 表示请求超过超时时间或被取消。
	ErrTimeout = errors.New("platform: webmeta 请求超时")
	// ErrStatus 表示服务返回非 2xx 状态码（可用 HTTPStatus 判断具体码）。
	ErrStatus = errors.New("platform: webmeta 返回错误状态")
	// ErrNotHTML 表示响应内容不是 HTML 页面（如 PDF、图片、JSON）。
	ErrNotHTML = errors.New("platform: webmeta 不是网页")
	// errTooManyRedirects 表示重定向次数超过上限。
	errTooManyRedirects = errors.New("platform: webmeta 重定向次数过多")
)

// Meta 是从网页里提取出的元数据；字段均为去空白后的纯文本，可能为空。
type Meta struct {
	URL         string // 跟随重定向后的最终地址
	Title       string // 网页标题：og:title → <title> → twitter:title → 站点名
	Description string // 网页摘要：og:description → description → twitter:description
	SiteName    string // 站点名：og:site_name / application-name
}

// Fetcher 是网页元数据抓取器。零值可用，使用默认超时与标准 HTTP 客户端。
type Fetcher struct {
	// Client 是发起请求的 HTTP 客户端；nil 时使用 http.DefaultClient。
	Client *http.Client
	// Timeout 是单次抓取超时；<=0 时使用 defaultTimeout。
	Timeout time.Duration
}

// NewFetcher 构造使用默认配置的抓取器。
//
// 返回：抓取器指针。
func NewFetcher() *Fetcher { return &Fetcher{Timeout: defaultTimeout} }

// Fetch 抓取 rawURL 指向的网页并提取标题、摘要与站点名。
//
// 参数：
//   - ctx：上下文（取消或超过 Fetcher.Timeout 时返回 ErrTimeout）；
//   - rawURL：书签地址，必须是 http/https。
//
// 返回：
//   - 提取到的元数据（字段可能为空，但请求成功即返回 nil 错误）；
//   - 地址非法返回 ErrInvalidURL；超时返回 ErrTimeout；非 2xx 返回 ErrStatus；
//     响应不是 HTML 返回 ErrNotHTML；网络错误返回包装后的错误。
func (f *Fetcher) Fetch(ctx context.Context, rawURL string) (Meta, error) {
	target, err := normalizeURL(rawURL)
	if err != nil {
		return Meta{}, err
	}
	timeout := f.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, target, nil)
	if err != nil {
		return Meta{}, ErrInvalidURL
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", acceptHeader)
	req.Header.Set("Accept-Language", acceptLanguage)

	resp, err := f.client().Do(req)
	if err != nil {
		return Meta{}, classifyRequestErr(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return Meta{}, statusError{code: resp.StatusCode}
	}
	ct := strings.TrimSpace(resp.Header.Get("Content-Type"))
	if ct != "" && !isHTMLContentType(ct) {
		return Meta{}, ErrNotHTML
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		if isTimeoutErr(err) || errors.Is(err, context.DeadlineExceeded) {
			return Meta{}, ErrTimeout
		}
		return Meta{}, fmt.Errorf("platform: 读取网页失败: %w", err)
	}
	finalURL := target
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}
	meta := parseHTML(body, ct)
	meta.URL = finalURL
	return meta, nil
}

// client 返回本次请求使用的 HTTP 客户端副本：强制限制重定向次数并拒绝非 http/https 跳转。
func (f *Fetcher) client() *http.Client {
	base := f.Client
	if base == nil {
		base = http.DefaultClient
	}
	c := *base
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= maxRedirects {
			return errTooManyRedirects
		}
		switch strings.ToLower(req.URL.Scheme) {
		case "http", "https":
			return nil
		default:
			return ErrInvalidURL
		}
	}
	return &c
}

// normalizeURL 校验并归一化抓取地址：只允许带主机名的 http/https 链接。
func normalizeURL(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", ErrInvalidURL
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", ErrInvalidURL
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", ErrInvalidURL
	}
	if u.Hostname() == "" {
		return "", ErrInvalidURL
	}
	u.Scheme = scheme
	return u.String(), nil
}

// classifyRequestErr 把 HTTP 客户端错误归类为 ErrInvalidURL / ErrTimeout 或包装错误。
func classifyRequestErr(err error) error {
	switch {
	case errors.Is(err, ErrInvalidURL):
		return ErrInvalidURL
	case errors.Is(err, errTooManyRedirects):
		return fmt.Errorf("platform: 网页跳转失败: %w", err)
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled), isTimeoutErr(err):
		return ErrTimeout
	default:
		return fmt.Errorf("platform: 请求网页失败: %w", err)
	}
}

// isTimeoutErr 识别 net 层超时错误（不直接依赖 net.Error 的具体类型）。
func isTimeoutErr(err error) bool {
	var te interface{ Timeout() bool }
	return errors.As(err, &te) && te.Timeout()
}

// isHTMLContentType 判断 Content-Type 是否是 HTML 页面。
func isHTMLContentType(ct string) bool {
	mt, _, err := mime.ParseMediaType(ct)
	if err != nil {
		mt = strings.SplitN(ct, ";", 2)[0]
	}
	mt = strings.ToLower(strings.TrimSpace(mt))
	return mt == "text/html" || mt == "application/xhtml+xml"
}

// statusError 表示非 2xx 响应。
type statusError struct {
	code int
}

// Error 返回可读错误说明。
func (e statusError) Error() string {
	return fmt.Sprintf("%s: %d", ErrStatus.Error(), e.code)
}

// Unwrap 让 errors.Is(err, ErrStatus) 成立。
func (e statusError) Unwrap() error { return ErrStatus }

// HTTPStatus 返回服务端状态码。
func (e statusError) HTTPStatus() int { return e.code }

// HTTPStatus 返回错误里携带的 HTTP 状态码；不是状态错误时返回 0。
//
// 参数：
//   - err：Fetch 返回的错误。
//
// 返回：状态码或 0。
func HTTPStatus(err error) int {
	var se interface{ HTTPStatus() int }
	if errors.As(err, &se) {
		return se.HTTPStatus()
	}
	return 0
}

// rawMeta 保存解析 HTML 过程中收集到的候选字段。
type rawMeta struct {
	pageTitle    string
	ogTitle      string
	metaTitle    string
	twitterTitle string
	siteName     string
	desc         string
	ogDesc       string
	twitterDesc  string
}

// parseHTML 解析 HTML 字节并提取标题、摘要与站点名。
//
// 参数：
//   - body：网页字节（最多 maxBodyBytes）；
//   - contentType：响应头里的 Content-Type，用于识别字符集。
//
// 返回：元数据（不含最终地址，由调用方填写）。
func parseHTML(body []byte, contentType string) Meta {
	reader, err := charset.NewReader(bytes.NewReader(body), contentType)
	if err != nil {
		// 空响应或字符集识别失败时按原始字节解析，仍可能读到 ASCII 标题。
		reader = bytes.NewReader(body)
	}
	z := html.NewTokenizer(reader)
	var raw rawMeta
	for {
		switch z.Next() {
		case html.ErrorToken:
			return raw.build()
		case html.StartTagToken, html.SelfClosingTagToken:
			tag, hasAttr := z.TagName()
			switch string(tag) {
			case "title":
				// <title> 是原始文本元素：标签后的文本节点会一直读到 </title>，
				// html 分词器已对其中的实体会做反转义。
				if z.Next() != html.TextToken {
					continue
				}
				if raw.pageTitle == "" {
					raw.pageTitle = string(z.Text())
				}
			case "meta":
				key, content := readMetaAttrs(z, hasAttr)
				raw.set(key, content)
			}
		}
	}
}

// readMetaAttrs 从 <meta> 标签的属性里读出键（name / property / itemprop）与 content。
func readMetaAttrs(z *html.Tokenizer, hasAttr bool) (key, content string) {
	for hasAttr {
		var k, v []byte
		k, v, hasAttr = z.TagAttr()
		switch strings.ToLower(string(k)) {
		case "name", "property", "itemprop":
			key = strings.ToLower(strings.TrimSpace(string(v)))
		case "content":
			content = string(v)
		}
	}
	return key, content
}

// set 把一条 meta 记录写进对应字段；同名字段只保留第一次出现的非空值。
func (r *rawMeta) set(key, content string) {
	v := cleanText(content)
	if v == "" {
		return
	}
	switch key {
	case "og:title":
		if r.ogTitle == "" {
			r.ogTitle = v
		}
	case "twitter:title":
		if r.twitterTitle == "" {
			r.twitterTitle = v
		}
	case "title":
		if r.metaTitle == "" {
			r.metaTitle = v
		}
	case "og:description":
		if r.ogDesc == "" {
			r.ogDesc = v
		}
	case "description":
		if r.desc == "" {
			r.desc = v
		}
	case "twitter:description":
		if r.twitterDesc == "" {
			r.twitterDesc = v
		}
	case "og:site_name", "application-name":
		if r.siteName == "" {
			r.siteName = v
		}
	}
}

// build 按优先级合并提取到的各字段并清理空白。
func (r rawMeta) build() Meta {
	return Meta{
		Title:       firstClean(r.ogTitle, r.pageTitle, r.metaTitle, r.twitterTitle, r.siteName),
		Description: firstClean(r.ogDesc, r.desc, r.twitterDesc),
		SiteName:    cleanText(r.siteName),
	}
}

// firstClean 返回第一个清理后非空的候选值。
func firstClean(values ...string) string {
	for _, v := range values {
		if cleaned := cleanText(v); cleaned != "" {
			return cleaned
		}
	}
	return ""
}

// cleanText 把元数据文本整理成单行：去掉零宽字符、折叠连续空白并去首尾空白。
func cleanText(s string) string {
	s = strings.ReplaceAll(s, "\u200b", "")
	return strings.Join(strings.Fields(s), " ")
}
