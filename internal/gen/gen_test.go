package main

import (
	"strings"
	"testing"
)

// page 按官方文档的 HTML 结构拼出一个接口页面。
func page(params, fields, request, response string) string {
	return `<body><h1 class="api-title mb-4">客户API</h1>
<div class="api-description"><div>描述: </div><ul><li>获取客户。</li></ul></div>
<div class="api-request-params mt-4"><table><tbody>
<tr><td> token </td><td>Yes</td><td>String</td><td>Token</td></tr>` + params + `</tbody></table></div>
<div class="api-response-instruction mt-4"><table><tbody>` + fields + `</tbody></table></div>
<div class="api-trial mt-5"><div class="skill-trial"><pre class="skill-value">` + request + `</pre><h5>返回结果</h5><pre>` + response + `</pre></div></div></body>`
}

const (
	codeParam = `<tr><td> stockCode </td><td>Yes</td><td>String</td><td><span class="skill-desc">股票代码</span></td></tr>`
	nameField = `<tr><td>name</td><td>String</td><td>名称</td></tr>`
)

func rows(s string) string { return `{"code":1,"message":"success","data":[` + s + `]}` }

func TestGenerate(t *testing.T) {
	tests := []struct {
		name        string
		request     string // 请求名
		html        string
		corrections string
		want        []string // 生成的代码应包含的片段
	}{
		{
			name:    "请求参数",
			request: "cn/company/block-deal",
			html: page(codeParam+
				`<tr><td>limit</td><td>No</td><td>Number</td><td><span class="skill-desc">数量</span><span class="skill-constraint">仅在范围查询时生效。</span></td></tr>`+
				`<tr><td>isDeListed</td><td>No</td><td>Boolean</td><td>是否退市</td></tr>`, nameField, `{}`, rows(``)),
			want: []string{
				"package cncompany\n", "func (s *Service) BlockDeal(ctx context.Context, req *BlockDealRequest) ([]BlockDeal, error)",
				"https://www.lixinger.com/api/open-api/html-doc/cn/company/block-deal",
				"StockCode string `json:\"stockCode\"`",
				"Limit int `json:\"limit,omitzero\"`",
				"IsDeListed *bool `json:\"isDeListed,omitzero\"`",
				"// 数量\n\t// 仅在范围查询时生效。",
			},
		},
		{
			name:    "嵌套字段",
			request: "cn/company/customers",
			html: page(codeParam, `<tr><td>dataList.$.ratio</td><td>Number</td><td>比例</td></tr><tr><td>top.$.ratio</td><td>Number</td><td>占比</td></tr>`,
				`{}`, rows(`{"dataList":[{"ratio":0.1}],"top":{"ratio":null}}`)),
			corrections: "cn/company/customers top Object",
			want: []string{
				"DataList []CustomersDataList `json:\"dataList\"`",
				"Top *CustomersTop `json:\"top\"`",
				"// 比例\n\tRatio *float64 `json:\"ratio\"`",
			},
		},
		{
			// 示例里没有出现的子字段也不能丢。
			name:    "说明文字中的子字段",
			request: "cn/company/market-data/mutual-market",
			html: page(codeParam, `<tr><td>topList</td><td>Array</td><td><span class="skill-desc">前十</span><div><span>子字段:</span><ul>`+
				`<li><span>排名</span>: <span>rank</span>: <span>(Number)</span></li><li><span>买入</span>: <span>buyTurnover</span>: <span>(Number)</span></li></ul></div></td></tr>`,
				`{}`, rows(`{"topList":[{"rank":1}]}`)),
			want: []string{
				"// 前十\n\tTopList []MarketDataMutualMarketTopList `json:\"topList\"`",
				"// 买入\n\tBuyTurnover *float64 `json:\"buyTurnover\"`",
			},
		},
		{
			name:        "修正类型和补充字段",
			request:     "cn/company",
			html:        page(codeParam, `<tr><td>total</td><td>Number</td><td>总数</td></tr><tr><td>markets</td><td>String</td><td>互联互通</td></tr>`, `{}`, `{"code":1,"message":"","total":1,"data":[{"markets":["ha"],"flag":true}]}`),
			corrections: "cn/company total Envelope\ncn/company markets Array\ncn/company flag Boolean",
			want: []string{
				"func (s *Service) Company(ctx context.Context, req *CompanyRequest) (*CompanyResult, error)",
				"Total *int", "Data []Company",
				"// 互联互通\n\t//\n\t// 文档标注类型为 String，实际为 Array。\n\tMarkets []string `json:\"markets\"`",
				"// 文档字段表未列出，见于实际响应。\n\tFlag *bool `json:\"flag\"`",
			},
		},
		{
			name:        "没有见过响应的字段",
			request:     "cn/index/fundamental",
			html:        page(`<tr><td>metricsList</td><td>Yes</td><td>Array</td><td><ul><li>发布时间 :launchDate</li></ul></td></tr>`, nameField, `{}`, rows(``)),
			corrections: "cn/index/fundamental launchDate Date?",
			want: []string{
				"// 文档字段表未列出，也没有示例，类型为推断。\n\tLaunchDate time.Time `json:\"launchDate\"`",
				"// launchDate 不是数字，在 LaunchDate 字段中。\n\tMetrics map[string]float64",
			},
		},
		{
			name:        "参数表未列出的参数",
			request:     "cn/company/block-deal",
			html:        page(codeParam, nameField, `{"date":"2026-12-22","token":"***"}`, rows(``)),
			corrections: "cn/company/block-deal request.date String",
			want:        []string{"// 文档参数表未列出，见于文档示例。\n\t//\n\t// 可选，String\n\tDate string `json:\"date,omitzero\"`"},
		},
		{
			name:    "其他前缀",
			request: "cn/index/hot/tr_cp",
			html:    page(codeParam, nameField, `{}`, rows(``)),
			want: []string{
				"package cnindex\n", "func (s *Service) HotTrCp(ctx context.Context, req *HotTrCpRequest) ([]HotTrCp, error)",
				`"cn/index/hot/tr_cp"`,
			},
		},
		{
			name:    "与前缀同名的接口",
			request: "cn/index",
			html:    page(codeParam, nameField, `{}`, rows(``)),
			want:    []string{"func (s *Service) Index(ctx context.Context, req *IndexRequest) ([]Index, error)"},
		},
		{
			name:    "指标",
			request: "cn/company/fs/bank",
			html: page(`<tr><td>metricsList</td><td>Yes</td><td>Array</td><td><span>指标数组。</span><ul><li><span>利润表</span>: <ul><li>季度(q): <ul><li><span>累积</span>: <span>t</span></li><li><span>单季</span>: <span>c</span></li></ul></li></ul></li></ul>`+
				`<ul><li><span>资产负债表</span><ul class="skill-fs-table-item"><li><span>一、</span><span>资产总计</span> :&nbsp;<span>bs.ta</span></li></ul></li></ul></td></tr>`,
				`<tr><td>date</td><td>Date</td><td>日期</td></tr>`, `{"metricsList":["q.bs.ta.t"]}`, rows(`{"date":"2026-09-30T00:00:00+08:00","q":{"bs":{"ta":{"t":1}}}}`)),
			want: []string{
				"//   - 利润表 季度(q): 累积: t；单季: c",
				"// 资产负债表\n\t//   - 一、资产总计: bs.ta",
				"Metrics map[string]float64 `json:\",embed\"`",
				"case \"date\":\n\t\t\treturn &r.Date",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			corrections, err := parseCorrections(tt.corrections)
			if err != nil {
				t.Fatal(err)
			}
			got, err := generate(tt.request, tt.html, corrections)
			if err != nil {
				t.Fatal(err)
			}
			// gofmt 会对齐字段，比较时忽略连续空格。
			for _, w := range tt.want {
				if !strings.Contains(squeeze(got), squeeze(w)) {
					t.Errorf("缺少:\n%s", w)
				}
			}
			if t.Failed() {
				t.Log(got)
			}
		})
	}
}

