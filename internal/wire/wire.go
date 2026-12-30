// Package wire 定义接口响应的传输格式，以及各接口包共用的解码逻辑。
package wire

import (
	"context"
	"fmt"
)

// Caller 调用请求名为 name 的接口，把响应体解码到 out。status 是 out 中的响应状态，
// 解码后用于判断调用是否成功。由 lixinger.Client 实现。
type Caller func(ctx context.Context, name string, req, out any, status *Status) error

// Status 是响应中表示成败的部分。
type Status struct {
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

// OK 报告调用是否成功。
func (s *Status) OK() bool { return s.Code == 1 }

// Reason 返回失败原因。参数错误可能有多条，各自带有参数名。
func (s *Status) Reason() string {
	reason := s.Error.Message
	for _, m := range s.Error.Messages {
		if reason != "" {
			reason += "; "
		}
		for _, p := range m.Path {
			reason += fmt.Sprint(p) + ": "
		}
		reason += m.Message
	}
	if reason == "" {
		reason = s.Message
	}
	return reason
}

// Response 是一次成功调用的响应，T 是一行数据。
type Response[T any] struct {
	Status
	Total *int `json:"total"`
	Data  []T  `json:"data"`
}

// Call 调用接口并返回完整响应。
func Call[T any](ctx context.Context, call Caller, name string, req any) (*Response[T], error) {
	var r Response[T]
	if err := call(ctx, name, req, &r, &r.Status); err != nil {
		return nil, err
	}
	return &r, nil
}

// List 调用接口并只返回数据行。
func List[T any](ctx context.Context, call Caller, name string, req any) ([]T, error) {
	r, err := Call[T](ctx, call, name, req)
	if err != nil {
		return nil, err
	}
	return r.Data, nil
}
