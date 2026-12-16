---
name: go-httplib-dev
description: >-
  Modify, extend, or fix the go-httplib library (observable outbound HTTP
  client). Use when the user asks to change go-httplib itself — add options,
  fix transport/logging behavior, update retry or body-limit logic — or when a
  defect is found while using it. Not for app-side HTTP usage.
---

# Working on the go-httplib library

[CLAUDE.md](../../../CLAUDE.md) is the single source of truth; the
contributor rules are in [CONTRIBUTING.md](../../../CONTRIBUTING.md).

## Hard rules

- go-logging is the only dependency (this is the first layer above the leaf). Must not import demo-* or any other go-*.
- Keep the behaviour contract: metadata only by default; body logging requires an explicit debug transport with truncation; when logging is uninitialised the request still succeeds and the log is silently dropped.
- Every constructor carries a timeout; bodies are bounded (4 MiB by default); there is no Fatal or panic path.
- A breaking API change → CHANGELOG plus a major version. Ask the maintainer to tag when done; do not touch the application side's `go.mod`.
- go-alibaba, go-wechat and go-oidc sit above this library — check the impact before changing anything.

## Procedure

1. Read [doc.go](../../../doc.go) and `go doc .`; settle the scope of the change.
2. Implement, with httptest cases: success, timeout, non-2xx, body truncation, and uninitialised logging.
3. Update `doc.go`, `example_test.go`, the README and `CHANGELOG.md` in step.
4. Run `go build ./... && go test ./...`; on failure quote only the error.
5. Ask the maintainer to tag, and list the downstream SDKs affected.

## Done checklist

- [ ] The behaviour contract still holds, with a test that proves it
- [ ] Timeouts and body limits are still in place
- [ ] CHANGELOG and examples are in step
- [ ] A tag has been requested
