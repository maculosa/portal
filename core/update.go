package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

// DefaultUpdateURL 是默认的「检查更新」地址：本项目的 GitCode 发布接口
// （GitCode 用 GitLab 风格的 v5 API）。仓库私有或接口要求鉴权时需要访问令牌，
// 令牌由设置页填写并存在系统钥匙串（见 store.UpdateSecretRef）。
const DefaultUpdateURL = "https://gitcode.com/api/v5/repos/maculosa/portal-mygo/releases"

// updateHTTPTimeout 是检查更新的请求超时：这是用户点一下就要有回音的交互，
// 不能让界面长时间停在「检查中」。
const updateHTTPTimeout = 15 * time.Second

// updateBodyLimit 是响应体读取上限（防止异常大的响应拖垮内存）。
const updateBodyLimit = 1 << 20 // 1 MiB

// UpdateInfo 是更新源上最新一个发布版本的信息。
type UpdateInfo struct {
	Version string    // 版本号（发布 tag，如 "v0.2.0"；原样保留，比较时再归一化）
	URL     string    // 发布页地址；更新源没给时为空（界面据此决定是否给「打开发布页」）
	Notes   string    // 发布说明（截断后展示）
	At      time.Time // 发布时间；更新源没给时为零值
}

// ErrUpdateAuth 表示更新源需要有效的访问令牌（缺少、无效或权限不足）。
var ErrUpdateAuth = errors.New("更新源需要有效的访问令牌")

// ErrUpdateNoRelease 表示更新源上还没有发布版本（或仓库路径不对）。
var ErrUpdateNoRelease = errors.New("更新源上还没有发布版本")

// UpdateChecker 查询更新源上的最新发布版本。
// 错误要么是上面两个哨兵错误，要么是可读的中文描述（网络不可达、响应不可识别等）。
type UpdateChecker interface {
	Latest(ctx context.Context) (UpdateInfo, error)
}

// gitcodeUpdater 通过 GitCode 的发布接口检查更新。
type gitcodeUpdater struct {
	client *http.Client
	url    string // 发布列表接口地址
	token  string // 访问令牌；空表示按公开仓库请求
}

// NewGitcodeUpdater 构造 GitCode 更新检查器：url 为空时用 DefaultUpdateURL；
// token 为空时按公开仓库请求（私有仓库会得到 ErrUpdateAuth）。
func NewGitcodeUpdater(url, token string) UpdateChecker {
	if strings.TrimSpace(url) == "" {
		url = DefaultUpdateURL
	}
	return &gitcodeUpdater{
		client: &http.Client{Timeout: updateHTTPTimeout},
		url:    url,
		token:  strings.TrimSpace(token),
	}
}

// releasePayload 是发布项里我们关心的字段：GitLab 风格是 tag_name / description / created_at，
// 另带 GitHub 风格的 html_url 与 GitLab 的 web_url（都可能是空；有什么用什么）。
type releasePayload struct {
	TagName     string `json:"tag_name"`
	Name        string `json:"name"`
	Description string `json:"description"`
	CreatedAt   string `json:"created_at"`
	PublishedAt string `json:"published_at"`
	HTMLURL     string `json:"html_url"`
	WebURL      string `json:"web_url"`
}

// Latest 拉取最新发布版本。按「最新在前」取第一项；响应格式容错（数组或包一层）。
func (u *gitcodeUpdater) Latest(ctx context.Context) (UpdateInfo, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.url, nil)
	if err != nil {
		return UpdateInfo{}, fmt.Errorf("构造请求失败：%w", err)
	}
	req.Header.Set("Accept", "application/json")
	if u.token != "" {
		// GitLab 风格用 PRIVATE-TOKEN，GitHub 风格用 Bearer；一起带上，服务端认哪个都行。
		req.Header.Set("PRIVATE-TOKEN", u.token)
		req.Header.Set("Authorization", "Bearer "+u.token)
	}
	resp, err := u.client.Do(req)
	if err != nil {
		return UpdateInfo{}, fmt.Errorf("无法连接更新源：%w", err)
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return UpdateInfo{}, ErrUpdateAuth
	case http.StatusNotFound:
		return UpdateInfo{}, ErrUpdateNoRelease
	default:
		return UpdateInfo{}, fmt.Errorf("更新源返回 HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, updateBodyLimit))
	if err != nil {
		return UpdateInfo{}, fmt.Errorf("读取更新源响应失败：%w", err)
	}
	list, err := parseReleases(body)
	if err != nil {
		return UpdateInfo{}, err
	}
	if len(list) == 0 {
		return UpdateInfo{}, ErrUpdateNoRelease
	}
	rel := list[0]
	version := strings.TrimSpace(rel.TagName)
	if version == "" {
		version = strings.TrimSpace(rel.Name)
	}
	if version == "" {
		return UpdateInfo{}, errors.New("更新源的响应里没有版本号")
	}
	return UpdateInfo{
		Version: version,
		URL:     firstNonEmpty(rel.HTMLURL, rel.WebURL),
		Notes:   clip(rel.Description, 400),
		At:      parseReleaseTime(rel.PublishedAt, rel.CreatedAt),
	}, nil
}

// parseReleases 解析发布列表：先按 GitLab 风格的数组，不行再试被包一层的
// {"releases": [...]} 或 {"data": [...]}（不同实例、不同版本包法不一）。
func parseReleases(body []byte) ([]releasePayload, error) {
	var list []releasePayload
	if err := json.Unmarshal(body, &list); err == nil {
		return list, nil
	}
	var wrapper struct {
		Releases []releasePayload `json:"releases"`
		Data     []releasePayload `json:"data"`
	}
	if err := json.Unmarshal(body, &wrapper); err != nil {
		return nil, fmt.Errorf("更新源返回了无法识别的格式：%s", clip(string(body), 120))
	}
	if len(wrapper.Releases) > 0 {
		return wrapper.Releases, nil
	}
	return wrapper.Data, nil
}

// parseReleaseTime 解析发布时间；两种字段名都试，解析不了就返回零值（界面不显示时间）。
func parseReleaseTime(values ...string) time.Time {
	for _, v := range values {
		if strings.TrimSpace(v) == "" {
			continue
		}
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			return t
		}
	}
	return time.Time{}
}

// firstNonEmpty 返回第一个非空字符串（用于在多个候选字段里取有值的一个）。
func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// clip 把文本截断到 n 个字节内；截断处若落在多字节字符中间就再退一格。
func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	cut := s[:n]
	for len(cut) > 0 && !utf8.ValidString(cut) {
		cut = cut[:len(cut)-1]
	}
	return cut + "…"
}
