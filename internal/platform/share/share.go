// 文件：share.go
// 功能：内置的本机/局域网限时分享 HTTP 服务：监听 127.0.0.1（或指定地址），
//
//	对外提供 /s/<token> 页面。过期、撤销、次数等业务校验由调用方注入的 Resolver 完成，
//	本包只负责 HTTP 路由、页面渲染与生命周期管理。
//
// 作者：Portal
// 日期：2026-12-31
package share

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// sharePathPrefix 是分享页面的路径前缀。
	sharePathPrefix = "/s/"
	// maxTokenLen 是 token 允许的最大长度（base64url 32 字节为 43 字符）。
	maxTokenLen = 128
	// shutdownTimeout 是关闭服务时等待在途请求结束的上限。
	shutdownTimeout = 2 * time.Second
	// defaultBindHost 是默认只监听本机回环地址。
	defaultBindHost = "127.0.0.1"
)

// 解析错误：由 Resolver 返回，服务据此选择 HTTP 状态码。
var (
	// ErrNotFound 表示 token 不存在（HTTP 404）。
	ErrNotFound = errors.New("platform: 分享链接不存在")
	// ErrGone 表示链接已过期、已撤销或访问次数用尽（HTTP 410）。
	ErrGone = errors.New("platform: 分享链接已失效")
)

// Target 是分享链接解析成功后可公开展示的内容。
type Target struct {
	Title     string    // 书签标题
	Summary   string    // 书签摘要（可空）
	Category  string    // 分类名（可空）
	URL       string    // 跳转的原始链接（必须为 http/https）
	ExpiresAt time.Time // 过期时间；零值表示永久有效
	Visits    int       // 已访问次数
	MaxVisits int       // 最大访问次数；0 表示不限
}

// Resolver 把分享 token 解析为展示内容；无效、过期、撤销或超次时返回 ErrNotFound / ErrGone。
type Resolver interface {
	Resolve(token string, now time.Time) (Target, error)
}

// Server 是分享 HTTP 服务。零值不可用，用 New 构造；可并发调用 Start / Stop / URLs。
type Server struct {
	resolver Resolver

	mu  sync.Mutex
	ln  net.Listener
	srv *http.Server
}

// New 构造分享服务。
//
// 参数：
//   - resolver：token 解析回调（由 service 层注入，封装过期与次数校验）。
//
// 返回：尚未启动的 *Server。
func New(resolver Resolver) *Server {
	return &Server{resolver: resolver}
}

// Start 启动 HTTP 服务。
//
// 参数：
//   - host：监听地址，空串时用 127.0.0.1；
//   - port：端口，0 表示由系统分配空闲端口。
//
// 返回：实际监听地址（如 127.0.0.1:52341）与错误；已启动时重复调用返回 nil 与当前地址。
func (s *Server) Start(host string, port int) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ln != nil {
		return s.ln.Addr().String(), nil
	}
	if host == "" {
		host = defaultBindHost
	}
	if port < 0 || port > 65535 {
		return "", fmt.Errorf("platform: 无效的分享端口 %d", port)
	}
	if s.resolver == nil {
		return "", errors.New("platform: 分享服务缺少解析器")
	}
	ln, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return "", fmt.Errorf("platform: 启动分享服务失败: %w", err)
	}
	s.ln = ln
	s.srv = &http.Server{
		Handler:           s.handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func(srv *http.Server, l net.Listener) {
		_ = srv.Serve(l)
	}(s.srv, ln)
	return ln.Addr().String(), nil
}

// Stop 停止 HTTP 服务并释放监听端口；未启动时为空操作。
func (s *Server) Stop() {
	s.mu.Lock()
	srv, ln := s.srv, s.ln
	s.srv, s.ln = nil, nil
	s.mu.Unlock()
	if ln == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if srv != nil {
		_ = srv.Shutdown(ctx)
	}
	_ = ln.Close()
}

// Running 报告服务是否已启动。
func (s *Server) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ln != nil
}

// Addr 返回实际监听地址；未启动时返回空串。
func (s *Server) Addr() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ln == nil {
		return ""
	}
	return s.ln.Addr().String()
}

// Port 返回实际监听端口；未启动时返回 0。
func (s *Server) Port() int {
	addr := s.Addr()
	if addr == "" {
		return 0
	}
	_, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		return 0
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		return 0
	}
	return port
}

// URLs 返回某个 token 的可访问链接列表：本机地址在前，局域网地址在后。
//
// 参数：
//   - token：分享 token。
//
// 返回：完整链接列表；服务未启动或 token 为空时返回 nil。
func (s *Server) URLs(token string) []string {
	s.mu.Lock()
	ln := s.ln
	s.mu.Unlock()
	if ln == nil || token == "" {
		return nil
	}
	addr, ok := ln.Addr().(*net.TCPAddr)
	if !ok {
		return nil
	}
	port := addr.Port
	suffix := sharePathPrefix + url.PathEscape(token)
	urls := []string{"http://" + net.JoinHostPort(defaultBindHost, strconv.Itoa(port)) + suffix}
	for _, ip := range lanIPv4() {
		urls = append(urls, "http://"+net.JoinHostPort(ip, strconv.Itoa(port))+suffix)
	}
	return urls
}

