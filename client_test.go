package lixinger

import (
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/Choi-Jungwoo/lixinger-go/cncompany"
	"github.com/Choi-Jungwoo/lixinger-go/cnindex"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// serve 返回固定响应的客户端，并把收到的请求路径和参数写入返回的 *received。
func serve(statusCode int, body string) (*Client, *received) {
	got := new(received)
	c := New("secret")
	c.HTTPClient = &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		got.url = r.Method + " " + r.URL.String()
		if err := json.UnmarshalRead(r.Body, &got.params); err != nil {
			return nil, err
		}
		return &http.Response{StatusCode: statusCode, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})}
	return c, got
}

type received struct {
	url    string
	params map[string]any
}

const noData = `{"code":1,"message":"no data","data":[]}`

func TestRawSendsTokenWithParams(t *testing.T) {
	tests := []struct {
		name string
		req  any
		want map[string]any
	}{
		{"参数", map[string]any{"stockCode": "300750"}, map[string]any{"token": "secret", "stockCode": "300750"}},
		{"无参数", nil, map[string]any{"token": "secret"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, got := serve(200, noData)
			if _, err := c.Raw(t.Context(), "cn/company/dividend", tt.req); err != nil {
				t.Fatal(err)
			}
			if want := "POST https://open.lixinger.com/api/cn/company/dividend"; got.url != want {
				t.Errorf("请求 %s，期望 %s", got.url, want)
			}
			if !reflect.DeepEqual(got.params, tt.want) {
				t.Errorf("参数 %v，期望 %v", got.params, tt.want)
			}
		})
	}
}

func TestRawReturnsBodyUnchanged(t *testing.T) {
	const body = `{"code":1, "message":"success","data":[{"新字段":1552021645.0000002}]}` + "\n"
	c, _ := serve(200, body)
	got, err := c.Raw(t.Context(), "cn/company/allotment", nil)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != body {
		t.Errorf("得到 %q，期望 %q", got, body)
	}
}

// 前三项的响应体来自真实响应，其余为防御性用例。
func TestAPIError(t *testing.T) {
	tests := []struct {
		name string
		code int
		body string
		want APIError
	}{
		{"单条说明", 401, `{"code":0,"error":{"name":"UnauthorizedError","message":"token权限验证错误。"}}`,
			APIError{401, "UnauthorizedError", "token权限验证错误。"}},
		{"多条说明", 400, `{"code":0,"error":{"name":"ValidationError","messages":[{"value":["dyr.y1.maxpv"],"path":["metricsList"],"message":"(dyr.y1.maxpv) are invalid price metrics"}]}}`,
			APIError{400, "ValidationError", "metricsList: (dyr.y1.maxpv) are invalid price metrics"}},
		{"纯文本", 400, "gzip必须设置在http请求headers里的accept-encoding里。",
			APIError{400, "", "gzip必须设置在http请求headers里的accept-encoding里。"}},
		{"状态码为 200 的错误", 200, `{"code":0,"error":{"name":"TooManyRequestsError","message":"x"}}`,
			APIError{200, "TooManyRequestsError", "x"}},
		{"说明在顶层", 429, `{"code":0,"message":"limit"}`, APIError{429, "", "limit"}},
		{"无法识别的 JSON", 502, `{"detail":"upstream down"}`, APIError{502, "", `{"detail":"upstream down"}`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, _ := serve(tt.code, tt.body)
			_, err := c.Raw(t.Context(), "cn/company", nil)
			got, ok := errors.AsType[*APIError](err)
			if !ok || *got != tt.want {
				t.Errorf("得到 %#v，期望 %#v", err, tt.want)
			}
		})
	}
}

func TestAPIErrorWithoutName(t *testing.T) {
	e := APIError{StatusCode: 502, Message: "Bad Gateway"}
	if got, want := e.Error(), "lixinger: HTTP 502: Bad Gateway"; got != want {
		t.Errorf("得到 %q，期望 %q", got, want)
	}
}

// 指标变成非数字时必须报错，否则与「没有值」无法区分。
func TestNonNumericMetric(t *testing.T) {
	c, _ := serve(200, `{"code":1,"message":"success","data":[{"stockCode":"600016","q":{"ps":{"toi":{"t":"1.5"}}}}]}`)
	rows, err := c.CnCompany.FsBank(t.Context(), nil)
	if err == nil || !strings.Contains(err.Error(), "q.ps.toi.t") {
		t.Errorf("得到 %+v, %v", rows, err)
	}
}

// 读取中断时要保留原始错误，调用方才能区分超时和数据格式错误。
func TestInterruptedMetricsKeepCause(t *testing.T) {
	for _, body := range []string{`{"code":1,"data":[`, `{"code":1,"data":[{"q":{"ps":{"toi":{"t":`} {
		c := New("secret")
		c.HTTPClient = &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
			broken := io.MultiReader(strings.NewReader(body), iotest.ErrReader(context.DeadlineExceeded))
			return &http.Response{StatusCode: 200, Body: io.NopCloser(broken), Request: r}, nil
		})}
		if _, err := c.CnCompany.FsBank(t.Context(), nil); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("响应停在 %s 时得到 %v", body, err)
		}
	}
}

