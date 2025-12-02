package platformtid

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAttachUsesExistingHeader(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-TID", "abc-123")

	tid, updated := Attach("X-TID", req)
	require.Equal(t, "abc-123", tid)
	require.Equal(t, "abc-123", updated.Header.Get("X-TID"))
	require.Equal(t, tid, FromContext(updated.Context()))
}

func TestAttachGeneratesWhenMissing(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)

	tid, updated := Attach("X-TID", req)
	require.NotEmpty(t, tid)
	require.Equal(t, tid, updated.Header.Get("X-TID"))
	require.Equal(t, tid, FromContext(updated.Context()))
}

func TestWithContextHandlesNil(t *testing.T) {
	ctx := WithContext(nil, "tid-123")
	require.Equal(t, "tid-123", FromContext(ctx))
}

func TestFromContextNil(t *testing.T) {
	require.Equal(t, "", FromContext(nil))
}
