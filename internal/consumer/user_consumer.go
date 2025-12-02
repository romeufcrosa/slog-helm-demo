package consumer

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/messaging/azservicebus"

	"slog-helm-demo/internal/core/entity"
	"slog-helm-demo/internal/infra/mongo"
	"slog-helm-demo/internal/logging"
)

// UserEventConsumer pulls messages from Service Bus and projects user state into MongoDB.
type userWriter interface {
	Upsert(ctx context.Context, doc mongo.UserDocument) error
}

// UserEventConsumer pulls messages from Service Bus and projects user state into MongoDB.
type UserEventConsumer struct {
	receiver *azservicebus.Receiver
	users    userWriter
	logger   *slog.Logger
}

// UserEventPayload captures the payload contract for user events.
type UserEventPayload struct {
	UserID string `json:"user_id"`
	Email  string `json:"email"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

// NewUserEventConsumer wires Service Bus and Mongo repositories together.
func NewUserEventConsumer(connectionString, queueName string, users *mongo.UserRepository, logger *slog.Logger) (*UserEventConsumer, error) {
	client, err := azservicebus.NewClientFromConnectionString(connectionString, nil)
	if err != nil {
		return nil, fmt.Errorf("service bus client: %w", err)
	}

	receiver, err := client.NewReceiverForQueue(queueName, nil)
	if err != nil {
		return nil, fmt.Errorf("service bus receiver: %w", err)
	}

	return &UserEventConsumer{receiver: receiver, users: users, logger: logger}, nil
}

// Run blocks and processes messages until the context is cancelled.
func (c *UserEventConsumer) Run(ctx context.Context) error {
	log := logging.FromContextOr(ctx, c.logger)
	log.Info("consumer starting")

	for {
		if err := ctx.Err(); err != nil {
			return err
		}

		messages, err := c.receiver.ReceiveMessages(ctx, 5, nil)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			log.Error("receive messages", slog.Any("error", err))
			time.Sleep(time.Second)
			continue
		}

		for _, msg := range messages {
			if err := c.handleMessage(ctx, msg); err != nil {
				log.Error("process message", slog.Any("error", err))
				_ = c.receiver.AbandonMessage(ctx, msg, nil)
				continue
			}
			if err := c.receiver.CompleteMessage(ctx, msg, nil); err != nil {
				log.Error("complete message", slog.Any("error", err))
			}
		}
	}
}

func (c *UserEventConsumer) handleMessage(ctx context.Context, msg *azservicebus.ReceivedMessage) error {
	var evt entity.Event
	if err := json.Unmarshal(msg.Body, &evt); err != nil {
		return fmt.Errorf("decode event: %w", err)
	}

	payload := UserEventPayload{}
	if err := json.Unmarshal([]byte(evt.Payload), &payload); err != nil {
		return fmt.Errorf("decode payload: %w", err)
	}

	if payload.UserID == "" {
		return fmt.Errorf("payload missing user_id")
	}

	switch evt.Source {
	case "UserCreated", "UserUpdated":
		doc := mongo.UserDocument{
			ID:        payload.UserID,
			Email:     payload.Email,
			Name:      payload.Name,
			Status:    payload.Status,
			UpdatedAt: time.Now().UTC(),
		}
		if err := c.users.Upsert(ctx, doc); err != nil {
			return err
		}
	default:
		// ignore unrelated event types
		return nil
	}

	logging.FromContextOr(ctx, c.logger).Info(
		"user event processed",
		slog.String("event_id", evt.ID),
		slog.String("event_type", evt.Source),
	)

	return nil
}
