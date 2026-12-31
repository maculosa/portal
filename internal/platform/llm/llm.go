// 文件：llm.go
// 功能：OpenAI 兼容的对话补全（/chat/completions）客户端，供首页每日书签推荐调用。
//
//	只负责发请求与解析回复，不持有提示词与业务规则；密钥由调用方传入。
//
// 作者：Portal
// 日期：2026-12-31
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	// defaultTimeout 是单次补全请求的超时：推荐不值得让界面等太久。
	defaultTimeout = 25 * time.Second
	// maxResponseBytes 是响应体最多读取的字节数，避免异常服务拖垮内存。
	maxResponseBytes = 1 << 20
	// maxErrorBody 是错误响应里最多保留的字节数（仅用于可读提示）。
	maxErrorBody = 256
)

// 客户端错误。错误信息不包含 API Key。
var (
	// ErrNotConfigured 表示缺少 Endpoint、Model 或 API Key。
	ErrNotConfigured = errors.New("platform: llm 未配置")
	// ErrTimeout 表示请求超过超时时间或调用方取消。
	ErrTimeout = errors.New("platform: llm 请求超时")
	// ErrStatus 表示服务返回非 2xx 状态码（可用 HTTPStatus 判断具体码）。
	ErrStatus = errors.New("platform: llm 返回错误状态")
	// ErrEmpty 表示服务返回了空内容或无法解析的响应。
	ErrEmpty = errors.New("platform: llm 返回为空")
)

// Message 是一条对话消息，Role 取 system / user / assistant。
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Client 是 OpenAI 兼容补全客户端。零值不可用，用 New 构造。
type Client struct {
	Endpoint   string       // 服务地址，如 https://api.openai.com/v1（不含 /chat/completions）
	Model      string       // 模型名
	APIKey     string       // 密钥（只应来自密码库 llm:apikey）
	HTTPClient *http.Client // 可选；nil 时用带 defaultTimeout 的默认客户端
	Timeout    time.Duration
}

// New 构造客户端。
//
// 参数：
//   - endpoint：OpenAI 兼容服务地址（会自动去掉末尾斜杠；若已含 /chat/completions 则原样使用）；
//   - model：模型名；
//   - apiKey：密钥，可为空（调用 Complete 时返回 ErrNotConfigured）；
//   - httpClient：可选 HTTP 客户端，nil 使用默认客户端；
//   - timeout：单次请求超时，<=0 时用 defaultTimeout。
//
// 返回：构造好的 *Client。
func New(endpoint, model, apiKey string, httpClient *http.Client, timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	return &Client{
		Endpoint:   strings.TrimSpace(endpoint),
		Model:      strings.TrimSpace(model),
		APIKey:     strings.TrimSpace(apiKey),
		HTTPClient: httpClient,
		Timeout:    timeout,
	}
}

// Configured 报告客户端是否已具备 Endpoint、Model 与 APIKey。
func (c *Client) Configured() bool {
	return c != nil && c.Endpoint != "" && c.Model != "" && c.APIKey != ""
}

// chatRequest 是 /chat/completions 请求体。
type chatRequest struct {
	Model       string    `json:"model"`
	Messages    []Message `json:"messages"`
	Temperature float64   `json:"temperature,omitempty"`
	MaxTokens   int       `json:"max_tokens,omitempty"`
}

