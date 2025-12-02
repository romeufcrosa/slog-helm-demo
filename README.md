## Benchmarks & SLOs

Two purpose-built load drivers live under `benchmarks/` so you can validate the service against production-grade Service Level Objectives.

| Surface | Tool | Default SLOs | Notes |
|---------|------|--------------|-------|
| HTTP API | `benchmarks/api` (Vegeta-powered) | p95 ≤ 200 ms, success ≥ 99.9% | Sustained RPS attack with customizable payload, duration, and SLO gates. |
| Service Bus consumer | `benchmarks/consumer` | p95 projection latency ≤ 750 ms, success ≥ 99.9% | Emits `UserCreated` events, polls Mongo for projection, and enforces lag + success thresholds. |

### Running the API benchmark

1. Ensure the API endpoint is reachable (port-forward or load balancer). Example against a local kind port-forward:

   ```bash
   kubectl port-forward deployment/slog-demo-slog-helm-demo 8080:8080 &
   go run ./benchmarks/api \
     -target http://localhost:8080/api/events \
     -rate 300 \
     -duration 2m \
     -slo-p95 200ms \
     -slo-success 0.999
   ```

   The binary prints a JSON report plus `SLOs satisfied` or exits `1` listing the violated objectives. Adjust `-rate`, `-duration`, or `-payload` to model your workload.

### Running the consumer benchmark

1. Point the tool at the same backing services the worker uses (Mongo + Service Bus). For an in-cluster emulator exposed via port-forward:

   ```bash
   export MONGO_URI="mongodb://localhost:27017"
   export SERVICEBUS_CONNECTION_STRING="Endpoint=sb://localhost;SharedAccessKeyName=RootManageSharedAccessKey;SharedAccessKey=SAS_KEY_VALUE;UseDevelopmentEmulator=true;"
   go run ./benchmarks/consumer \
     -servicebus-queue demo-events \
     -samples 500 \
     -concurrency 50 \
     -slo-p95 750ms \
     -slo-success 0.999
   ```

   The harness publishes synthetic `UserCreated` events, measures the time until each document appears in the `users` collection, and enforces the SLO gates. Increase `-samples` or tighten SLOs as your environment matures.

> [!TIP]
> Run `go build ./benchmarks/...` (or `go install ./benchmarks/...` onto your `$PATH`) to produce binaries you can ship into CI/CD. Both tools exit non-zero when SLOs fail, making them suitable for load-testing gates in pipelines.

# slog-helm-demo

This example mirrors a realistic-ish production service with a Web API, AMQP Messaging and MongoDB repository:

* Clean architecture layers (`internal/config`, `internal/core`, `internal/infra`, `internal/httpapi`).
* `POST /api/events` accepts JSON, generates a `platform_tid`, persists the event to MongoDB (or Cosmos Mongo API), and publishes the payload to Azure Service Bus via AMQP.
* A background Service Bus consumer (`cmd/consumer`) runs next to the API in the same Kubernetes Pod to project `UserCreated`/`UserUpdated` events into a `users` collection.
* Structured logging with Go 1.21+ `log/slog` includes the same `platform_tid` at every step (HTTP ingress, repository, publisher) so traces can be stitched together in Azure Monitor.
* Still deployable to Kubernetes via Helm, but also runnable locally with Docker-only dependencies.

## HTTP surface area

| Method | Path          | Purpose                                              |
|--------|---------------|------------------------------------------------------|
| GET    | `/healthz`    | Probe endpoint for Kubernetes / service monitors.    |
| POST   | `/api/events` | Validates + stores + enqueues an event with logging. |

`POST /api/events` expects a payload similar to:

```json
{
  "event_type": "user.created",
  "payload": {
    "user_id": "123",
    "email": "ada@example.com"
  }
}
```

The handler stamps metadata (`platform_tid`, timestamps), persists to Mongo, publishes the same envelope to Service Bus, and returns `202 Accepted` on success.

## Running locally

