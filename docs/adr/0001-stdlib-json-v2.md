# JSON 使用标准库 encoding/json/v2，而非最快的第三方库

本库以性能为目标，但没有选用最快的 JSON 解码器。实测（Go 1.27.2，Apple M5，2430 行、约 10 年日 K）标准库 v2 为 1.38ms，goccy/go-json 为 0.40ms，sonic 为 0.60ms；而一次复用连接的网络往返至少 33ms，差距约 1ms，不足以换来第三方依赖。因此选用标准库 v2，主库保持零依赖，代价是使用者需要 Go 1.27 以上。

## Considered Options

- **goccy/go-json**：K 线解码最快，但要引入第三方依赖。
- **bytedance/sonic**：动态指标解码最快，但 v1.16.0 的构建约束排除了 Go 1.28，届时会退回标准库。
