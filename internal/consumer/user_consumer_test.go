package consumer

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/Azure/azure-sdk-for-go/sdk/messaging/azservicebus"
	"github.com/stretchr/testify/require"

	"slog-helm-demo/internal/core/entity"
	"slog-helm-demo/internal/infra/mongo"
)

type fakeUserWriter struct {
	called bool
	doc    mongo.UserDocument
	err    error
}

func (f *fakeUserWriter) Upsert(_ context.Context, doc mongo.UserDocument) error {
	f.called = true
	f.doc = doc
	return f.err
}

func TestHandleMessageIgnoresUnknownSource(t *testing.T) {
	writer := &fakeUserWriter{}
	consumer := &UserEventConsumer{users: writer, logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	msg := newReceivedMessage(t, entity.Event{Source: "Other", Payload: `{"user_id":"123"}`})

	require.NoError(t, consumer.handleMessage(context.Background(), msg))
	require.False(t, writer.called)
}

func TestHandleMessageUserCreated(t *testing.T) {
	writer := &fakeUserWriter{}
	consumer := &UserEventConsumer{users: writer, logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	msg := newReceivedMessage(t, entity.Event{
		ID:      "evt-1",
		Source:  "UserCreated",
		Payload: `{"user_id":"u1","email":"user@example.com","name":"Demo","status":"active"}`,
	})

	require.NoError(t, consumer.handleMessage(context.Background(), msg))
	require.True(t, writer.called)
	require.Equal(t, "u1", writer.doc.ID)
	require.Equal(t, "user@example.com", writer.doc.Email)
	require.Equal(t, "Demo", writer.doc.Name)
	require.Equal(t, "active", writer.doc.Status)
}

func TestHandleMessageMissingUserID(t *testing.T) {
	consumer := &UserEventConsumer{users: &fakeUserWriter{}, logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	msg := newReceivedMessage(t, entity.Event{Source: "UserUpdated", Payload: `{"email":"user@example.com"}`})

	require.Error(t, consumer.handleMessage(context.Background(), msg))
}

func TestHandleMessageUpsertError(t *testing.T) {
	writer := &fakeUserWriter{err: errors.New("db down")}
	consumer := &UserEventConsumer{users: writer, logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	msg := newReceivedMessage(t, entity.Event{Source: "UserUpdated", Payload: `{"user_id":"u1"}`})

	require.Error(t, consumer.handleMessage(context.Background(), msg))
}

func newReceivedMessage(t *testing.T, evt entity.Event) *azservicebus.ReceivedMessage {
	t.Helper()
	data, err := json.Marshal(evt)
	require.NoError(t, err)
	return &azservicebus.ReceivedMessage{Body: data}
}
