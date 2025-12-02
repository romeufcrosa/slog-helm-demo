package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"slog-helm-demo/internal/core/entity"
	"slog-helm-demo/internal/core/service"
	"slog-helm-demo/internal/platformtid"
)

type captureRepo struct {
	saved []entity.Event
	err   error
}

func (c *captureRepo) Save(_ context.Context, evt entity.Event) error {
	c.saved = append(c.saved, evt)
	return c.err
}

type noopPublisher struct {
	err error
}

func (n *noopPublisher) Publish(_ context.Context, evt entity.Event) error {
	return n.err
}

func (n *noopPublisher) Close(_ context.Context) error {
	return nil
}

func newHandler(repo *captureRepo, pub *noopPublisher) *EventHandler {
	svc := service.NewEventService(repo, pub, slog.New(slog.NewTextHandler(io.Discard, nil)))
	return NewEventHandler(svc, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func TestCreateValidatesPayload(t *testing.T) {
	repo := &captureRepo{}
	pub := &noopPublisher{}
	h := newHandler(repo, pub)
	req := httptest.NewRequest(http.MethodPost, "/events", bytes.NewBufferString("{}"))
	resp := httptest.NewRecorder()

	h.Create(resp, req)
	res := resp.Result()
	defer res.Body.Close()

	require.Equal(t, http.StatusBadRequest, res.StatusCode)
}

func TestCreatePropagatesServiceErrors(t *testing.T) {
	repo := &captureRepo{err: errors.New("save failed")}
	pub := &noopPublisher{}
	h := newHandler(repo, pub)
	body := map[string]string{"source": "demo", "payload": "{}"}
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/events", bytes.NewBuffer(b))
	resp := httptest.NewRecorder()

	h.Create(resp, req)
	res := resp.Result()
	defer res.Body.Close()

	require.Equal(t, http.StatusBadRequest, res.StatusCode)
}

func TestCreateSuccess(t *testing.T) {
	repo := &captureRepo{}
	pub := &noopPublisher{}
	h := newHandler(repo, pub)
	body := map[string]string{"source": "demo", "payload": "{}"}
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/events", bytes.NewBuffer(b))
	req = req.WithContext(platformtid.WithContext(req.Context(), "tid-abc"))
	resp := httptest.NewRecorder()

	h.Create(resp, req)
	res := resp.Result()
	defer res.Body.Close()

	require.Equal(t, http.StatusAccepted, res.StatusCode)
	require.Len(t, repo.saved, 1)
	require.Equal(t, "tid-abc", repo.saved[0].PlatformTID)
}
