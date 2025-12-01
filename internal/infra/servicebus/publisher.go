package servicebus

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore/to"
	"github.com/Azure/azure-sdk-for-go/sdk/messaging/azservicebus"

	"slog-helm-demo/internal/core/entity"
	"slog-helm-demo/internal/logging"
)

// Publisher wraps an Azure Service Bus sender.
type Publisher struct {
	client *azservicebus.Client
	sender *azservicebus.Sender
	logger *slog.Logger
}

func NewPublisher(ctx context.Context, connectionString, queueName string, logger *slog.Logger) (*Publisher, error) {
	client, err := azservicebus.NewClientFromConnectionString(connectionString, nil)
	if err != nil {
		return nil, fmt.Errorf("service bus client: %w", err)
	}

	sender, err := client.NewSender(queueName, nil)
	if err != nil {
		return nil, fmt.Errorf("service bus sender: %w", err)
	}

	return &Publisher{client: client, sender: sender, logger: logger}, nil
}

func (p *Publisher) Publish(ctx context.Context, evt entity.Event) error {
	payload, err := json.Marshal(evt)
	if err != nil {
		return fmt.Errorf("marshal event: %w", err)
	}

	msg := &azservicebus.Message{
		Body: payload,
		ApplicationProperties: map[string]any{
			"platform_tid": evt.PlatformTID,
			"event_id":     evt.ID,
		},
		ContentType: to.Ptr("application/json"),
		Subject:     to.Ptr("demo-event"),
	}

	if err := p.sender.SendMessage(ctx, msg, nil); err != nil {
		return fmt.Errorf("send message: %w", err)
	}

	logging.FromContextOr(ctx, p.logger).Debug("event enqueued")
	return nil
}

func (p *Publisher) Close(ctx context.Context) error {
	if err := p.sender.Close(ctx); err != nil {
		return err
	}
	return p.client.Close(ctx)
}
