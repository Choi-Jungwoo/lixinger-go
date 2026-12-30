// Package cncompany 是理杏仁开放平台的大陆公司接口，请求名以 cn/company 开头。
//
// 方法名由请求名去掉 cn/company 后转换而来，例如 cn/company/hot/tr_dri 对应
// [Service.HotTrDri]；cn/company 本身对应 [Service.Company]。
package cncompany

import "github.com/Choi-Jungwoo/lixinger-go/internal/wire"

// Service 提供大陆公司接口，通过 lixinger.Client 的 CnCompany 字段使用。
type Service struct {
	call wire.Caller
}

// New 由 lixinger.New 调用，不需要直接使用。
func New(call wire.Caller) *Service {
	return &Service{call: call}
}
