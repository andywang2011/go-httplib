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
// When the default Logger is used and go-logging is not set up, requests still succeed but
// log lines are silently dropped.
package httplib
