package httplib

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/andywang2011/go-logging/redact"
)

// requestLogMeta builds log metadata; sensitive query params and headers are always redacted.
func requestLogMeta(req *http.Request) map[string]any {
	if req.URL == nil {
		return map[string]any{"method": req.Method}
	}
	q := req.URL.Query()
	m := map[string]any{
		"method": req.Method,
		"host":   req.URL.Scheme + "://" + req.URL.Host,
		"path":   req.URL.Path,
		"query":  redact.SpreadMaps(redactQuery(q)),
		"header": redact.SpreadMaps(redactHeaders(req.Header)),
	}
	return m
}

// legacySensitiveQueryKeys are exact-name keys that predate the shared redactor
// and are too generic to be substring rules ("key"), plus the mini program
// login code.
var legacySensitiveQueryKeys = map[string]struct{}{"key": {}, "js_code": {}}

// redactQuery masks sensitive query values regardless of body logging mode.
// It uses the same rules as the body redactor (substring and whole-key lists in
// go-logging, including client_secret, api_key and code) plus legacySensitiveQueryKeys.
func redactQuery(q url.Values) url.Values {
	if q == nil {
		return nil
	}
	out := bodyRedactor.RedactQuery(q)
	for k := range out {
		if _, bad := legacySensitiveQueryKeys[strings.ToLower(k)]; bad {
			out[k] = []string{"***"}
		}
	}
	return out
}

// redactLoggedBody redacts the whole body first and only then truncates the
// result to limit bytes, so a body longer than the log limit is still parsed as
// JSON and its secrets masked. tooBig means the body exceeded the parse cap and
// sample is only its beginning; such bodies are not logged. The bool result
// reports whether the logged text is shorter than the body.
func redactLoggedBody(sample []byte, tooBig bool, limit int) (string, bool) {
	if tooBig {
		return fmt.Sprintf("[body larger than %d bytes omitted]", maxRedactParseBytes), true
	}
	out := bodyRedactor.RedactJSONBody(string(sample))
	if len(sample) <= limit && len(out) <= limit {
		return out, false
	}
	return truncateLog(out, limit), true
}

// truncateLog keeps at most limit bytes of s (cut on a rune boundary) and notes
// how much was dropped.
func truncateLog(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return fmt.Sprintf("%s***truncated{%d}***", s[:cut], len(s)-cut)
}

var bodyRedactor = redact.NewDefaultRedactor()

func redactHeaders(h http.Header) http.Header {
	if h == nil {
		return nil
	}
	redacted := bodyRedactor.RedactHeaders(h)
	out := make(http.Header, len(redacted))
	for k, v := range redacted {
		switch s := v.(type) {
		case string:
			out[k] = []string{s}
		case []string:
			out[k] = s
		default:
			out[k] = []string{fmt.Sprint(s)}
		}
	}
	return out
}
