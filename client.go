// Package lixinger 封装理杏仁开放平台的 HTTP API。
//
// 接口按请求名的前缀分包，通过 [Client] 的字段调用，方法名由请求名的其余部分转换而来。
// 例如 cn/company/hot/tr_dri 对应 client.CnCompany.HotTrDri，参数和返回类型在 cncompany 包中。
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

	"github.com/Choi-Jungwoo/lixinger-go/cncompany"
	"github.com/Choi-Jungwoo/lixinger-go/internal/api"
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

	CnCompany *cncompany.Service // 大陆公司接口

	token string
}

// New 用理杏仁开放平台的 token 创建客户端，token 会自动加入每个请求。
func New(token string) *Client {
	c := &Client{token: token}
	c.CnCompany = cncompany.New(c.call)
	return c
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
	var s api.Status
	if err := json.Unmarshal(body, &s, decodeOptions); err != nil {
		return nil, fmt.Errorf("lixinger: 解析 %s 响应: %w", name, err)
	}
	if s.Code != codeSuccess {
		return nil, newAPIError(resp.StatusCode, &s)
	}
	return body, nil
}

const codeSuccess = 1

func newAPIError(statusCode int, s *api.Status) *APIError {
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

// call 实现 [api.Caller]。
func (c *Client) call(ctx context.Context, name string, req, out any, status *api.Status) error {
	resp, err := c.post(ctx, name, req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if err := json.UnmarshalRead(resp.Body, out, decodeOptions); err != nil {
		return fmt.Errorf("lixinger: 解析 %s 响应: %w", name, err)
	}
	if status.Code != codeSuccess {
		return newAPIError(resp.StatusCode, status)
	}
	return nil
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
	var s api.Status
	if json.Unmarshal(text, &s, decodeOptions) == nil {
		e = newAPIError(resp.StatusCode, &s)
	}
	if e.Message == "" { // 不是约定的错误格式，保留原文
		e.Message = strings.TrimSpace(string(text))
	}
	return nil, e
}
