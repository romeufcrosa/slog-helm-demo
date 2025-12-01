package logging

import (
	"context"
	"log/slog"
	"sort"
)

type (
	contextKey string
	attrMap    map[string]slog.Value
)

const (
	loggerKey contextKey = "logger"
	attrsKey  contextKey = "logger_attrs"
)

// IntoContext stores the provided logger in the context so downstream code can retrieve it.
func IntoContext(ctx context.Context, logger *slog.Logger) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if logger == nil {
		return ctx
	}
	return context.WithValue(ctx, loggerKey, logger)
}

// WithLogger is an alias for IntoContext for readability.
func WithLogger(ctx context.Context, logger *slog.Logger) context.Context {
	return IntoContext(ctx, logger)
}

// FromContext retrieves the logger from context (including contextual attributes) or falls back to slog.Default().
func FromContext(ctx context.Context) *slog.Logger {
	return FromContextOr(ctx, nil)
}

// FromContextOr returns the logger stored in context (enriched with stored attributes) or the provided fallback.
func FromContextOr(ctx context.Context, fallback *slog.Logger) *slog.Logger {
	base := fallback
	if logger, ok := loggerFromContext(ctx); ok {
		base = logger
	}
	if base == nil {
		base = slog.Default()
	}
	if attrs := attrsFromContext(ctx); len(attrs) > 0 {
		base = base.With(attrsToArgs(attrs)...)
	}
	return base
}

// With stores the supplied attributes so subsequent FromContext calls return a logger enriched with them.
func With(ctx context.Context, attrs ...slog.Attr) context.Context {
	return WithAttrs(ctx, attrs...)
}

// WithAttrs behaves like SLF4J's MDC putAll—attributes are copied into the context and override previous values with the same key.
func WithAttrs(ctx context.Context, attrs ...slog.Attr) context.Context {
	if len(attrs) == 0 {
		return ctx
	}
	current := cloneAttrs(attrsFromContext(ctx))
	for _, attr := range attrs {
		if attr.Key == "" {
			continue
		}
		current[attr.Key] = attr.Value
	}
	return context.WithValue(ctx, attrsKey, current)
}

// WithString is a helper to add a string attribute to the contextual logger.
func WithString(ctx context.Context, key, value string) context.Context {
	if key == "" {
		return ctx
	}
	return WithAttrs(ctx, slog.String(key, value))
}

// Put mimics MDC's Put by storing an arbitrary value under the provided key.
func Put(ctx context.Context, key string, value any) context.Context {
	if key == "" {
		return ctx
	}
	return WithAttrs(ctx, slog.Any(key, value))
}

// loggerFromContext returns the base logger and whether it existed.
func loggerFromContext(ctx context.Context) (*slog.Logger, bool) {
	if ctx == nil {
		return nil, false
	}
	if logger, ok := ctx.Value(loggerKey).(*slog.Logger); ok && logger != nil {
		return logger, true
	}
	return nil, false
}

func attrsFromContext(ctx context.Context) attrMap {
	if ctx == nil {
		return nil
	}
	if attrs, ok := ctx.Value(attrsKey).(attrMap); ok {
		return attrs
	}
	return nil
}

func cloneAttrs(attrs attrMap) attrMap {
	if len(attrs) == 0 {
		return make(attrMap)
	}
	clone := make(attrMap, len(attrs))
	for k, v := range attrs {
		clone[k] = v
	}
	return clone
}

func attrsToArgs(m attrMap) []any {
	if len(m) == 0 {
		return nil
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	attrs := make([]any, 0, len(keys))
	for _, k := range keys {
		attrs = append(attrs, slog.Attr{Key: k, Value: m[k]})
	}
	return attrs
}
