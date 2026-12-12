# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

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
