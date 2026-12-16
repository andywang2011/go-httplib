# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.5.1] - 2026-12-16

### Documentation

- `README.md` carries the standard badge row (pkg.go.dev, the `test` workflow, the licence), so the published repository states its build and licence status up front.
- The `Examples` section now states where runnable examples are, rather than asking the reader to go looking in the test files.
- The AI agent-context files (`CLAUDE.md` / `AGENTS.md`, `.claude/skills/*/SKILL.md`, `.cursor/rules/*.mdc`) are now in English, so a consumer's coding agent can read the architecture rules it is expected to follow. `scripts/check_no_han.py` no longer exempts them, and now also covers `.mdc` and `.sql`, so this cannot regress.
- Corrected the downstream list in the Cursor rule: it named `go-alipay`, `go-aliyun`, `go-okta` and `go-tavily`, which have been merged away or deleted. The libraries above this one are go-alibaba, go-wechat and go-oidc.
- Agent-context files (`CLAUDE.md` / `AGENTS.md`, `.claude/skills/*/SKILL.md`, `.cursor/rules/*.mdc`) no longer link to monorepo files that are not published with this repository; those references are now plain text. The `.cursor/rules` glob matches this repository's own files instead of a path that only exists in the monorepo.

## [0.5.0] - 2026-12-14

### Added

- `ReadBody(r, limit)` and `ErrBodyTooLarge`: bounded read of a response body.
- Sentinel errors `ErrBlockedAddress`, `ErrHostNotAllowed`, `ErrUnsafeScheme`, `ErrTooManyRedirects` for `errors.Is`.

### Security

- `SafeTransport` / `NewSafeClient` accept only `http` and `https` URLs and refuse a redirect from https to http.
- SSRF errors no longer contain the resolved IP address (internal topology); they name the host the caller asked for.
- Also blocked: `fec0::/10` and `192.88.99.0/24`.
- Default transports set `TLSClientConfig.MinVersion` to TLS 1.2 and `MaxIdleConnsPerHost` to 32 (was 2: reconnects and handshakes under load).

### Security

- `SafeConfig`: more address ranges are blocked: reserved and documentation space (`192.0.0.0/24`, `192.0.2.0/24`, `198.18.0.0/15`, `198.51.100.0/24`, `203.0.113.0/24`, `240.0.0.0/4`) and IPv6 forms that embed an IPv4 address (NAT64 `64:ff9b::/96` and `64:ff9b:1::/48`, 6to4 `2002::/16`, Teredo `2001::/32`, IPv4-compatible `::/96`, `100::/64`, `2001:db8::/32`). Through a NAT64 or 6to4 gateway these could reach internal IPv4 hosts.
- The dial-time check now rejects a host when **any** resolved address is blocked, matching the pre-check. Before, a name that answered with both a public and an internal address was dialed on the public one.

### Fixed

- Body logging redacts the whole body first and truncates afterwards. Before, truncation cut the JSON in the middle, so the redactor could not parse it and every body longer than the log limit was logged as `[non-json body omitted]`. Bodies are buffered up to 64 KiB (or the limit if larger) for this; bigger bodies are reported as not logged. Logs still hold at most `MaxBodyLogBytes` bytes, cut on a rune boundary, with a `***truncated{N}***` marker.
- A response body read error in the debug transport no longer returns both a response and an error (a `RoundTripper` contract violation that made `net/http` log "RoundTripper returned a response & error" and drop the response).
- `text/event-stream` responses are not buffered by body logging, which used to hold the response headers back until `MaxBodyLogBytes` arrived.

### Performance

- `SafeTransport` no longer resolves DNS on every request when it owns the dial (an `*http.Transport` base without `AllowProxy`): the dial guard already checks each connection, so the request-time lookup only doubled the DNS traffic. With `AllowProxy` or a non-`*http.Transport` base the up-front check is unchanged.

### Added

- `WithRoundTripper(http.RoundTripper)`: accepts any base transport (it was only reachable through `ClientConfig.Transport`). `SafeTransport` guards dials only for an `*http.Transport` base.

### Changed

