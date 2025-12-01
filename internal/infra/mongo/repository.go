package mongo

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"slog-helm-demo/internal/core/entity"
	"slog-helm-demo/internal/logging"
)

// EventRepository persists events into MongoDB / Cosmos DB Mongo API.
type EventRepository struct {
	collection *mongo.Collection
	logger     *slog.Logger
}

func NewEventRepository(ctx context.Context, uri, database, collection string, logger *slog.Logger) (*EventRepository, error) {
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(uri))
	if err != nil {
		return nil, fmt.Errorf("connect mongo: %w", err)
	}

	if err := client.Ping(ctx, nil); err != nil {
		return nil, fmt.Errorf("ping mongo: %w", err)
	}

	col := client.Database(database).Collection(collection)
	return &EventRepository{collection: col, logger: logger}, nil
}

func (r *EventRepository) Save(ctx context.Context, evt entity.Event) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	_, err := r.collection.InsertOne(ctx, evt)
	if err != nil {
		return fmt.Errorf("insert event: %w", err)
	}

	logging.FromContextOr(ctx, r.logger).Debug("event stored")
	return nil
}
