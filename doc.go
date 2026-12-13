// Package httplib provides an HTTP client with configurable outbound request logging.
//
// Design constraints:
//   - ConfigDefault: N/A — clients are built via functional options (WithTimeout, etc.).
//   - Logging uses the Logger interface; the default adapter calls go-logging.FromContext
//     (inject WithLogger / ClientConfig.Logger in tests).
//   - Body logging is opt-in via WithMaxBodyLogBytes or NewDebugTransport.
//   - Use NewSafeClient / WithSafeTransport for SSRF protections (allowlist, blocked IPs, redirect limits).
//
// By default only metadata is logged (method, URL, headers, status) without buffering bodies.
// Use WithMaxBodyLogBytes or NewDebugTransport to enable truncated body logging for debugging.
//
// Things to know:
//   - Request paths are logged verbatim; do not put secrets in URL paths (query values and headers are redacted).
//   - The client enforces a timeout but no response size limit; cap bodies with io.LimitReader.
//   - Every NewClient owns a cloned transport and connection pool. Build one client and reuse it.
//   - SafeConfig guards each dial only when the base transport is an *http.Transport and AllowProxy is false.
//
// When the default Logger is used and go-logging is not set up, requests still succeed but
// log lines are silently dropped.
package httplib
