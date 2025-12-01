package service

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"slog-helm-demo/internal/core"
	"slog-helm-demo/internal/core/entity"
	"slog-helm-demo/internal/logging"
)

// CreateEventCommand is the input DTO for the use case.
type CreateEventCommand struct {
	PlatformTID string
	Source      string
	Payload     string
}

// EventService orchestrates persistence and messaging.
type EventService struct {
	repo      core.EventRepository
	publisher core.MessagePublisher
	logger    *slog.Logger
}

func NewEventService(repo core.EventRepository, publisher core.MessagePublisher, logger *slog.Logger) *EventService {
	return &EventService{repo: repo, publisher: publisher, logger: logger}
}

func (s *EventService) Process(ctx context.Context, cmd CreateEventCommand) (entity.Event, error) {
	if cmd.Source == "" {
		return entity.Event{}, fmt.Errorf("source is required")
	}
	if cmd.Payload == "" {
		return entity.Event{}, fmt.Errorf("payload is required")
	}

	evt := entity.Event{
		ID:          uuid.NewString(),
		PlatformTID: cmd.PlatformTID,
		Source:      cmd.Source,
		Payload:     cmd.Payload,
		CreatedAt:   time.Now().UTC(),
	}
	ctx = logging.WithString(ctx, "event_id", evt.ID)
	log := logging.FromContextOr(ctx, s.logger)

	log.Info("persisting event")
	if err := s.repo.Save(ctx, evt); err != nil {
		return entity.Event{}, fmt.Errorf("save event: %w", err)
	}

	log.Info("publishing event message")
	if err := s.publisher.Publish(ctx, evt); err != nil {
		return entity.Event{}, fmt.Errorf("publish event: %w", err)
	}

	log.Info("event processed")
	return evt, nil
}

func (s *EventService) Close(ctx context.Context) error {
	return s.publisher.Close(ctx)
}
