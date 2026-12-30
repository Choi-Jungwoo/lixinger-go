# lixinger-go

[理杏仁开放平台](https://www.lixinger.com/api/open-api/url-doc) HTTP API 的 Go 封装，零第三方依赖，需要 Go 1.27 以上。

目前覆盖「大陆 / 公司接口」全部 54 个接口。

```sh
go get github.com/Choi-Jungwoo/lixinger-go
```

```go
client := lixinger.New(os.Getenv("LIXINGER_TOKEN"))

rows, err := client.CnCompanyFsNonFinancial(ctx, &lixinger.CnCompanyFsNonFinancialRequest{
	StockCodes:  []string{"300750", "600519"},
	Date:        "latest",
	MetricsList: []string{"q.ps.toi.t"},
})
if err != nil {
	return err
}
for _, row := range rows {
	if toi, ok := row.Metrics["q.ps.toi.t"]; ok {
		fmt.Println(row.StockCode, row.Date.Format(time.DateOnly), toi)
	}
}
```

## 约定

- **方法名**由请求名转换而来：`cn/company/hot/tr_dri` 对应 `CnCompanyHotTrDri`。参数、描述和文档链接都在注释里。
- **缺失值**：数字和布尔字段是指针，`nil` 表示服务端没有返回，与 `0`、`false` 不同。没有值的指标不会出现在 `Metrics` 中。
- **可选参数**为零值时不发送。可选布尔参数是指针，需要传 `false` 时写 `new(false)`。
- **日期**是北京时间零点，转成 UTC 后再取日期会早一天。
- **错误**：服务端返回的错误是 `*lixinger.APIError`。没有数据不算错误，返回空切片。
- **超时**由 `context` 控制。

## 原始响应

`Raw` 原样返回响应体，适合先存原文、以后再解析。类型化方法会忽略它不认识的字段，`Raw` 不会。

```go
body, err := client.Raw(ctx, "cn/company/profile", &lixinger.CnCompanyProfileRequest{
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

`cn_company*.go` 由 `internal/gen` 生成，不要手改。官方文档与实际响应不一致时，在 `internal/gen/corrections.txt` 中登记；文档示例里出现未登记的差异时，生成会失败并输出需要补充的行。

## 许可证

代码采用 [MIT](LICENSE) 许可证。注释中的接口说明摘自理杏仁官方文档，版权归理杏仁所有。
