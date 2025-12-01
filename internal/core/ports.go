package core

import (
	"context"

	"slog-helm-demo/internal/core/entity"
)

// EventRepository persists events to Mongo/Cosmos.
type EventRepository interface {
	Save(ctx context.Context, evt entity.Event) error
}

// MessagePublisher emits messages to Azure Service Bus.
type MessagePublisher interface {
	Publish(ctx context.Context, evt entity.Event) error
	Close(ctx context.Context) error
}
