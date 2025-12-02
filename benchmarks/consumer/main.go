package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"log/slog"
	"math"
	"os"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"slog-helm-demo/internal/core/entity"
	"slog-helm-demo/internal/infra/servicebus"
)

func main() {
	mongoURI := flag.String("mongo-uri", getenv("MONGO_URI", "mongodb://localhost:27017"), "Mongo connection string")
	mongoDatabase := flag.String("mongo-database", getenv("MONGO_DATABASE", "demo"), "Mongo database name")
	mongoCollection := flag.String("mongo-user-collection", getenv("MONGO_USER_COLLECTION", "users"), "Mongo collection storing projected users")
	serviceBusConn := flag.String("servicebus-connection", getenv("SERVICEBUS_CONNECTION_STRING", ""), "Azure Service Bus connection string")
	serviceBusQueue := flag.String("servicebus-queue", getenv("SERVICEBUS_QUEUE", "demo-events"), "Azure Service Bus queue name")
	workers := flag.Int("concurrency", 25, "Number of concurrent workers emitting events")
	samples := flag.Int("samples", 200, "Total number of events to benchmark")
	probeTimeout := flag.Duration("probe-timeout", time.Second, "Max time to wait for Mongo projection")
	pollInterval := flag.Duration("poll-interval", 25*time.Millisecond, "Interval between projection checks")
	sloP95 := flag.Duration("slo-p95", 750*time.Millisecond, "Maximum allowed p95 projection latency")
	sloSuccess := flag.Float64("slo-success", 0.999, "Minimum acceptable success ratio (0-1)")
	flag.Parse()

	if *serviceBusConn == "" {
		log.Fatal("servicebus-connection is required")
	}

	ctx := context.Background()

	mongoClient, err := mongo.Connect(ctx, options.Client().ApplyURI(*mongoURI))
	if err != nil {
		log.Fatalf("connect mongo: %v", err)
	}
	defer func() {
		_ = mongoClient.Disconnect(context.Background())
	}()

	userColl := mongoClient.Database(*mongoDatabase).Collection(*mongoCollection)

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	publisherCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	publisher, err := servicebus.NewPublisher(publisherCtx, *serviceBusConn, *serviceBusQueue, logger)
	cancel()
	if err != nil {
		log.Fatalf("create publisher: %v", err)
	}
	defer func() {
		_ = publisher.Close(context.Background())
	}()

	workerCount := *workers
	if workerCount < 1 {
		workerCount = 1
	}
	if workerCount > *samples {
		workerCount = *samples
	}

	jobs := make(chan struct{})
	results := make(chan sample, *samples)

	var wg sync.WaitGroup
	wg.Add(workerCount)
	for i := 0; i < workerCount; i++ {
		go func() {
			defer wg.Done()
			for range jobs {
				results <- runSample(ctx, publisher, userColl, *probeTimeout, *pollInterval)
			}
		}()
	}

	go func() {
		for i := 0; i < *samples; i++ {
			jobs <- struct{}{}
		}
		close(jobs)
		wg.Wait()
		close(results)
	}()

	var (
		successes int
		failures  int
		latencies []time.Duration
	)

	for res := range results {
		if res.err != nil {
			failures++
			fmt.Fprintf(os.Stderr, "sample failed: %v\n", res.err)
			continue
		}
		successes++
		latencies = append(latencies, res.latency)
	}

	total := successes + failures
	report := map[string]any{
		"samples":       total,
		"successes":     successes,
		"failures":      failures,
		"success_ratio": successRatio(successes, total),
		"latency_p50":   formatDuration(percentile(latencies, 0.50)),
		"latency_p95":   formatDuration(percentile(latencies, 0.95)),
		"latency_p99":   formatDuration(percentile(latencies, 0.99)),
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(report); err != nil {
		log.Fatalf("encode report: %v", err)
	}

	violations := evaluateSLOs(latencies, successes, total, *sloP95, *sloSuccess)
	if len(violations) > 0 {
		for _, v := range violations {
			fmt.Fprintf(os.Stderr, "SLO VIOLATION: %s\n", v)
		}
		os.Exit(1)
	}

	fmt.Println("SLOs satisfied")
}

type sample struct {
	latency time.Duration
	err     error
}

func runSample(ctx context.Context, publisher *servicebus.Publisher, collection *mongo.Collection, probeTimeout, pollInterval time.Duration) sample {
	start := time.Now()
	userID := uuid.NewString()
	payloadBytes, err := json.Marshal(map[string]string{
		"user_id": userID,
		"email":   fmt.Sprintf("bench-%s@example.com", userID[:8]),
		"name":    fmt.Sprintf("Benchmark %s", userID[:6]),
		"status":  "active",
	})
	if err != nil {
		return sample{err: fmt.Errorf("marshal payload: %w", err)}
	}

	evt := entity.Event{
		ID:          uuid.NewString(),
		PlatformTID: uuid.NewString(),
		Source:      "UserCreated",
		Payload:     string(payloadBytes),
		CreatedAt:   time.Now().UTC(),
	}

	sendCtx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	if err := publisher.Publish(sendCtx, evt); err != nil {
		return sample{err: fmt.Errorf("publish event: %w", err)}
	}

	deadlineCtx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	for {
		var doc bson.M
		err := collection.FindOne(deadlineCtx, bson.M{"_id": userID}).Decode(&doc)
		if err == nil {
			latency := time.Since(start)
			go func(id string) {
				_, _ = collection.DeleteOne(context.Background(), bson.M{"_id": id})
			}(userID)
			return sample{latency: latency}
		}
		if errors.Is(err, mongo.ErrNoDocuments) {
			select {
			case <-deadlineCtx.Done():
				return sample{err: fmt.Errorf("projection timeout: %w", deadlineCtx.Err())}
			case <-ticker.C:
			}
			continue
		}
		return sample{err: fmt.Errorf("mongo find: %w", err)}
	}
}

func percentile(values []time.Duration, p float64) time.Duration {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]time.Duration(nil), values...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })

	if len(sorted) == 1 {
		return sorted[0]
	}

	pos := p * float64(len(sorted)-1)
	lower := int(math.Floor(pos))
	upper := int(math.Ceil(pos))
	if lower == upper {
		return sorted[lower]
	}
	fraction := pos - float64(lower)
	lowVal := float64(sorted[lower])
	highVal := float64(sorted[upper])
	return time.Duration(lowVal + fraction*(highVal-lowVal))
}

func successRatio(successes, total int) float64 {
	if total == 0 {
		return 0
	}
	return float64(successes) / float64(total)
}

func evaluateSLOs(latencies []time.Duration, successes, total int, sloP95 time.Duration, sloSuccess float64) []string {
	var violations []string
	p95 := percentile(latencies, 0.95)
	if p95 > sloP95 {
		violations = append(violations, fmt.Sprintf("p95 latency %s > %s", p95, sloP95))
	}
	ratio := successRatio(successes, total)
	if ratio < sloSuccess {
		violations = append(violations, fmt.Sprintf("success ratio %.3f < %.3f", ratio, sloSuccess))
	}
	return violations
}

func formatDuration(d time.Duration) string {
	if d == 0 {
		return "n/a"
	}
	return d.String()
}

func getenv(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}
