package platform

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path"
	"strconv"
	"strings"
	"testing"
)

// request 是一次假 WebDAV 服务收到的请求。
// path 是解码后的路径（Go 的服务端会把 %20 之类还原），raw 是原始的请求目标，
// 用来断言客户端确实做了逐段转义。
type request struct {
	method      string
	path        string
	raw         string
	user        string // Basic Auth 的用户名；空表示没带
	pass        string
	depth       string
	contentType string
	body        []byte
}

// fakeWebDAV 是最小可用的 WebDAV 服务：内存里的目录与文件 + 收到的请求记录。
type fakeWebDAV struct {
	dirs     map[string]bool
	files    map[string][]byte
	modified map[string]string // 路径 → Last-Modified（缺省用固定值）
	requests []request
	user     string // 期望的账号；两个都为空时不校验
	pass     string
	failWith int // 非零时所有请求都返回这个状态码（用于模拟服务端错误）
}

// newFakeWebDAV 返回带默认目录结构的假服务。
func newFakeWebDAV() *fakeWebDAV {
	return &fakeWebDAV{dirs: map[string]bool{}, files: map[string][]byte{}, modified: map[string]string{}}
}

// defaultModified 是假服务返回的固定修改时间。
const defaultModified = "Wed, 14 Oct 2026 10:00:00 GMT"

