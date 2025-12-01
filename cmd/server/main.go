package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"slog-helm-demo/internal/config"
	"slog-helm-demo/internal/core/service"
	"slog-helm-demo/internal/httpapi"
	"slog-helm-demo/internal/infra/mongo"
	"slog-helm-demo/internal/infra/servicebus"
	"slog-helm-demo/internal/logging"
	"slog-helm-demo/internal/platformtid"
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

	mongoCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	repo, err := mongo.NewEventRepository(mongoCtx, cfg.Mongo.URI, cfg.Mongo.Database, cfg.Mongo.Collection, logger)
	cancel()
	if err != nil {
		logger.Error("failed to connect to Mongo", slog.Any("error", err))
		os.Exit(1)
	}

	sbCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	publisher, err := servicebus.NewPublisher(sbCtx, cfg.ServiceBus.ConnectionString, cfg.ServiceBus.QueueName, logger)
	cancel()
	if err != nil {
		logger.Error("failed to connect to Service Bus", slog.Any("error", err))
		os.Exit(1)
	}

	eventService := service.NewEventService(repo, publisher, logger)
	defer eventService.Close(context.Background())

	api := httpapi.NewEventHandler(eventService, logger)
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", healthHandler)
	mux.Handle("/api/events",
		chain(
			http.HandlerFunc(api.Create),
			platformTIDMiddleware(cfg.PlatformTIDHeader),
			requestLogger(logger),
		),
	)

	srv := &http.Server{
		Addr:         fmt.Sprintf(":%s", cfg.Port),
		Handler:      mux,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		logger.Info("server starting", slog.String("port", cfg.Port))
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("server stopped unexpectedly", slog.Any("error", err))
		}
	}()

	<-ctx.Done()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	logger.Info("shutting down gracefully")
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", slog.Any("error", err))
	}
}

func chain(handler http.Handler, middlewares ...func(http.Handler) http.Handler) http.Handler {
	for i := len(middlewares) - 1; i >= 0; i-- {
		handler = middlewares[i](handler)
	}
	return handler
}

func platformTIDMiddleware(header string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			tid, req := platformtid.Attach(header, r)
			w.Header().Set(header, tid)
			ctx := logging.WithString(req.Context(), "platform_tid", tid)
			next.ServeHTTP(w, req.WithContext(ctx))
		})
	}
}

func requestLogger(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			reqID := newRequestID()
			ctx := logging.WithLogger(r.Context(), logger)
			ctx = logging.WithString(ctx, "request_id", reqID)
			ctx = logging.WithString(ctx, "http_method", r.Method)
			ctx = logging.WithString(ctx, "http_path", r.URL.Path)
			start := time.Now()

			rw := &responseWriter{ResponseWriter: w, statusCode: http.StatusOK}
			next.ServeHTTP(rw, r.WithContext(ctx))

			logging.FromContextOr(ctx, logger).Info(
				"request completed",
				slog.Int("status", rw.statusCode),
				slog.Duration("duration", time.Since(start)),
				slog.String("remote_addr", r.RemoteAddr),
			)
		})
	}
}

func healthHandler(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}

func newRequestID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "unknown"
	}
	return hex.EncodeToString(b[:])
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

type responseWriter struct {
	http.ResponseWriter
	statusCode int
}

func (rw *responseWriter) WriteHeader(statusCode int) {
	rw.statusCode = statusCode
	rw.ResponseWriter.WriteHeader(statusCode)
}

func (rw *responseWriter) Write(b []byte) (int, error) {
	if rw.statusCode == 0 {
		rw.statusCode = http.StatusOK
	}
	return rw.ResponseWriter.Write(b)
}
