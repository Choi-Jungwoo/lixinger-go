package main

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

// checkExamples 用文档示例核对字段，返回的错误是需要补充到修正表的行。
func (d *document) checkExamples() error {
	var missing []string
	report := func(path, typ string) {
		if line := d.name + " " + path + " " + typ; !slices.Contains(missing, line) {
			missing = append(missing, line)
		}
	}
	for _, e := range d.examples {
		for _, k := range slices.Sorted(maps.Keys(e.request)) {
			if k != "token" && d.param(k) == nil {
				report(requestPrefix+k, typeOf(e.request[k]))
			}
		}
		for _, k := range slices.Sorted(maps.Keys(e.response)) {
			if known := []string{"code", "message", "data"}; !slices.Contains(known, k) && (k != "total" || d.total == nil) {
				report(k, typeEnvelope)
			}
		}
		metrics, _ := e.request["metricsList"].([]any)
		rows, ok := e.response["data"].([]any)
		if !ok {
			return fmt.Errorf("%s: 示例的 data 不是数组", d.name)
		}
		for _, row := range rows {
			d.check(row, d.fields, "", metrics, report)
		}
	}
	if missing == nil {
		return nil
	}
	return errors.New(strings.Join(missing, "\n"))
}

func (d *document) check(row any, fields []*field, prefix string, metrics []any, report func(path, typ string)) {
	object, ok := row.(map[string]any)
	if !ok {
		report(strings.TrimSuffix(prefix, ".$."), "非对象")
		return
	}
	for _, k := range slices.Sorted(maps.Keys(object)) {
		v, path := object[k], prefix+k
		if prefix == "" && isMetric(k, metrics) {
			continue
		}
		f := lookup(fields, k)
		if v == nil {
			if f == nil {
				report(path, "未知")
			}
			continue
		}
		typ := typeOf(v)
		if f == nil || f.typ != typ || f.inferred {
			report(path, typ)
		}
		var children []*field
		if f != nil {
			children = f.children
		}
		switch v := v.(type) {
		case map[string]any:
			d.check(v, children, path+".$.", nil, report)
		case []any:
			for _, item := range v {
				if _, ok := item.(string); !ok || children != nil {
					d.check(item, children, path+".$.", nil, report)
				}
			}
		}
	}
}

// isMetric 判断 k 是否为请求过的指标键，或其第一段。
func isMetric(k string, metrics []any) bool {
	return slices.ContainsFunc(metrics, func(m any) bool { return m == k || strings.HasPrefix(fmt.Sprint(m), k+".") })
}

func lookup(fields []*field, name string) *field {
	for _, f := range fields {
		if f.name == name {
			return f
		}
	}
	return nil
}

func typeOf(v any) string {
	switch v := v.(type) {
	case float64:
		return "Number"
	case bool:
		return "Boolean"
	case []any:
		return typeArray
	case map[string]any:
		return typeObject
	case string:
		if _, err := time.Parse(time.RFC3339, v); err == nil {
			return "Date"
		}
	}
	return "String"
}
