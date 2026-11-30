package httplib

import (
	"context"
	"time"

	"github.com/andywang2011/go-logging"
)

// Logger records outbound HTTP client log lines from the RoundTripper.
// Inject via WithLogger / ClientConfig.Logger so tests need not call logging.SetupFromConfig.
type Logger interface {
	Info(ctx context.Context, message string, request, response any, start time.Time)
	ErrorL(ctx context.Context, message string, request, response any, start time.Time)
}

// defaultLogger adapts go-logging.FromContext for production use.
type defaultLogger struct{}

func (defaultLogger) Info(ctx context.Context, message string, request, response any, start time.Time) {
	st := start
	logging.FromContext(ctx).Info(message, request, response, logging.AttrOption{
		StartTime:     &st,
		EncryptStatus: logging.EncryptStatusDefault,
	})
}

func (defaultLogger) ErrorL(ctx context.Context, message string, request, response any, start time.Time) {
	st := start
	logging.FromContext(ctx).ErrorL(message, request, response, logging.AttrOption{
		StartTime:     &st,
		EncryptStatus: logging.EncryptStatusDefault,
	})
}

func resolveLogger(l Logger) Logger {
	if l != nil {
		return l
	}
	return defaultLogger{}
}
