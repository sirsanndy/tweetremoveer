package logger

import (
	"context"
	"crypto/rand"
	"fmt"

	"go.uber.org/zap"
)

type contextKey string

const traceIDKey contextKey = "trace_id"

func NewTraceID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

func WithTraceID(ctx context.Context, traceID string) context.Context {
	return context.WithValue(ctx, traceIDKey, traceID)
}

func TraceID(ctx context.Context) string {
	if id, ok := ctx.Value(traceIDKey).(string); ok {
		return id
	}
	return ""
}

func WithTrace(ctx context.Context, log *zap.Logger) *zap.Logger {
	if id := TraceID(ctx); id != "" {
		return log.With(zap.String("trace_id", id))
	}
	return log
}
