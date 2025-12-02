package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/google/uuid"
	vegeta "github.com/tsenart/vegeta/v12/lib"
)

const defaultPayloadTemplate = `{"event_type":"benchmark.user","payload":{"user_id":"%s","email":"bench+%s@example.com","message":"benchmark"}}`

func main() {
	target := flag.String("target", "http://localhost:8080/api/events", "HTTP endpoint to benchmark")
	method := flag.String("method", http.MethodPost, "HTTP method to use")
	rate := flag.Int("rate", 300, "Requests per second to sustain")
	duration := flag.Duration("duration", time.Minute, "Total attack duration")
	payloadPath := flag.String("payload", "", "Optional path to JSON payload template (use %s for UID)")
	sloP95 := flag.Duration("slo-p95", 200*time.Millisecond, "Maximum allowed p95 latency")
	sloSuccess := flag.Float64("slo-success", 0.999, "Minimum acceptable success ratio (0-1)")
	flag.Parse()

	bodyTemplate := defaultPayloadTemplate
	if *payloadPath != "" {
		data, err := os.ReadFile(*payloadPath)
		if err != nil {
			log.Fatalf("read payload: %v", err)
		}
		bodyTemplate = string(data)
	}

	attacker := vegeta.NewAttacker()
	r := vegeta.Rate{Freq: *rate, Per: time.Second}

	targeter := func(t *vegeta.Target) error {
		uid := uuid.NewString()
		payload := fmt.Sprintf(bodyTemplate, uid, uid)
		t.Method = *method
		t.URL = *target
		t.Body = []byte(payload)
		if t.Header == nil {
			t.Header = make(http.Header)
		}
		t.Header.Set("Content-Type", "application/json")
		return nil
	}

	var metrics vegeta.Metrics
	for res := range attacker.Attack(targeter, r, *duration, "api-benchmark") {
		metrics.Add(res)
	}
	metrics.Close()

	report := map[string]any{
		"rate_rps":      *rate,
		"duration":      metrics.Duration.String(),
		"requests":      metrics.Requests,
		"success_ratio": metrics.Success,
		"latency_p50":   metrics.Latencies.P50.String(),
		"latency_p95":   metrics.Latencies.P95.String(),
		"latency_p99":   metrics.Latencies.P99.String(),
		"throughput":    fmt.Sprintf("%.2f req/s", metrics.Throughput),
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(report); err != nil {
		log.Fatalf("encode report: %v", err)
	}

	var violations []string
	if metrics.Latencies.P95 > *sloP95 {
		violations = append(violations, fmt.Sprintf("p95 latency %s > %s", metrics.Latencies.P95, *sloP95))
	}
	if metrics.Success < *sloSuccess {
		violations = append(violations, fmt.Sprintf("success ratio %.3f < %.3f", metrics.Success, *sloSuccess))
	}

	if len(violations) > 0 {
		for _, v := range violations {
			fmt.Fprintf(os.Stderr, "SLO VIOLATION: %s\n", v)
		}
		os.Exit(1)
	}

	fmt.Println("SLOs satisfied")
}
