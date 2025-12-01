package entity

import "time"

// Event represents the domain entity persisted in Mongo and propagated via messaging.
type Event struct {
	ID          string    `bson:"_id" json:"id"`
	PlatformTID string    `bson:"platform_tid" json:"platform_tid"`
	Source      string    `bson:"source" json:"source"`
	Payload     string    `bson:"payload" json:"payload"`
	CreatedAt   time.Time `bson:"created_at" json:"created_at"`
}