// handler 返回 HTTP 路由：仅处理 GET /s/<token>，其余 404。
func (s *Server) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc(sharePathPrefix, s.handleShare)
	return mux
}

// handleShare 处理单次分享访问。
func (s *Server) handleShare(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	token := strings.TrimPrefix(r.URL.Path, sharePathPrefix)
	if token == "" || len(token) > maxTokenLen || strings.ContainsAny(token, "/\\ ") {
		writePage(w, r, http.StatusNotFound, "链接不存在", "这个分享链接无效或已被删除。", "", "")
		return
	}
	target, err := s.resolver.Resolve(token, time.Now())
	if err != nil {
		switch {
		case errors.Is(err, ErrGone):
			writePage(w, r, http.StatusGone, "分享已失效", "这个书签分享已过期、被提前失效或访问次数已用尽。", "", "")
		default:
			writePage(w, r, http.StatusNotFound, "链接不存在", "这个分享链接无效或已被删除。", "", "")
		}
		return
	}
	writePage(w, r, http.StatusOK, target.Title, target.Summary, target.URL, target.Category)
}

// writePage 输出单页 HTML：标题、摘要、跳转按钮与安全提示。
// 使用 html.EscapeString 转义所有用户内容，避免注入。
func writePage(w http.ResponseWriter, r *http.Request, status int, title, summary, link, category string) {
	var b strings.Builder
	b.WriteString("<!doctype html><html lang=\"zh-CN\"><head><meta charset=\"utf-8\">")
	b.WriteString("<meta name=\"viewport\" content=\"width=device-width,initial-scale=1\">")
	b.WriteString("<meta name=\"referrer\" content=\"no-referrer\">")
	b.WriteString("<title>" + html.EscapeString(title) + " · 书签分享</title>")
	b.WriteString("<style>")
	b.WriteString("body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;")
	b.WriteString("background:#0a0d10;color:#e8f0f5;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',")
	b.WriteString("'PingFang SC','Microsoft YaHei',sans-serif;padding:24px;box-sizing:border-box}")
	b.WriteString("main{width:100%;max-width:560px;background:#11161b;border:1px solid #1f272e;")
	b.WriteString("border-radius:18px;padding:36px;box-sizing:border-box}")
	b.WriteString(".cat{display:inline-block;padding:4px 12px;border-radius:999px;font-size:13px;")
	b.WriteString("color:#35d6a8;background:rgba(53,214,168,.12);border:1px solid rgba(53,214,168,.28);")
	b.WriteString("margin-bottom:18px}.host{color:#35d6a8;font-size:14px;margin:0 0 8px}")
	b.WriteString("h1{font-size:26px;line-height:1.3;margin:0 0 16px;word-break:break-word}")
	b.WriteString("p{color:#a3b1bc;font-size:15px;line-height:1.7;margin:0 0 24px;white-space:pre-wrap;")
	b.WriteString("word-break:break-word}.err h1{color:#e8f0f5}.err p{color:#6e7d89}")
	b.WriteString("a.btn{display:inline-block;background:#35d6a8;color:#04120d;text-decoration:none;")
	b.WriteString("font-weight:600;font-size:15px;padding:12px 22px;border-radius:10px}")
	b.WriteString("footer{margin-top:28px;color:#6e7d89;font-size:12px}")
	b.WriteString("</style></head><body>")
	if link == "" {
		b.WriteString("<main class=\"err\"><h1>" + html.EscapeString(title) + "</h1>")
		b.WriteString("<p>" + html.EscapeString(summary) + "</p></main></body></html>")
	} else {
		hostText := ""
		if u, err := url.Parse(link); err == nil {
			hostText = u.Host
		}
		b.WriteString("<main>")
		if category != "" {
			b.WriteString("<span class=\"cat\">" + html.EscapeString(category) + "</span>")
		}
		if hostText != "" {
			b.WriteString("<p class=\"host\">" + html.EscapeString(hostText) + "</p>")
		}
		b.WriteString("<h1>" + html.EscapeString(title) + "</h1>")
		if summary != "" {
			b.WriteString("<p>" + html.EscapeString(summary) + "</p>")
		}
		b.WriteString("<a class=\"btn\" href=\"" + html.EscapeString(link) + "\" rel=\"noopener noreferrer\" target=\"_blank\">前往查看 ↗</a>")
		b.WriteString("<footer>来自 Portal 书签的限时分享</footer></main></body></html>")
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'")
	w.WriteHeader(status)
	if r.Method == http.MethodHead {
		return
	}
	_, _ = io.WriteString(w, b.String())
}

// lanIPv4 返回本机局域网 IPv4 地址（跳过回环与未启用的接口）。
func lanIPv4() []string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var ips []string
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ipNet, ok := addr.(*net.IPNet)
			if !ok || ipNet.IP == nil {
				continue
			}
			ip4 := ipNet.IP.To4()
			if ip4 == nil || ip4.IsLoopback() || ip4.IsLinkLocalUnicast() {
				continue
			}
			ips = append(ips, ip4.String())
		}
	}
	return ips
}
