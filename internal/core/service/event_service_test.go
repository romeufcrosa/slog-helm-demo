package service

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/require"

	"slog-helm-demo/internal/core/entity"
)

type mockEventRepo struct {
	saved []entity.Event
	err   error
}

func (m *mockEventRepo) Save(_ context.Context, evt entity.Event) error {
	m.saved = append(m.saved, evt)
	return m.err
}

type mockPublisher struct {
	events     []entity.Event
	publishErr error
	closed     bool
}

func (m *mockPublisher) Publish(_ context.Context, evt entity.Event) error {
	m.events = append(m.events, evt)
	return m.publishErr
}

func (m *mockPublisher) Close(_ context.Context) error {
	m.closed = true
	return nil
}

func TestProcessValidation(t *testing.T) {
	repo := &mockEventRepo{}
	pub := &mockPublisher{}
	svc := NewEventService(repo, pub, newTestLogger())

	_, err := svc.Process(context.Background(), CreateEventCommand{Payload: "{}"})
	require.Error(t, err)
	require.Contains(t, err.Error(), "source is required")

	_, err = svc.Process(context.Background(), CreateEventCommand{Source: "demo"})
	require.Error(t, err)
	require.Contains(t, err.Error(), "payload is required")
}

func TestProcessRepoFailure(t *testing.T) {
	repo := &mockEventRepo{err: errors.New("boom")}
	pub := &mockPublisher{}
	svc := NewEventService(repo, pub, newTestLogger())

	_, err := svc.Process(context.Background(), CreateEventCommand{Source: "demo", Payload: "{}"})
	require.Error(t, err)
	require.Contains(t, err.Error(), "save event")
	require.Len(t, repo.saved, 1)
	require.Empty(t, pub.events)
}

func TestProcessPublisherFailure(t *testing.T) {
	repo := &mockEventRepo{}
	pub := &mockPublisher{publishErr: errors.New("send failed")}
	svc := NewEventService(repo, pub, newTestLogger())

	_, err := svc.Process(context.Background(), CreateEventCommand{Source: "demo", Payload: "{}"})
	require.Error(t, err)
	require.Contains(t, err.Error(), "publish event")
	require.Len(t, repo.saved, 1)
	require.Len(t, pub.events, 1)
}

func TestProcessSuccess(t *testing.T) {
	repo := &mockEventRepo{}
	pub := &mockPublisher{}
	svc := NewEventService(repo, pub, newTestLogger())

	cmd := CreateEventCommand{Source: "demo", Payload: "{}", PlatformTID: "tid-123"}
	evt, err := svc.Process(context.Background(), cmd)
	require.NoError(t, err)
	require.Equal(t, cmd.Source, evt.Source)
	require.Equal(t, cmd.Payload, evt.Payload)
	require.Equal(t, cmd.PlatformTID, evt.PlatformTID)
	require.Len(t, repo.saved, 1)
	require.Len(t, pub.events, 1)
	require.NotEmpty(t, evt.ID)
}

func newTestLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}