// 静默漏掉内容比失败更糟：页面结构变化、修正表写错都必须报错。
func TestGenerateRejectsIncompleteInput(t *testing.T) {
	ok := page(codeParam, nameField, `{}`, rows(``))
	tests := []struct{ name, html string }{
		{"没有返回字段", page(codeParam, ``, `{}`, rows(``))},
		{"没有示例", strings.ReplaceAll(ok, "skill-trial", "renamed")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := generate("cn/company/x", tt.html, nil); err == nil {
				t.Error("应当报错")
			}
		})
	}
	if _, err := parseCorrections("#注释 a b\ncn/company/x flag\n"); err == nil || !strings.Contains(err.Error(), "cn/company/x flag") {
		t.Errorf("修正表缺列时得到 %v", err)
	}
	if c, err := parseCorrections("#注释 a b\n\n"); err != nil || len(c) != 0 {
		t.Errorf("注释和空行得到 %v, %v", c, err)
	}
}

func squeeze(s string) string {
	for strings.Contains(s, "  ") {
		s = strings.ReplaceAll(s, "  ", " ")
	}
	return s
}

// 指标接口的页面可能没有返回数据表，此时要列出示例中的字段。
func TestGenerateWithoutFieldTable(t *testing.T) {
	_, err := generate("cn/index/x", page(codeParam, ``, `{}`, rows(`{"stockCode":"000016"}`)), nil)
	if want := "cn/index/x stockCode String"; err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("得到 %v，期望包含 %q", err, want)
	}
}

// 推断的字段一旦有了文档或示例，就必须改掉 ? 标记，否则注释失实。
func TestGenerateRejectsStaleInference(t *testing.T) {
	tests := []struct{ name, correction, response, want string }{
		{"字段表已列出", "cn/index/x name String?", rows(``), "name"},
		{"示例已出现", "cn/index/x date Date?", rows(`{"date":"2026-09-30T00:00:00+08:00"}`), "cn/index/x date Date"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			corrections, err := parseCorrections(tt.correction)
			if err != nil {
				t.Fatal(err)
			}
			_, err = generate("cn/index/x", page(codeParam, nameField, `{}`, tt.response), corrections)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("得到 %v，期望包含 %q", err, tt.want)
			}
		})
	}
}

// 示例与代码不符时必须失败，并给出可直接写入修正表的一行。
func TestGenerateRejectsUnrecordedDifferences(t *testing.T) {
	tests := []struct{ name, response, want string }{
		{"未列出的参数", rows(``), "cn/company/x request.date String"},
		{"未列出的字段", rows(`{"flag":true}`), "cn/company/x flag Boolean"},
		{"类型不符", rows(`{"name":1}`), "cn/company/x name Number"},
		{"未列出的嵌套字段", rows(`{"list":[{"at":"2026-09-30T00:00:00+08:00"}]}`), "cn/company/x list.$.at Date"},
		{"未列出的对象", rows(`{"top":{"ratio":1}}`), "cn/company/x top Object\ncn/company/x top.$.ratio Number"},
		{"顶层字段", `{"code":1,"message":"","total":3,"data":[]}`, "cn/company/x total Envelope"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := generate("cn/company/x", page(codeParam, nameField, `{"stockCode":"300750","date":"2026-12-22"}`, tt.response), nil)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("得到 %v，期望包含 %q", err, tt.want)
			}
		})
	}
}
