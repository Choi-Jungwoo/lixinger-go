package wire

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
)

// UnmarshalMetrics 解码一行指标数据。field 返回固定字段的指针，其余成员按指标键写入 metrics。
// 财报接口返回嵌套对象（q → ps → toi → t），拍平后的键与请求中的 metricsList 一致。
// 顶层的其他值是服务端新增的普通字段，与普通结构体一样忽略。
func UnmarshalMetrics(dec *jsontext.Decoder, metrics *map[string]float64, field func(name string) any) error {
	start, err := dec.ReadToken()
	if err != nil {
		return err
	}
	if k := start.Kind(); k != '{' {
		return fmt.Errorf("指标数据应为 JSON 对象，实际为 %v", k)
	}
	for dec.PeekKind() == '"' {
		t, err := dec.ReadToken()
		if err != nil {
			return err
		}
		name := t.String()
		if p := field(name); p != nil {
			err = json.UnmarshalDecode(dec, p)
		} else if k := dec.PeekKind(); k == '{' || k == '0' {
			err = flatten(dec, name, metrics)
		} else {
			err = dec.SkipValue()
		}
		if err != nil {
			return err
		}
	}
	_, err = dec.ReadToken()
	return err
}

func flatten(dec *jsontext.Decoder, key string, metrics *map[string]float64) error {
	switch dec.PeekKind() {
	case '{':
		if _, err := dec.ReadToken(); err != nil {
			return err
		}
		for dec.PeekKind() == '"' {
			t, err := dec.ReadToken()
			if err != nil {
				return err
			}
			if err := flatten(dec, key+"."+t.String(), metrics); err != nil {
				return err
			}
		}
		_, err := dec.ReadToken()
		return err
	case '0':
		t, err := dec.ReadToken()
		if err != nil {
			return err
		}
		v, err := t.Float()
		if err != nil {
			return err
		}
		if *metrics == nil {
			*metrics = make(map[string]float64)
		}
		(*metrics)[key] = v
		return nil
	case 'n': // 没有值，不能记成 0
		return dec.SkipValue()
	default:
		if _, err := dec.ReadToken(); err != nil { // 读取中断，不是数据问题
			return err
		}
		return fmt.Errorf("指标 %s 不是数字", key)
	}
}