Prerequisites: Go 1.21+, Docker, and optionally [`direnv`](https://direnv.net/) for automatic env loading.

1. **Start local dependencies (Mongo + Service Bus emulator).** A `docker-compose` file at the repo root spins up both MongoDB and the Azure Service Bus emulator, mirroring what the in-cluster Helm chart deploys:

  ```bash
  docker compose up -d
  # MongoDB URI: mongodb://localhost:27017
  # Service Bus connection string:
  # Endpoint=sb://localhost;SharedAccessKeyName=RootManageSharedAccessKey;SharedAccessKey=SAS_KEY_VALUE;UseDevelopmentEmulator=true;
  ```

  This launches three containers: `slog-demo-mongo`, `servicebus-emulator`, and the SQL Edge dependency used by the emulator. When you are done testing run `docker compose down`.

  > [!IMPORTANT]
  > The official Azure Service Bus emulator is preview-only and intended for development/testing. Expect AMQP-only support, no partitions, and no persistence across restarts. See the [Microsoft docs](https://learn.microsoft.com/azure/service-bus-messaging/overview-emulator) for more limitations.

2. **Alternative: use managed Azure resources.** If you prefer testing against cloud resources, provision Azure Cosmos DB (Mongo API) and Service Bus, then skip the compose step and point your env vars at the managed connection strings.

3. **Configure environment variables.** Copy `env.example` and edit credentials:

   ```bash
   cd examples/slog-helm-demo
   cp env.example .envrc   # or use your preferred secrets manager
   direnv allow            # optional, if you have direnv installed
   source .envrc           # otherwise export manually
   ```

4. **Run the server.**

   ```bash
   go run ./cmd/server
   curl -s -X POST localhost:8080/api/events \
     -H 'Content-Type: application/json' \
     -d '{"event_type":"demo","payload":{"message":"hi"}}'
   ```

Logs emitted to stdout will now include both `request_id` and `platform_tid`, plus Mongo/Service Bus operation metadata.

5. **Run the consumer (optional).** In a second terminal, start the background worker so `UserCreated`/`UserUpdated` events written to Service Bus hydrate the local `users` collection:

  ```bash
  go run ./cmd/consumer
  ```

  The process listens indefinitely and can be stopped with `Ctrl+C`.

## Container image

A multi-stage `Dockerfile` (Alpine runtime) builds both the API (`/app/server`) and the worker (`/app/consumer`) binaries so Helm can run them as sidecars. Build it from the repository root:

```bash
docker build -t slog-helm-demo:latest -f examples/slog-helm-demo/Dockerfile examples/slog-helm-demo
```

## Local Kubernetes workflow (kind + Helm)

Prerequisites: Docker Desktop (or another Docker runtime), [`kind`](https://kind.sigs.k8s.io/), [`kubectl`](https://kubernetes.io/docs/tasks/tools/), and [`helm`](https://helm.sh). On macOS, each can be installed via Homebrew (`brew install kind kubectl helm`).

```bash
# 1. Create a disposable cluster
kind create cluster --name slog-demo

# 2. Build the image (if you have not yet)
docker build -t slog-helm-demo:latest -f examples/slog-helm-demo/Dockerfile examples/slog-helm-demo

# 3. Load the image into kind so the cluster can pull it
kind load docker-image slog-helm-demo:latest --name slog-demo

# 4. Deploy with Helm from the repo root
helm install slog-demo ./examples/slog-helm-demo/helm/slog-helm-demo \
  --set image.repository=slog-helm-demo \
  --set image.tag=latest
```

The chart now runs two containers in every Pod (API + consumer) and can optionally provision MongoDB plus the Service Bus emulator. Disable the in-cluster dependencies if you want to point at managed services:

```bash
helm install slog-demo ./examples/slog-helm-demo/helm/slog-helm-demo \
  --set mongo.enabled=false \
  --set env.mongo.uri="mongodb://contoso.mongo:27017" \
  --set serviceBusEmulator.enabled=false \
  --set env.serviceBus.connectionString="$REAL_SB_CONNECTION"
```

Wait for the pod to be ready:

```bash
kubectl get pods
```

Forward the service and hit the API:

```bash
kubectl port-forward svc/slog-demo-slog-helm-demo 8080:8080
# in another terminal
curl -s localhost:8080/api/ping | jq
```

Inspect the structured logs directly from the pod:

```bash
kubectl logs deployment/slog-demo-slog-helm-demo
```

## Customizing via Helm values

| Area | Key | Default | Notes |
|------|-----|---------|-------|
| API image | `image.repository`, `image.tag` | `slog-helm-demo`, `latest` | Point at remote registry when shipping outside of kind |
| Logging | `env.logLevel` | `info` | `debug`, `warn`, etc. |
| Mongo client | `env.mongo.*` | populates URI, DB, collections | Override when using managed Mongo |
| Consumer sidecar | `consumer.enabled` | `true` | Disable if you only need the API |
| Mongo sidecar | `mongo.enabled` | `true` | Disable to use external Mongo; additional knobs under `mongo.*` |
| Service Bus client | `env.serviceBus.*` | emulator defaults | Provide real namespace connection string when available |
| Service Bus emulator | `serviceBusEmulator.enabled` | `true` | Deploys emulator + SQL Edge; disable and set `env.serviceBus.connectionString` for real SB |
| Scaling | `replicaCount` | `1` | Increase for HA |

Refer to `helm/slog-helm-demo/values.yaml` for the full matrix (resource requests, persistence, secrets, etc.).

Apply updates with `helm upgrade slog-demo ./examples/slog-helm-demo/helm/slog-helm-demo` and tear everything down with `helm uninstall slog-demo` followed by `kind delete cluster --name slog-demo` when finished.

## Observability expectations

* `platform_tid` propagates from the HTTP layer, through Mongo writes, and into Service Bus publish logs. Feed these logs into Azure Monitor or Application Insights to reconstruct distributed traces.
* `request_id` remains unique per HTTP call, so you can still filter pod logs quickly during debugging.
* Mongo driver and Service Bus publisher both respect context cancellation, so shutting down the pod via Kubernetes will drain in-flight requests cleanly.
* The Service Bus emulator emits health logs to port `5300` and does **not** persist entities across restarts. Keep this in mind when debugging queue/topic state.
