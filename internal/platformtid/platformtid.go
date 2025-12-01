package platformtid

import (
	"context"
	"net/http"

	"github.com/google/uuid"
)

type contextKey string

const key contextKey = "platform_tid"

// Attach ensures a platform transaction id is present on the request and stored in the context.
func Attach(header string, r *http.Request) (string, *http.Request) {
	tid := r.Header.Get(header)
	if tid == "" {
		tid = uuid.NewString()
		r = r.Clone(r.Context())
		r.Header.Set(header, tid)
	}

	ctx := context.WithValue(r.Context(), key, tid)
	return tid, r.WithContext(ctx)
}

// FromContext returns the platform transaction id associated with the context.
func FromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if val, ok := ctx.Value(key).(string); ok {
		return val
	}
	return ""
}

// WithContext injects the transaction id into the provided context.
func WithContext(ctx context.Context, tid string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, key, tid)
}
