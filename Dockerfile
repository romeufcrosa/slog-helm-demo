# syntax=docker/dockerfile:1

FROM golang:1.25-bookworm AS builder
WORKDIR /src

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go mod download

COPY . .

RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /out/server ./cmd/server && \
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /out/consumer ./cmd/consumer

FROM alpine:3.20
WORKDIR /app

RUN adduser -D -g '' appuser
COPY --from=builder /out/server /app/server
COPY --from=builder /out/consumer /app/consumer

USER appuser
ENV PORT=8080
EXPOSE 8080

ENTRYPOINT ["/app/server"]
