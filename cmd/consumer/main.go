package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"slog-helm-demo/internal/config"
	userconsumer "slog-helm-demo/internal/consumer"
	"slog-helm-demo/internal/infra/mongo"
	"slog-helm-demo/internal/logging"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "config error: %v\n", err)
		os.Exit(1)
	}

	logger := newLogger(cfg.LogLevel)

	repoCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	userRepo, err := mongo.NewUserRepository(repoCtx, cfg.Mongo.URI, cfg.Mongo.Database, cfg.Mongo.UserCollection, logger)
	cancel()
	if err != nil {
		logger.Error("failed to connect to Mongo", slog.Any("error", err))
		os.Exit(1)
	}

	consumer, err := userconsumer.NewUserEventConsumer(cfg.ServiceBus.ConnectionString, cfg.ServiceBus.QueueName, userRepo, logger)
	if err != nil {
		logger.Error("failed to create Service Bus consumer", slog.Any("error", err))
		os.Exit(1)
	}

	runCtx := logging.WithLogger(ctx, logger)
	logger.Info("user consumer starting")
	if err := consumer.Run(runCtx); err != nil && !errors.Is(err, context.Canceled) {
		logger.Error("consumer terminated", slog.Any("error", err))
		os.Exit(1)
	}
	logger.Info("consumer exiting")
}

func newLogger(level string) *slog.Logger {
	lvl := slog.LevelInfo
	if level != "" {
		var parsed slog.Level
		if err := parsed.UnmarshalText([]byte(strings.ToLower(level))); err == nil {
			lvl = parsed
		}
	}

	handler := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: lvl})
	return slog.New(handler)
}