// ServeHTTP 按动词分派：MKCOL / PUT / GET / DELETE / PROPFIND。
func (f *fakeWebDAV) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	user, pass, _ := r.BasicAuth()
	f.requests = append(f.requests, request{
		method: r.Method, path: r.URL.Path, raw: r.RequestURI, user: user, pass: pass,
		depth: r.Header.Get("Depth"), contentType: r.Header.Get("Content-Type"), body: body,
	})

	if f.failWith != 0 {
		w.WriteHeader(f.failWith)
		_, _ = w.Write([]byte("something broke"))
		return
	}
	if f.user != "" && (user != f.user || pass != f.pass) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	p := r.URL.Path
	switch r.Method {
	case "MKCOL":
		if f.dirs[p] {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		f.dirs[p] = true
		w.WriteHeader(http.StatusCreated)
	case http.MethodPut:
		f.files[p] = body
		w.WriteHeader(http.StatusCreated)
	case http.MethodGet:
		data, ok := f.files[p]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write(data)
	case http.MethodDelete:
		if _, ok := f.files[p]; !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		delete(f.files, p)
		w.WriteHeader(http.StatusNoContent)
	case "PROPFIND":
		if !f.dirs[strings.TrimSuffix(p, "/")] {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		f.writePropfind(w, strings.TrimSuffix(p, "/"))
	default:
		w.WriteHeader(http.StatusBadRequest)
	}
}

// writePropfind 返回 dir 下的多状态响应：目录自身一项 + 每个直接子文件一项。
func (f *fakeWebDAV) writePropfind(w http.ResponseWriter, dir string) {
	type entry struct {
		href     string
		size     int64
		modified string
	}
	entries := []entry{{href: dir + "/"}} // 目录自身（没有长度与时间）
	for p, data := range f.files {
		if path.Dir(p) != dir {
			continue
		}
		mod := f.modified[p]
		if mod == "" {
			mod = defaultModified
		}
		entries = append(entries, entry{href: p, size: int64(len(data)), modified: mod})
	}

	var b bytes.Buffer
	b.WriteString(xml.Header)
	b.WriteString(`<D:multistatus xmlns:D="DAV:">`)
	for _, e := range entries {
		b.WriteString("<D:response><D:href>")
		_ = xml.EscapeText(&b, []byte(e.href))
		b.WriteString("</D:href><D:propstat><D:status>HTTP/1.1 200 OK</D:status><D:prop>")
		if e.size > 0 {
			b.WriteString("<D:getcontentlength>" + strconv.FormatInt(e.size, 10) + "</D:getcontentlength>")
			b.WriteString("<D:getlastmodified>" + e.modified + "</D:getlastmodified>")
		}
		b.WriteString("</D:prop></D:propstat></D:response>")
	}
	b.WriteString("</D:multistatus>")
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.WriteHeader(http.StatusMultiStatus)
	_, _ = w.Write(b.Bytes())
}

// nutstoreFor 启动假服务并返回指向它的客户端、假服务与凭据。
func nutstoreFor(t *testing.T) (NutstoreBackend, *fakeWebDAV, NutstoreAuth) {
	t.Helper()
	fake := newFakeWebDAV()
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	auth := NutstoreAuth{Account: "me@example.com", Password: "app-pwd"}
	return newNutstoreAt(srv.URL + "/dav/"), fake, auth
}

// requestsOf 返回假服务收到的指定动词的请求。
func requestsOf(f *fakeWebDAV, method string) []request {
	var out []request
	for _, r := range f.requests {
		if r.method == method {
			out = append(out, r)
		}
	}
	return out
}

// TestNutstoreUploadCreatesDirs 验证上传：逐级建目录（已存在时容忍 405）、
// PUT 到正确路径、带 Basic Auth、内容原样。
func TestNutstoreUploadCreatesDirs(t *testing.T) {
	c, fake, auth := nutstoreFor(t)

	if err := c.Upload(auth, "Portal/backups", "portal-backup-2026-10-14.json", []byte(`{"a":1}`)); err != nil {
		t.Fatalf("Upload: %v", err)
	}
	mkcol := requestsOf(fake, "MKCOL")
	if len(mkcol) != 2 || mkcol[0].path != "/dav/Portal" || mkcol[1].path != "/dav/Portal/backups" {
		t.Fatalf("应逐级建目录：%+v", mkcol)
	}
	if fake.dirs["/dav/Portal"] != true || fake.dirs["/dav/Portal/backups"] != true {
		t.Errorf("目录应已建好：%v", fake.dirs)
	}
	puts := requestsOf(fake, "PUT")
	if len(puts) != 1 || puts[0].path != "/dav/Portal/backups/portal-backup-2026-10-14.json" {
		t.Fatalf("PUT 路径不符：%+v", puts)
	}
	if puts[0].user != auth.Account || puts[0].pass != auth.Password {
		t.Errorf("应带 Basic Auth：%+v", puts[0])
	}
	if string(puts[0].body) != `{"a":1}` {
		t.Errorf("上传内容不符：%q", puts[0].body)
	}

	// 再传一次：目录已存在（405）应被容忍，同名覆盖。
	if err := c.Upload(auth, "Portal/backups", "portal-backup-2026-10-14.json", []byte(`{"a":2}`)); err != nil {
		t.Fatalf("重复 Upload 应成功：%v", err)
	}
	if got := string(fake.files["/dav/Portal/backups/portal-backup-2026-10-14.json"]); got != `{"a":2}` {
		t.Errorf("同名应覆盖：%q", got)
	}
}

// TestNutstoreUploadContentTypes 验证按扩展名设置 Content-Type：
// 元数据是 JSON，密码库是二进制。
func TestNutstoreUploadContentTypes(t *testing.T) {
	c, fake, auth := nutstoreFor(t)

	if err := c.Upload(auth, "Portal", "portal-backup-2026-10-14.json", []byte("{}")); err != nil {
		t.Fatalf("Upload JSON: %v", err)
	}
	if err := c.Upload(auth, "Portal", "portal-vault-2026-10-14.portalvault", []byte{0x50, 0x52}); err != nil {
		t.Fatalf("Upload vault: %v", err)
	}
	puts := requestsOf(fake, http.MethodPut)
	if len(puts) != 2 {
		t.Fatalf("应有两次 PUT：%+v", puts)
	}
	if got := puts[0].contentType; got != "application/json; charset=utf-8" {
		t.Errorf("JSON 的 Content-Type 应为 application/json，得到 %q", got)
	}
	if got := puts[1].contentType; got != "application/octet-stream" {
		t.Errorf("密码库的 Content-Type 应为 application/octet-stream，得到 %q", got)
	}
}

// TestNutstoreListParses 验证列目录：解析 XML 前缀形式、跳过目录与非备份文件、
// 保留 .json 与 .portalvault、带长度与时间、按时间倒序（时间相同时按名称倒序）。
func TestNutstoreListParses(t *testing.T) {
	c, fake, auth := nutstoreFor(t)
	fake.dirs["/dav/Portal"] = true
	fake.files["/dav/Portal/portal-backup-2026-10-12.json"] = []byte("{}")
	fake.files["/dav/Portal/portal-backup-2026-10-14.json"] = []byte(`{"x":1}`)
	fake.files["/dav/Portal/portal-vault-2026-10-14.portalvault"] = make([]byte, 80)
	fake.files["/dav/Portal/notes.txt"] = []byte("hi")
	fake.files["/dav/Other/x.json"] = []byte("{}")
	fake.modified["/dav/Portal/portal-backup-2026-10-12.json"] = "Mon, 12 Oct 2026 08:00:00 GMT"
	fake.modified["/dav/Portal/portal-backup-2026-10-14.json"] = "Wed, 14 Oct 2026 09:30:00 GMT"
	fake.modified["/dav/Portal/portal-vault-2026-10-14.portalvault"] = "Wed, 14 Oct 2026 09:31:00 GMT"

	files, err := c.List(auth, "Portal")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	names := make([]string, 0, len(files))
	for _, f := range files {
		names = append(names, f.Name)
	}
	want := []string{
		"portal-vault-2026-10-14.portalvault",
		"portal-backup-2026-10-14.json",
		"portal-backup-2026-10-12.json",
	}
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Errorf("应按时间倒序列出备份与密码库：%v", names)
	}
	if files[0].Size != 80 {
		t.Errorf("应带文件长度：%+v", files[0])
	}
	if files[1].Size != int64(len(`{"x":1}`)) {
		t.Errorf("应带 JSON 长度：%+v", files[1])
	}
	if files[0].Modified.IsZero() {
		t.Errorf("应带修改时间：%+v", files[0])
	}
	if got := requestsOf(fake, "PROPFIND"); len(got) != 1 || got[0].depth != "1" {
		t.Errorf("应以 Depth:1 做一次 PROPFIND：%+v", got)
	}
}

