// Package lixinger 封装理杏仁开放平台的 HTTP API。
//
// 每个接口对应 [Client] 的一个方法，方法名由请求名转换而来，
// 例如 cn/company/hot/tr_dri 对应 [Client.CnCompanyHotTrDri]。
//
// 响应中的数字和布尔字段是指针，nil 表示服务端没有返回该值，与 0 或 false 不同。
// 字符串缺失时为空，日期缺失时 IsZero 为 true。
//
// 日期是北京时间零点。转成 UTC 后再取日期会早一天。
//
// 文本中残缺的字符会替换为 U+FFFD，需要原文时使用 [Client.Raw]。
package lixinger

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"strings"
)

const baseURL = "https://open.lixinger.com/api/"

// 文本可能在代理对中间被截断，不能因此丢掉整批数据。
var decodeOptions = jsontext.AllowInvalidUTF8(true)

// Client 是理杏仁开放平台的客户端，可并发使用。
type Client struct {
	// HTTPClient 用于发送请求，为 nil 时使用 [http.DefaultClient]。
	// 本库不做限流和重试，需要时可在自定义的 Transport 中实现。
	// 服务端强制要求 gzip，自定义的 [http.Transport] 不能设置 DisableCompression。
	HTTPClient *http.Client

	token string
}

// New 用理杏仁开放平台的 token 创建客户端，token 会自动加入每个请求。
func New(token string) *Client {
	return &Client{token: token}
}

// APIError 是服务端返回的错误。
type APIError struct {
	StatusCode int    // HTTP 状态码，例如超出限流时为 429
	Name       string // 错误名称，例如 ValidationError；响应不是 JSON 时为空
	Message    string // 错误说明
}

func (e *APIError) Error() string {
	if e.Name == "" {
		return fmt.Sprintf("lixinger: HTTP %d: %s", e.StatusCode, e.Message)
	}
	return fmt.Sprintf("lixinger: HTTP %d %s: %s", e.StatusCode, e.Name, e.Message)
}

// Raw 调用请求名为 name 的接口（例如 cn/company/profile），原样返回响应体。
// req 可以是对应的请求结构体，也可以是任何能编码成 JSON 对象的值，不需要包含 token。
func (c *Client) Raw(ctx context.Context, name string, req any) ([]byte, error) {
	resp, err := c.post(ctx, name, req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("lixinger: 读取 %s 响应: %w", name, err)
	}
	var s status
	if err := json.Unmarshal(body, &s, decodeOptions); err != nil {
		return nil, fmt.Errorf("lixinger: 解析 %s 响应: %w", name, err)
	}
	if s.Code != codeSuccess {
		return nil, s.apiError(resp.StatusCode)
	}
	return body, nil
}

const codeSuccess = 1

type status struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Error   struct {
		Name     string `json:"name"`
		Message  string `json:"message"`
		Messages []struct {
			Path    []any  `json:"path"`
			Message string `json:"message"`
		} `json:"messages"`
	} `json:"error"`
}

func (s *status) apiError(statusCode int) *APIError {
	e := &APIError{StatusCode: statusCode, Name: s.Error.Name, Message: s.Error.Message}
	for _, m := range s.Error.Messages {
		if e.Message != "" {
			e.Message += "; "
		}
		for _, p := range m.Path {
			e.Message += fmt.Sprint(p) + ": "
		}
		e.Message += m.Message
	}
	if e.Message == "" {
		e.Message = s.Message
	}
	return e
}

type response[T any] struct {
	status
	Total *int `json:"total"`
	Data  []T  `json:"data"`
}

func call[T any](ctx context.Context, c *Client, name string, req any) (*response[T], error) {
	resp, err := c.post(ctx, name, req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var r response[T]
	if err := json.UnmarshalRead(resp.Body, &r, decodeOptions); err != nil {
		return nil, fmt.Errorf("lixinger: 解析 %s 响应: %w", name, err)
	}
	if r.Code != codeSuccess {
		return nil, r.apiError(resp.StatusCode)
	}
	return &r, nil
}

func list[T any](ctx context.Context, c *Client, name string, req any) ([]T, error) {
	r, err := call[T](ctx, c, name, req)
	if err != nil {
		return nil, err
	}
	return r.Data, nil
}

// post 只在 HTTP 状态码为 200 时返回响应，调用方负责关闭响应体。
func (c *Client) post(ctx context.Context, name string, req any) (*http.Response, error) {
	params, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("lixinger: 编码 %s 请求: %w", name, err)
	}
	if string(params) == "null" { // req 为 nil，只发送 token
		params = nil
	}
	body, err := json.Marshal(struct {
		Token  string         `json:"token"`
		Params jsontext.Value `json:",embed"`
	}{c.token, params})
	if err != nil {
		return nil, fmt.Errorf("lixinger: 编码 %s 请求: %w", name, err)
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+name, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("lixinger: %w", err)
	}
	r.Header.Set("Content-Type", "application/json")

	client := c.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(r)
	if err != nil {
		return nil, fmt.Errorf("lixinger: %w", err)
	}
	if resp.StatusCode == http.StatusOK {
		return resp, nil
	}

	defer resp.Body.Close()
	text, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return nil, fmt.Errorf("lixinger: 读取 %s 的 HTTP %d 响应: %w", name, resp.StatusCode, err)
	}
	e := &APIError{StatusCode: resp.StatusCode}
	var s status
	if json.Unmarshal(text, &s, decodeOptions) == nil {
		e = s.apiError(resp.StatusCode)
	}
	if e.Message == "" { // 不是约定的错误格式，保留原文
		e.Message = strings.TrimSpace(string(text))
	}
	return nil, e
}