// chatResponse 是 /chat/completions 响应体中我们关心的部分。
type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// Complete 发送一次对话补全请求并返回第一条回复的文本。
//
// 参数：
//   - ctx：上下文（取消或超时返回 ErrTimeout）；
//   - messages：按顺序排列的对话消息；
//   - temperature：采样温度（0 时省略，由服务用默认值）；
//   - maxTokens：最大输出 token 数（<=0 时省略）。
//
// 返回：
//   - 回复文本（已去首尾空白）；
//   - 未配置时为 ErrNotConfigured；超时为 ErrTimeout；非 2xx 为 ErrStatus；
//   - 响应为空或没有 choices 时为 ErrEmpty。
func (c *Client) Complete(ctx context.Context, messages []Message, temperature float64, maxTokens int) (string, error) {
	if !c.Configured() {
		return "", ErrNotConfigured
	}
	if len(messages) == 0 {
		return "", ErrEmpty
	}
	body, err := json.Marshal(chatRequest{
		Model:       c.Model,
		Messages:    messages,
		Temperature: temperature,
		MaxTokens:   maxTokens,
	})
	if err != nil {
		return "", fmt.Errorf("platform: 编码 llm 请求失败: %w", err)
	}
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, c.chatURL(), bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("platform: 构造 llm 请求失败: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.APIKey)

	client := c.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) || isTimeoutError(err) {
			return "", ErrTimeout
		}
		return "", fmt.Errorf("platform: llm 请求失败: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || isTimeoutError(err) {
			return "", ErrTimeout
		}
		return "", fmt.Errorf("platform: 读取 llm 响应失败: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", statusError{code: resp.StatusCode, detail: trimErrorBody(raw)}
	}
	var parsed chatResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", fmt.Errorf("%w: %v", ErrEmpty, err)
	}
	if parsed.Error != nil && parsed.Error.Message != "" {
		return "", fmt.Errorf("%w: %s", ErrStatus, strings.TrimSpace(parsed.Error.Message))
	}
	if len(parsed.Choices) == 0 {
		return "", ErrEmpty
	}
	content := strings.TrimSpace(parsed.Choices[0].Message.Content)
	if content == "" {
		return "", ErrEmpty
	}
	return content, nil
}

// chatURL 拼出补全接口地址：去掉 Endpoint 末尾斜杠后补 /chat/completions。
// 若调用方直接填了完整地址（以 /chat/completions 结尾）则原样使用。
func (c *Client) chatURL() string {
	base := strings.TrimRight(c.Endpoint, "/")
	if strings.HasSuffix(base, "/chat/completions") {
		return base
	}
	return base + "/chat/completions"
}

// statusError 表示非 2xx 响应，错误信息包含状态码与截断后的服务端说明。
type statusError struct {
	code   int
	detail string
}

// Error 返回可读错误说明（不含密钥）。
func (e statusError) Error() string {
	if e.detail == "" {
		return fmt.Sprintf("%s: %d", ErrStatus.Error(), e.code)
	}
	return fmt.Sprintf("%s: %d %s", ErrStatus.Error(), e.code, e.detail)
}

// Unwrap 让 errors.Is(err, ErrStatus) 成立。
func (e statusError) Unwrap() error { return ErrStatus }

// HTTPStatus 返回服务端状态码（供调用方区分 401 密钥错误与 429 限流）。
func (e statusError) HTTPStatus() int { return e.code }

// trimErrorBody 从错误响应里提取可读说明：优先取 OpenAI 风格的 error.message，
// 否则截断原始文本；不会保留过长内容。
func trimErrorBody(raw []byte) string {
	var parsed struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
		Message string `json:"message"`
	}
	if json.Unmarshal(raw, &parsed) == nil {
		msg := strings.TrimSpace(parsed.Error.Message)
		if msg == "" {
			msg = strings.TrimSpace(parsed.Message)
		}
		if msg != "" {
			return truncateRunes(msg, maxErrorBody)
		}
	}
	return truncateRunes(strings.TrimSpace(string(raw)), maxErrorBody)
}

// truncateRunes 按字符数截断字符串。
func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}

// isTimeoutError 识别 net 层超时错误（不直接依赖 net.Error 的具体类型）。
func isTimeoutError(err error) bool {
	var te interface{ Timeout() bool }
	return errors.As(err, &te) && te.Timeout()
}

// EndpointValid 报告 endpoint 是否是合法的 http/https 地址（用于设置页即时校验）。
func EndpointValid(endpoint string) bool {
	u, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil {
		return false
	}
	return (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}
