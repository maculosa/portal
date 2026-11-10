package webdav

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"
)

// NutstoreBaseURL 是坚果云 WebDAV 的服务地址。
// 账号用坚果云注册邮箱，密码用「账户信息 → 安全选项 → 第三方应用管理」生成的应用密码。
const NutstoreBaseURL = "https://dav.jianguoyun.com/dav/"

// webdavTimeout 是单次请求的超时：备份文件很小，30 秒足够，也避免网络异常时界面长时间卡住。
const webdavTimeout = 30 * time.Second

// maxErrorBody 是错误响应里最多读取的字节数（只用于给出可读提示）。
const maxErrorBody = 512

var (
	// ErrNutstoreAuth 表示坚果云拒绝了账号或应用密码（HTTP 401 / 403）。
	ErrNutstoreAuth = errors.New("platform: nutstore authentication failed")
	// ErrNutstoreNotFound 表示云端的目录或文件不存在（HTTP 404）。
	ErrNutstoreNotFound = errors.New("platform: nutstore path not found")
)

// NutstoreAuth 是坚果云 WebDAV 的凭据。
type NutstoreAuth struct {
	Account  string // 坚果云注册邮箱
	Password string // 「第三方应用密码」，不是登录密码
}

// RemoteFile 是云端目录里的一个文件。
type RemoteFile struct {
	Name     string    // 文件名（最后一段，已 URL 解码）
	Size     int64     // 字节数；拿不到时为 0
	Modified time.Time // 最后修改时间；拿不到时为零值
}

// NutstoreBackend 存取坚果云上的备份文件。
// 失败时返回的错误按语义分类：账号或密码不对命中 ErrNutstoreAuth，
// 路径不存在命中 ErrNutstoreNotFound，其余保留 HTTP 状态与响应片段。
type NutstoreBackend interface {
	// Upload 把 data 写入 dir/name；目录不存在时逐级创建，已存在则覆盖同名文件。
	Upload(auth NutstoreAuth, dir, name string, data []byte) error
	// List 返回 dir 下的文件（按修改时间倒序）；目录不存在时返回空列表、不报错。
	List(auth NutstoreAuth, dir string) ([]RemoteFile, error)
	// Download 读取 dir/name 的内容。
	Download(auth NutstoreAuth, dir, name string) ([]byte, error)
	// Delete 删除 dir/name；文件已不存在时返回 nil（幂等）。
	Delete(auth NutstoreAuth, dir, name string) error
}

// NewNutstore 返回指向坚果云 WebDAV 的实现。
func NewNutstore() NutstoreBackend { return newNutstoreAt(NutstoreBaseURL) }

// newNutstoreAt 用给定服务地址构造实现；测试指向本地的假 WebDAV 服务。
func newNutstoreAt(baseURL string) *nutstoreClient {
	if !strings.HasSuffix(baseURL, "/") {
		baseURL += "/"
	}
	return &nutstoreClient{base: baseURL, http: &http.Client{Timeout: webdavTimeout}}
}

// nutstoreClient 是 NutstoreBackend 的 WebDAV 实现。
type nutstoreClient struct {
	base string       // WebDAV 根地址，以 / 结尾
	http *http.Client // 带超时的客户端
}