- Documented: request paths are logged verbatim (do not put secrets in paths), the client has no response size limit (callers apply `io.LimitReader`), and each client owns its connection pool (build one and reuse it).

## [0.4.1] - 2026-12-12

## [0.4.0] - 2026-12-12

### Removed

- The nested `examples` module (now an `Example` function in `example_*_test.go`).

### Changed

- Redaction helpers now come from `go-logging/redact` instead of the logging root package (needs the go-logging release that adds `redact`).
- `go` directive raised to 1.27.5; `review_p2_test.go` renamed `security_regression_test.go`.

### Removed

- `CODE_OF_CONDUCT.md` and `CONTRIBUTING.md` from the repository.

## [0.3.0] - 2026-12-11

### Security

- The safe client also blocks `0.0.0.0/8` and `255.255.255.255` (P2 B14).
- The `js_code` query parameter is redacted in request logs (P2 B38).

### Changed

- Outbound log lines no longer set `AttrOption.EncryptStatus` (removed from go-logging).

### Fixed

- Body logging (`WithMaxBodyLogBytes`, `NewDebugTransport`) no longer alters traffic (S-067). Only a sample of at most N bytes is copied for the log; the request is sent and the response is returned in full, `ContentLength` is unchanged, and the caller's `*http.Request` is no longer mutated. Previously a body larger than the limit was cut to N bytes, so the client failed with `http: ContentLength=16 with Body length 4` or the caller received a truncated response. `body_truncated` still reports that the log sample is shorter than the body.

### Security

- Minimum Go version is now 1.27.4 (GO-2026-6859, `net/http` `MaxBytesReader` crash).
- `SafeTransport` / `NewSafeClient` no longer use a proxy (including `HTTP_PROXY` / `HTTPS_PROXY`): through a proxy the dial-time IP check never saw the target. Deployments that must go through an egress proxy set the new `SafeConfig.AllowProxy`.
- Query-string redaction in request logs now uses the same rules as the go-logging body redactor (S-047): `client_secret`, `api_key`, `code` and every other default sensitive field are masked, case-insensitively. Requires the go-logging release that adds `DefaultRedactor.RedactQuery`.

## [0.2.2] - 2026-11-30

### Added

- `SafeTransport` / `NewSafeClient` / `WithSafeTransport` with optional host allowlist, post-DNS private/link-local/loopback/metadata IP blocking, and max-3 redirect re-validation.
- Injectable `Logger` interface (`WithLogger` / `ClientConfig.Logger`); default still uses `go-logging.FromContext`.

### Security

- Debug body logs run through `logging.DefaultRedactor` (JSON key redaction; non-JSON bodies omitted).
- Header redaction now uses `logging.DefaultSensitiveHeaders`.
- SSRF hardening via SafeTransport (see Added).

### Changed

- When Transport is nil, clone `http.DefaultTransport` instead of sharing the global pointer.

- Bump go-logging to v0.3.1. (CLAUDE.md, AGENTS.md, .claude skill, .agents, .cursor rule).

## [0.2.0] - 2026-11-07

### Breaking

- See repository diff for API changes in this release (secure defaults, renamed packages where applicable, context-aware constructors).

### Security

- Hardened defaults: TLS, timeouts, body limits, PII redaction where logging applies.

### Fixed

- Bug fixes from the v0.2.0 hardening pass.

### Changed

- CI uses go-version-file; added race, staticcheck, govulncheck, golangci-lint (gosec).

## [0.1.0] - 2026-05-19

### Added

- HTTP client with logging `RoundTripper` (`NewClient`, `NewTransport`, `NewDebugTransport`)
- Default metadata-only logging (no request/response body buffering)
- Optional body logging with truncation (`WithMaxBodyLogBytes`, `DefaultMaxBodyLogBytes`)
- Sensitive query/header redaction before log emit
- Integration with [go-logging](https://github.com/andywang2011/go-logging) via `request.Context()`

### Removed

- `pkg/logging` wrapper (callers initialize `go-logging` in the host application)
- `context.go` encrypt-status bridge (use global go-logging mask config)

[0.1.0]: https://github.com/andywang2011/go-httplib/releases/tag/v0.1.0
