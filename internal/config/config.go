package config

import (
	"fmt"
	"os"
)

// Config captures all environment-driven settings for the demo.
type Config struct {
	Port              string
	LogLevel          string
	PlatformTIDHeader string
	Mongo             MongoConfig
	ServiceBus        ServiceBusConfig
}

// MongoConfig groups Mongo (or Cosmos Mongo API) settings.
type MongoConfig struct {
	URI            string
	Database       string
	Collection     string
	UserCollection string
}

// ServiceBusConfig groups Azure Service Bus settings.
type ServiceBusConfig struct {
	ConnectionString string
	QueueName        string
}

// Load reads configuration from environment variables, applying sane defaults for local dev.
func Load() (Config, error) {
	cfg := Config{
		Port:              getEnv("PORT", "8080"),
		LogLevel:          getEnv("LOG_LEVEL", "info"),
		PlatformTIDHeader: getEnv("PLATFORM_TID_HEADER", "X-Platform-TID"),
		Mongo: MongoConfig{
			URI:            os.Getenv("MONGO_URI"),
			Database:       getEnv("MONGO_DATABASE", "demo"),
			Collection:     getEnv("MONGO_COLLECTION", "events"),
			UserCollection: getEnv("MONGO_USER_COLLECTION", "users"),
		},
		ServiceBus: ServiceBusConfig{
			ConnectionString: os.Getenv("SERVICEBUS_CONNECTION_STRING"),
			QueueName:        getEnv("SERVICEBUS_QUEUE", "demo-events"),
		},
	}

	if cfg.Mongo.URI == "" {
		return Config{}, fmt.Errorf("MONGO_URI is required")
	}
	if cfg.ServiceBus.ConnectionString == "" {
		return Config{}, fmt.Errorf("SERVICEBUS_CONNECTION_STRING is required")
	}
	return cfg, nil
}

func getEnv(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}
