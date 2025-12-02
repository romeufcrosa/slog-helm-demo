package mongo

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type UserRepository struct {
	collection *mongo.Collection
	logger     *slog.Logger
}

type UserDocument struct {
	ID        string    `bson:"_id"`
	Email     string    `bson:"email"`
	Name      string    `bson:"name"`
	Status    string    `bson:"status"`
	UpdatedAt time.Time `bson:"updated_at"`
}

func NewUserRepository(ctx context.Context, uri, database, collection string, logger *slog.Logger) (*UserRepository, error) {
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(uri))
	if err != nil {
		return nil, fmt.Errorf("connect mongo: %w", err)
	}

	if err := client.Ping(ctx, nil); err != nil {
		return nil, fmt.Errorf("ping mongo: %w", err)
	}

	col := client.Database(database).Collection(collection)
	return &UserRepository{collection: col, logger: logger}, nil
}

func (r *UserRepository) Upsert(ctx context.Context, doc UserDocument) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	update := bson.M{
		"$set": bson.M{
			"email":      doc.Email,
			"name":       doc.Name,
			"status":     doc.Status,
			"updated_at": doc.UpdatedAt,
		},
	}

	opts := options.Update().SetUpsert(true)
	if _, err := r.collection.UpdateByID(ctx, doc.ID, update, opts); err != nil {
		return fmt.Errorf("upsert user: %w", err)
	}

	slogLogger := r.logger
	if slogLogger != nil {
		slogLogger.Debug("user upserted", slog.String("user_id", doc.ID))
	}

	return nil
}
