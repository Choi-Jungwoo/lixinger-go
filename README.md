# lixinger-go

[理杏仁开放平台](https://www.lixinger.com/api/open-api/url-doc) HTTP API 的 Go 封装，零第三方依赖，需要 Go 1.27 以上。

目前覆盖：

| 文档分类 | 接口数 | 调用方式 | 包 |
| --- | --- | --- | --- |
| 大陆 / 公司接口 | 54 | `client.CnCompany` | `cncompany` |
| 大陆 / 指数接口 | 21 | `client.CnIndex` | `cnindex` |

## 安装

```sh
go get github.com/Choi-Jungwoo/lixinger-go
```

## 快速开始

先在理杏仁的[我的 Token](https://www.lixinger.com/open/api/token) 页面取得 token，设为环境变量 `LIXINGER_TOKEN`。下面的程序查询贵州茅台的日 K 线：

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/Choi-Jungwoo/lixinger-go"
	"github.com/Choi-Jungwoo/lixinger-go/cncompany"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	client := lixinger.New(os.Getenv("LIXINGER_TOKEN"))
	rows, err := client.CnCompany.Candlestick(ctx, &cncompany.CandlestickRequest{
		StockCode: "600519",
		Type:      "lxr_fc_rights", // 理杏仁前复权
		StartDate: "2026-12-01",
	})
	if err != nil {
		log.Fatal(err)
	}
	for _, row := range rows {
		if row.Close != nil {
			fmt.Println(row.Date.Format(time.DateOnly), *row.Close)
		}
	}
}
```

### 基本面和财报指标

`fundamental` 和 `fs` 类接口按需选取指标，结果在 `Metrics` 中，键与请求的 `MetricsList` 一致。可选的指标列在 `MetricsList` 字段的注释里。

文档与实测不符之处：

- 财报接口的文档写明单个代码最多 128 个指标，但 `cn/index/fs/hybrid` 实测超过 100 个会返回 400。
- `cn/index/fundamental` 的 `launchDate` 指标在实测中没有返回值，指数发布时间请用 `CnIndex.Index` 查询。

```go
rows, err := client.CnCompany.FsNonFinancial(ctx, &cncompany.FsNonFinancialRequest{
	StockCodes:  []string{"300750", "600519"},
	Date:        "latest",
	MetricsList: []string{"q.ps.toi.t"}, // 营业总收入，季度累积
})
if err != nil {
	return err
}
for _, row := range rows {
	if toi, ok := row.Metrics["q.ps.toi.t"]; ok {
		fmt.Println(row.StockCode, toi)
	}
}
```

### 错误处理

服务端返回的错误是 `*lixinger.APIError`，网络错误和超时则保留原始错误。

```go
if e, ok := errors.AsType[*lixinger.APIError](err); ok && e.StatusCode == http.StatusTooManyRequests {
	// 超出限流，稍后再试
}
```

## 约定

- **包和方法名**由请求名转换而来：`cn/company/hot/tr_dri` 对应 `client.CnCompany.HotTrDri`，参数和返回类型在 `cncompany` 包中；`cn/company` 本身对应 `client.CnCompany.Company`。其他包同理。参数、描述和文档链接都在注释里。
- **缺失值**：数字和布尔字段是指针，`nil` 表示服务端没有返回，与 `0`、`false` 不同。没有值的指标不会出现在 `Metrics` 中。
- **可选参数**为零值时不发送。可选布尔参数是指针，需要传 `false` 时写 `new(false)`。
- **日期**是北京时间零点，转成 UTC 后再取日期会早一天。
- **没有数据**不算错误，返回空切片。
- **分页**：`CnCompany.Company` 每页 500 条，总数在 `Total` 中；`hot` 类接口不返回总数，某页不足 `PageSize`（默认 100）条即为最后一页。
- **超时**由 `context` 控制。

## 原始响应

`Raw` 原样返回响应体，适合先存原文、以后再解析。类型化方法会忽略它不认识的字段，`Raw` 不会。

```go
body, err := client.Raw(ctx, "cn/company/profile", &cncompany.ProfileRequest{
	StockCodes: []string{"300750"},
})
```

## 限流

本库不做限流、重试、缓存和自动翻页。超出限流时服务端返回 429。

token 有效时，响应带有 `x-acl-by-userid-avail` 头，格式为 `窗口毫秒:上限:剩余`，多个窗口用 `|` 分隔。例如 `userId:2000:36:35|60000:1000:999` 表示每 2 秒 36 次，还剩 35 次；每 60 秒 1000 次，还剩 999 次。需要限流时，可以给 `Client.HTTPClient` 设置自定义的 `Transport`，在其中读取这个头。

## 开发

```sh
mise run generate  # 从官方文档重新生成接口代码
mise run test      # 静态检查和测试，不访问网络
```

`cncompany` 和 `cnindex` 中除 `service.go` 外都由 `internal/gen` 生成，不要手改。官方文档与实际响应不一致时，在 `internal/gen/corrections.txt` 中登记；文档示例里出现未登记的差异时，生成会失败并输出需要补充的行。

## 许可证

代码采用 [MIT](LICENSE) 许可证。注释中的接口说明摘自理杏仁官方文档，版权归理杏仁所有。
