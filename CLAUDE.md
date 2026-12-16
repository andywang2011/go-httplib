# go-httplib AI development context

> Single source of truth. `AGENTS.md` is a symlink to this file.
> These files live in the upstream monorepo and are not published with this
> repository: the repository-wide rules (monorepo root `AGENTS.md`), the library
> authoring and release standard (`docs/GO_LIBS.md`), and the module index
> (`GO_MODULES.md`).

## Scope

- Standalone module `github.com/andywang2011/go-httplib`: an outbound HTTP client with observability built in.
- Depends on **go-logging**. go-alibaba, go-wechat, go-oidc and the applications depend on it — check the callers before changing anything.
- `git tag` and the CHANGELOG are authoritative for versions.

## Commands

```bash
go build ./... && go test ./...
go doc .
```

## API overview (see doc.go / README for detail)

| Entry point | Notes |
|---|---|
| `NewClient(options ...Option) *Client` | Functional-option constructor (`WithTimeout` and friends) |
| `NewClientFromConfig(cfg ClientConfig) *Client` | Constructor from a Config struct |
| `NewTransport(tsp)` / `NewDebugTransport(tsp, maxBodyBytes)` | Observable RoundTripper; can wrap any transport |

Logging behaviour: **metadata only by default** (method, URL, headers, status). Body logging requires an explicit debug transport with a `maxBodyBytes` limit. **When go-logging has not been initialised the request still succeeds and the log is silently dropped** — an unbreakable behaviour contract.

## Design constraints (doc.go is the source of truth)

- No viper, no environment reads, no `log.Fatal`, no package-level singletons.
- Every constructed client carries a timeout (secure default: a bare `http.DefaultClient` is forbidden).
- Request and response bodies are bounded (`io.LimitReader`, 4 MiB unless documented otherwise).
- The library does not map the caller's business error codes.

## Rules for changing this library

- File boundaries (see `docs/GO_LIBS.md`, "File boundaries"): `client.go` the constructors; `config.go` the options and `ClientConfig`; `transport.go` the logging RoundTripper; `redact.go` log redaction; `safe.go` SSRF protection. Put new code in the file that owns its job rather than piling it back into one file; request and response types follow their feature file, so there is no shared `types.go`.
- A breaking change to the public API → CHANGELOG plus a major version. A behaviour change → CHANGELOG, then ask the maintainer to tag. Do not touch the application side's `go.mod` and do not add a `replace`.
- A change in outward behaviour must be assessed against the libraries above: go-alibaba, go-wechat and go-oidc.
- The README has exactly four sections (Install / Quick start / Examples / License). The Quick start shows how an application actually calls the library and must contain no test scaffolding (no `httptest`, no fake server, no recorder); `example_test.go` carries the compiled proof, and the two no longer have to match word for word. Every exported identifier carries English godoc.
- Tests: httptest coverage for success, timeout, non-2xx, body truncation, and the silent path when logging is uninitialised.

## Document index

[doc.go](doc.go) · [README.md](README.md) · [CHANGELOG.md](CHANGELOG.md) · example_test.go · `docs/GO_LIBS.md`
