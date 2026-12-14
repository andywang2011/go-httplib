package httplib

import (
	"errors"
	"fmt"
	"io"
)

// ErrBodyTooLarge is returned by ReadBody when the body exceeds the limit.
var ErrBodyTooLarge = errors.New("httplib: response body too large")

// ReadBody reads all of r but at most limit bytes, so a hostile or broken server
// cannot make the caller buffer an unbounded response. Pass resp.Body, then
// close it as usual. limit must be positive.
func ReadBody(r io.Reader, limit int64) ([]byte, error) {
	if limit <= 0 {
		return nil, fmt.Errorf("httplib: ReadBody limit must be positive")
	}
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("%w: more than %d bytes", ErrBodyTooLarge, limit)
	}
	return b, nil
}
