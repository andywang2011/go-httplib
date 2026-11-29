---
name: go-httplib-dev
description: >-
  Modify, extend, or fix the go-httplib library (observable outbound HTTP
  client). Use when the user asks to change go-httplib itself — add options,
  fix transport/logging behavior, update retry or body-limit logic — or when a
  defect is found while using it. Not for app-side HTTP usage.
---

# go-httplib 库开发

事实以 [CLAUDE.md](../../../CLAUDE.md) 为单一事实源；通用规范见 [docs/GO_LIBS.md](../../../../docs/GO_LIBS.md)。

## Hard rules

- 依赖仅 go-logging（叶子之上第一层）；禁 import demo-* 或其他 go-*。
- 保持行为契约：默认只打元数据；body 日志显式 debug+截断；未初始化 logging 时请求仍成功、日志静默。
- 构造必须带超时；body 有上限（默认 4 MiB）；无 Fatal/panic 路径。
- API 破坏性变更 → CHANGELOG + major；改完提醒人打 tag；不碰应用侧 go.mod。
- 上层 go-alipay / go-aliyun / go-okta / go-tavily / go-wechat 依赖，改动先查影响。

## 流程

1. 读 [doc.go](../../../doc.go) + `go doc .`；确认改动范围。
2. 实现 + httptest 用例（成功/超时/非 2xx/body 截断/logging 未初始化）。
3. 同步 doc.go / example_test.go / README / CHANGELOG.md。
4. `go build ./... && go test ./...`；失败只贴 error。
5. 提醒人打 tag；列出受影响上层 SDK。

## Done checklist

- [ ] 行为契约未破坏（有测试证明）
- [ ] 超时与 body 上限仍在
- [ ] CHANGELOG / example 已同步
- [ ] 已提醒打 tag
