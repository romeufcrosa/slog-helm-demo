package config

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLoadRequiresMongoURI(t *testing.T) {
	t.Setenv("MONGO_URI", "")
	t.Setenv("SERVICEBUS_CONNECTION_STRING", "sb://demo")

	_, err := Load()
	require.Error(t, err)
	require.Contains(t, err.Error(), "MONGO_URI is required")
}

func TestLoadRequiresServiceBusConnection(t *testing.T) {
	t.Setenv("MONGO_URI", "mongodb://localhost:27017")
	t.Setenv("SERVICEBUS_CONNECTION_STRING", "")

	_, err := Load()
	require.Error(t, err)
	require.Contains(t, err.Error(), "SERVICEBUS_CONNECTION_STRING is required")
}

func TestLoadAppliesDefaults(t *testing.T) {
	t.Setenv("MONGO_URI", "mongodb://localhost:27017")
	t.Setenv("SERVICEBUS_CONNECTION_STRING", "sb://demo")
	t.Setenv("PORT", "")
	t.Setenv("LOG_LEVEL", "")
	t.Setenv("PLATFORM_TID_HEADER", "")

	cfg, err := Load()
	require.NoError(t, err)
	require.Equal(t, "8080", cfg.Port)
	require.Equal(t, "info", cfg.LogLevel)
	require.Equal(t, "X-Platform-TID", cfg.PlatformTIDHeader)
	require.Equal(t, "demo", cfg.Mongo.Database)
	require.Equal(t, "events", cfg.Mongo.Collection)
	require.Equal(t, "users", cfg.Mongo.UserCollection)
	require.Equal(t, "demo-events", cfg.ServiceBus.QueueName)
}
