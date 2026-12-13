# go-httplib AI 开发上下文

> 单一事实源（中文）。`AGENTS.md` 是指向本文件的符号链接。
> monorepo 规则见 [../AGENTS.md](../AGENTS.md)；建库/发布规范见 [../docs/GO_LIBS.md](../docs/GO_LIBS.md)；职责索引见 [../GO_MODULES.md](../GO_MODULES.md)。

## 定位

- 独立 module `github.com/andywang2011/go-httplib`：带可观测性的出站 HTTP 客户端。
- 依赖 **go-logging**（上层）；被 go-alipay / go-aliyun / go-okta / go-tavily / go-wechat 及 demo-* 依赖。改前先查调用方。
- 已发布 v0.2.0。

## Commands

```bash
go build ./... && go test ./...
go doc .
```

## API 概览（详见 doc.go / README）

| 入口 | 说明 |
|---|---|
| `NewClient(options ...Option) *Client` | 函数式选项构造（`WithTimeout` 等） |
| `NewClientFromConfig(cfg ClientConfig) *Client` | Config 结构构造 |
| `NewTransport(tsp)` / `NewDebugTransport(tsp, maxBodyBytes)` | 可观测 RoundTripper，可包任意 transport |

日志行为：**默认只打元数据**（method / URL / headers / status）；body 日志需显式 debug + 截断（maxBodyBytes）；**未初始化 go-logging 时请求仍成功、日志静默丢弃**（不可破坏的行为契约）。

## 设计约束（doc.go 为事实源）

- 无 viper / 不读环境变量 / 无 `log.Fatal` / 无包级单例。
- 构造出的 client 必须带超时（Secure defaults：禁裸 `http.DefaultClient`）。
- 请求/响应 body 有上限（`io.LimitReader`，默认 4 MiB 除非文档说明）。
- 不映射调用方业务错误码。

## 改库规则
- 文件边界（详见 [../docs/GO_LIBS.md](../docs/GO_LIBS.md) “File boundaries”）：`client.go` 构造器、`config.go` 选项与 ClientConfig、`transport.go` 日志 RoundTripper、`redact.go` 日志脱敏、`safe.go` SSRF；新增代码按职责放对文件，不要堆回单一文件；入参/出参类型跟着功能文件走，不建公共 `types.go`。

- 公共 API 破坏性变更 → CHANGELOG + major；行为变更 → CHANGELOG + 提醒人打 tag；不碰应用侧 go.mod、不加 replace。
- 改了 go-httplib 对外行为要同步评估 go-alipay 等 5 个上层 SDK 的影响。
- README 仅四段；Quick start 与 `example_test.go` 逐字一致；导出标识符英文 godoc。
- 测试：httptest 覆盖成功/超时/非 2xx/body 截断/未初始化 logging 静默路径。

## 文档索引

[doc.go](doc.go) · [README.md](README.md) · [CHANGELOG.md](CHANGELOG.md) · example_test.go · [../docs/GO_LIBS.md](../docs/GO_LIBS.md)
