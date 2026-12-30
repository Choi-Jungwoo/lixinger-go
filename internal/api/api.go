// Package api 是各接口包共用的调用和解码逻辑。
package api

import "context"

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