// 数据节选自真实响应：负债类指标为 0，请求过但没有值的指标不返回。
func TestMetricsUseRequestedKeys(t *testing.T) {
	c, got := serve(200, `{"code":1,"message":"success","data":[{"date":"2026-09-30T00:00:00+08:00","currency":"CNY",
		"q":{"bs":{"ta":{"t":7860009000000},"fiaac":{"t":0},"gw":{"t":null}},"ps":{"nii_bi_r":{"t":0.7168,"t_y2y":-0.01}}},
		"reportType":"third_quarterly_report","stockCode":"600016"}]}`)
	rows, err := c.CnCompany.FsBank(t.Context(), &cncompany.FsBankRequest{
		StockCodes: []string{"600016"}, Date: "latest", MetricsList: []string{"q.bs.ta.t"},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []cncompany.FsBank{{
		Date: rows[0].Date, StockCode: "600016", Currency: "CNY", ReportType: "third_quarterly_report",
		Metrics: map[string]float64{"q.bs.ta.t": 7860009000000, "q.bs.fiaac.t": 0, "q.ps.nii_bi_r.t": 0.7168, "q.ps.nii_bi_r.t_y2y": -0.01},
	}}
	if !reflect.DeepEqual(rows, want) {
		t.Errorf("得到 %+v，期望 %+v", rows, want)
	}
	if d := rows[0].Date.Format("2006-01-02 -07:00"); d != "2026-09-30 +08:00" {
		t.Errorf("日期 %s", d)
	}
	wantParams := map[string]any{"token": "secret", "stockCodes": []any{"600016"}, "date": "latest", "metricsList": []any{"q.bs.ta.t"}}
	if !reflect.DeepEqual(got.params, wantParams) {
		t.Errorf("参数 %v，期望 %v", got.params, wantParams)
	}
}

func TestMetricsWithFlatKeys(t *testing.T) {
	c, _ := serve(200, `{"code":1,"message":"success","data":[{"date":"2026-12-22T00:00:00+08:00","mc":152362816386.96,"stockCode":"600016","pe_ttm.y3.cvpos":0.8343},{"stockCode":"601398"}]}`)
	rows, err := c.CnCompany.FundamentalBank(t.Context(), &cncompany.FundamentalBankRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]float64{"mc": 152362816386.96, "pe_ttm.y3.cvpos": 0.8343}; !reflect.DeepEqual(rows[0].Metrics, want) {
		t.Errorf("得到 %v，期望 %v", rows[0].Metrics, want)
	}
	if _, ok := rows[1].Metrics["mc"]; ok || rows[1].StockCode != "601398" {
		t.Errorf("第二行 %+v", rows[1])
	}
}

func TestCompanyParamsAndTotal(t *testing.T) {
	c, got := serve(200, `{"code":1,"message":"success","total":5681,"data":[{"stockCode":"688815","mutualMarketFlag":false}]}`)
	r, err := c.CnCompany.Company(t.Context(), &cncompany.CompanyRequest{IsMutualMarketHaFlag: new(false)})
	if err != nil {
		t.Fatal(err)
	}
	if r.Total == nil || *r.Total != 5681 || len(r.Data) != 1 {
		t.Errorf("得到 %+v", r)
	}
	// false 与不传含义不同；pageIndex 必选，为 0 也要发送。
	want := map[string]any{"token": "secret", "isMutualMarketHaFlag": false, "pageIndex": 0.0}
	if !reflect.DeepEqual(got.params, want) {
		t.Errorf("参数 %v，期望 %v", got.params, want)
	}
}

// 数据节选自真实响应。文档把 stockName 标为 String，实际是对象，港股还带有繁体名称。
func TestIndexConstituentNames(t *testing.T) {
	c, got := serve(200, `{"code":1,"message":"success","data":[{"stockCode":"000016","constituents":[
		{"stockCode":"600028","areaCode":"cn","market":"a","stockName":{"cmn_hans_cn":"中国石化","en":"Sinopec"}},
		{"stockCode":"00700","areaCode":"hk","market":"h","stockName":{"cmn_hans_cn":"腾讯控股","cmn_hant_hk":"騰訊控股","en":"TENCENT"}}]}]}`)
	rows, err := c.CnIndex.Constituents(t.Context(), &cnindex.ConstituentsRequest{StockCodes: []string{"000016"}, Date: "latest"})
	if err != nil {
		t.Fatal(err)
	}
	if want := "POST https://open.lixinger.com/api/cn/index/constituents"; got.url != want {
		t.Errorf("请求 %s，期望 %s", got.url, want)
	}
	want := []cnindex.Constituents{{StockCode: "000016", Constituents: []cnindex.ConstituentsConstituents{{
		StockCode: "600028", AreaCode: "cn", Market: "a",
		StockName: &cnindex.ConstituentsConstituentsStockName{CmnHansCn: "中国石化", En: "Sinopec"},
	}, {
		StockCode: "00700", AreaCode: "hk", Market: "h",
		StockName: &cnindex.ConstituentsConstituentsStockName{CmnHansCn: "腾讯控股", CmnHantHk: "騰訊控股", En: "TENCENT"},
	}}}}
	if !reflect.DeepEqual(rows, want) {
		t.Errorf("得到 %+v，期望 %+v", rows, want)
	}
}

// 文本在代理对中间被截断时，不能让整批数据解码失败。
func TestTruncatedSurrogatePair(t *testing.T) {
	c, _ := serve(200, `{"code":1,"message":"success","data":[{"stockCode":"300750","companyName":"宁德\ud83d"}]}`)
	rows, err := c.CnCompany.Profile(t.Context(), nil)
	if err != nil || rows[0].CompanyName != "宁德\ufffd" {
		t.Errorf("得到 %+v, %v", rows, err)
	}
}
