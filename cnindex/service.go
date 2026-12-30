// Package cnindex 是理杏仁开放平台的大陆指数接口，请求名以 cn/index 开头。
//
// 方法名由请求名去掉 cn/index 后转换而来，例如 cn/index/hot/tr_cp 对应
// [Service.HotTrCp]；cn/index 本身对应 [Service.Index]。
package cnindex

import "github.com/Choi-Jungwoo/lixinger-go/internal/wire"

// Service 提供大陆指数接口，通过 lixinger.Client 的 CnIndex 字段使用。
type Service struct {
	call wire.Caller
}

// New 由 lixinger.New 调用，不需要直接使用。
func New(call wire.Caller) *Service {
	return &Service{call: call}
}