// TestNutstoreListMissingDir 验证目录不存在时返回空列表而不报错。
func TestNutstoreListMissingDir(t *testing.T) {
	c, _, auth := nutstoreFor(t)

	files, err := c.List(auth, "Portal")
	if err != nil {
		t.Fatalf("目录不存在不应报错：%v", err)
	}
	if len(files) != 0 {
		t.Errorf("应返回空列表：%+v", files)
	}
}

// TestNutstoreDownloadAndDelete 验证下载与删除（含删除已不存在的文件）。
func TestNutstoreDownloadAndDelete(t *testing.T) {
	c, fake, auth := nutstoreFor(t)
	fake.dirs["/dav/Portal"] = true
	fake.files["/dav/Portal/portal-backup-2026-10-14.json"] = []byte(`{"ok":true}`)

	data, err := c.Download(auth, "Portal", "portal-backup-2026-10-14.json")
	if err != nil {
		t.Fatalf("Download: %v", err)
	}
	if string(data) != `{"ok":true}` {
		t.Errorf("下载内容不符：%q", data)
	}

	if err := c.Delete(auth, "Portal", "portal-backup-2026-10-14.json"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, ok := fake.files["/dav/Portal/portal-backup-2026-10-14.json"]; ok {
		t.Error("文件应已删除")
	}
	// 再删一次：404 按成功处理（幂等）。
	if err := c.Delete(auth, "Portal", "portal-backup-2026-10-14.json"); err != nil {
		t.Errorf("删除已不存在的文件应成功：%v", err)
	}
}

// TestNutstoreAuthError 验证账号或密码不对（401 / 403）命中 ErrNutstoreAuth。
func TestNutstoreAuthError(t *testing.T) {
	c, fake, _ := nutstoreFor(t)
	fake.user, fake.pass = "me@example.com", "app-pwd"
	wrong := NutstoreAuth{Account: "me@example.com", Password: "nope"}

	err := c.Upload(wrong, "Portal", "x.json", []byte("{}"))
	if !errors.Is(err, ErrNutstoreAuth) {
		t.Errorf("密码错应命中 ErrNutstoreAuth，得到 %v", err)
	}
	if err == nil || !strings.Contains(err.Error(), "401") {
		t.Errorf("错误里应带状态码：%v", err)
	}

	_, err = c.List(wrong, "Portal")
	if !errors.Is(err, ErrNutstoreAuth) {
		t.Errorf("列目录同样应命中 ErrNutstoreAuth，得到 %v", err)
	}
}

// TestNutstoreNotFoundError 验证文件不存在（404）命中 ErrNutstoreNotFound。
func TestNutstoreNotFoundError(t *testing.T) {
	c, _, auth := nutstoreFor(t)

	if _, err := c.Download(auth, "Portal", "missing.json"); !errors.Is(err, ErrNutstoreNotFound) {
		t.Errorf("下载不存在的文件应命中 ErrNutstoreNotFound，得到 %v", err)
	}
}

// TestNutstoreServerError 验证服务端错误保留状态码与响应片段。
func TestNutstoreServerError(t *testing.T) {
	c, fake, auth := nutstoreFor(t)
	fake.failWith = http.StatusInternalServerError

	err := c.Upload(auth, "Portal", "x.json", []byte("{}"))
	if err == nil || !strings.Contains(err.Error(), "500") || !strings.Contains(err.Error(), "something broke") {
		t.Errorf("应保留状态码与响应片段：%v", err)
	}
	if errors.Is(err, ErrNutstoreAuth) || errors.Is(err, ErrNutstoreNotFound) {
		t.Errorf("500 不应命中鉴权或不存在：%v", err)
	}
}

// TestNutstorePathEscaping 验证路径转义：目录与文件名里的特殊字符按段编码。
func TestNutstorePathEscaping(t *testing.T) {
	c, fake, auth := nutstoreFor(t)

	if err := c.Upload(auth, "Portal 备份", "备 份.json", []byte("{}")); err != nil {
		t.Fatalf("Upload: %v", err)
	}
	put := requestsOf(fake, "PUT")
	if len(put) != 1 {
		t.Fatalf("应有一次 PUT：%+v", put)
	}
	// 请求目标里是逐段转义后的形式（原始请求行）。
	if want := "/dav/Portal%20%E5%A4%87%E4%BB%BD/%E5%A4%87%20%E4%BB%BD.json"; put[0].raw != want {
		t.Errorf("路径应逐段转义：\n实际 %q\n期望 %q", put[0].raw, want)
	}
	// 服务端解码后写入的是原样名字。
	if _, ok := fake.files["/dav/Portal 备份/备 份.json"]; !ok {
		t.Errorf("文件应按原名写入：%v", fake.files)
	}
	// 目录同样逐级建起来（转义后到达）。
	if mk := requestsOf(fake, "MKCOL"); len(mk) != 1 || mk[0].raw != "/dav/Portal%20%E5%A4%87%E4%BB%BD" {
		t.Errorf("目录应转义后创建：%+v", mk)
	}
}

// TestHrefBase 验证多状态响应里 href 的解析：绝对 URL、转义、目录项。
func TestHrefBase(t *testing.T) {
	cases := map[string]string{
		"/dav/Portal/portal-backup-2026-10-14.json": "portal-backup-2026-10-14.json",
		"http://host/dav/Portal/x.json":             "x.json",
		"/dav/Portal/%E5%A4%87%20%E4%BB%BD.json":    "备 份.json",
		"/dav/Portal/":                              "Portal",
		"":                                          "",
	}
	for href, want := range cases {
		if got := hrefBase(href); got != want {
			t.Errorf("hrefBase(%q) = %q，期望 %q", href, got, want)
		}
	}
}