// Upload 见 NutstoreBackend：先确保目录存在，再 PUT 写入。
func (c *nutstoreClient) Upload(auth NutstoreAuth, dir, name string, data []byte) error {
	if err := c.ensureDir(auth, dir); err != nil {
		return err
	}
	req, err := c.request(auth, http.MethodPut, c.fileURL(dir, name), bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", contentTypeFor(name))
	resp, err := c.do(req)
	if err != nil {
		return err
	}
	// 上传响应体为空，关闭失败不影响结果。
	_ = resp.Body.Close()
	return nil
}

// List 见 NutstoreBackend：PROPFIND Depth:1 列目录。
func (c *nutstoreClient) List(auth NutstoreAuth, dir string) ([]RemoteFile, error) {
	req, err := c.request(auth, "PROPFIND", c.dirURL(dir), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Depth", "1")
	resp, err := c.do(req)
	if err != nil {
		if errors.Is(err, ErrNutstoreNotFound) {
			return nil, nil // 目录还没建：云端还没有备份
		}
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("读取云端目录失败：%w", err)
	}
	return parsePropfind(body)
}

// Download 见 NutstoreBackend。
func (c *nutstoreClient) Download(auth NutstoreAuth, dir, name string) ([]byte, error) {
	req, err := c.request(auth, http.MethodGet, c.fileURL(dir, name), nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("读取云端文件失败：%w", err)
	}
	return data, nil
}

// Delete 见 NutstoreBackend：文件已不在时按成功处理。
func (c *nutstoreClient) Delete(auth NutstoreAuth, dir, name string) error {
	req, err := c.request(auth, http.MethodDelete, c.fileURL(dir, name), nil)
	if err != nil {
		return err
	}
	resp, err := c.do(req)
	if err != nil {
		if errors.Is(err, ErrNutstoreNotFound) {
			return nil
		}
		return err
	}
	// 删除响应体为空，关闭失败不影响结果。
	_ = resp.Body.Close()
	return nil
}

// ensureDir 逐级创建 dir（如 "Portal/backups"）；每一级已存在（405）视为成功。
func (c *nutstoreClient) ensureDir(auth NutstoreAuth, dir string) error {
	cur := ""
	for _, seg := range strings.Split(strings.Trim(dir, "/"), "/") {
		if seg == "" {
			continue
		}
		cur = path.Join(cur, seg)
		req, err := c.request(auth, "MKCOL", c.dirURL(cur), nil)
		if err != nil {
			return err
		}
		resp, err := c.do(req)
		if err == nil {
			_ = resp.Body.Close() // 建目录响应体为空
			continue
		}
		// 405 Method Not Allowed：这一级已经存在，继续下一级。
		var he *httpError
		if errors.As(err, &he) && he.Code == http.StatusMethodNotAllowed {
			continue
		}
		return err
	}
	return nil
}

// request 构造带 Basic Auth 的请求。
func (c *nutstoreClient) request(auth NutstoreAuth, method, url string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequest(method, url, body)
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth(auth.Account, auth.Password)
	return req, nil
}

// do 执行请求：只把「请求没能完成」（网络、超时）当错误返回，
// 非 2xx 的响应归一化为带状态码的 httpError，便于各动词分别处理（如 MKCOL 的 405）。
func (c *nutstoreClient) do(req *http.Request) (*http.Response, error) {
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return resp, nil
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
	return nil, &httpError{Code: resp.StatusCode, Body: strings.TrimSpace(string(body))}
}

// httpError 承载非 2xx 响应的状态码与响应片段，并按状态码参与 errors.Is：
// 401/403 命中 ErrNutstoreAuth，404 命中 ErrNutstoreNotFound。
type httpError struct {
	Code int    // HTTP 状态码
	Body string // 响应片段（最多 maxErrorBody 字节）
}

// Error 返回可读的错误描述。
func (e *httpError) Error() string {
	switch e.Code {
	case http.StatusUnauthorized, http.StatusForbidden:
		return fmt.Sprintf("%v（HTTP %d）", ErrNutstoreAuth, e.Code)
	case http.StatusNotFound:
		return fmt.Sprintf("%v（HTTP %d）", ErrNutstoreNotFound, e.Code)
	}
	msg := e.Body
	if msg == "" {
		msg = http.StatusText(e.Code)
	}
	return fmt.Sprintf("坚果云返回 HTTP %d：%s", e.Code, msg)
}

// Is 让状态错误按语义参与 errors.Is，同时保留原始状态码。
func (e *httpError) Is(target error) bool {
	switch target {
	case ErrNutstoreAuth:
		return e.Code == http.StatusUnauthorized || e.Code == http.StatusForbidden
	case ErrNutstoreNotFound:
		return e.Code == http.StatusNotFound
	}
	return false
}

// dirURL 返回目录的完整地址（逐段转义）。
func (c *nutstoreClient) dirURL(dir string) string { return c.base + escapePath(dir) }

// fileURL 返回目录下某个文件的完整地址（逐段转义，保留分隔斜杠）。
func (c *nutstoreClient) fileURL(dir, name string) string {
	return c.base + escapePath(strings.Trim(dir, "/")+"/"+name)
}

// escapePath 逐段 URL 转义路径，分隔斜杠原样保留。
func escapePath(p string) string {
	parts := strings.Split(strings.Trim(p, "/"), "/")
	for i, seg := range parts {
		parts[i] = url.PathEscape(seg)
	}
	return strings.Join(parts, "/")
}

// propfindDoc 是多状态响应里需要的部分：每个条目取 href 与属性。
type propfindDoc struct {
	Responses []struct {
		Href  string `xml:"href"`
		Props []struct {
			Status string `xml:"status"`
			Prop   struct {
				Length   string `xml:"getcontentlength"`
				Modified string `xml:"getlastmodified"`
			} `xml:"prop"`
		} `xml:"propstat"`
	} `xml:"response"`
}

// contentTypeFor 按扩展名返回上传用的 Content-Type：备份元数据是 JSON，
// 密码库与其它文件按二进制上传。
func contentTypeFor(name string) string {
	if strings.EqualFold(path.Ext(name), ".json") {
		return "application/json; charset=utf-8"
	}
	return "application/octet-stream"
}

// isBackupFileName 报告文件名是否是备份相关文件（元数据 .json 或密码库 .portalvault）。
func isBackupFileName(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasSuffix(lower, ".json") || strings.HasSuffix(lower, ".portalvault")
}

// parsePropfind 解析 PROPFIND 的响应体，只保留 .json 与 .portalvault 文件
// （跳过目录本身与其它文件），按修改时间倒序、时间相同时按名称倒序，
// 让最新的一份排在最前。
func parsePropfind(data []byte) ([]RemoteFile, error) {
	var doc propfindDoc
	if err := xml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("解析云端目录失败：%w", err)
	}
	out := make([]RemoteFile, 0, len(doc.Responses))
	for _, res := range doc.Responses {
		name := hrefBase(res.Href)
		if name == "" || !isBackupFileName(name) {
			continue
		}
		var size int64
		var modified time.Time
		for _, ps := range res.Props {
			size, _ = strconv.ParseInt(strings.TrimSpace(ps.Prop.Length), 10, 64)
			modified, _ = http.ParseTime(strings.TrimSpace(ps.Prop.Modified))
		}
		out = append(out, RemoteFile{Name: name, Size: size, Modified: modified})
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].Modified.Equal(out[j].Modified) {
			return out[i].Modified.After(out[j].Modified)
		}
		return out[i].Name > out[j].Name
	})
	return out, nil
}

// hrefBase 返回 href 指向的条目名：取路径最后一段并做 URL 解码。
func hrefBase(href string) string {
	href = strings.TrimSuffix(strings.TrimSpace(href), "/")
	if href == "" {
		return ""
	}
	if u, err := url.Parse(href); err == nil && u.Path != "" {
		href = u.Path
	}
	name := path.Base(href)
	if dec, err := url.PathUnescape(name); err == nil {
		return dec
	}
	return name
}
