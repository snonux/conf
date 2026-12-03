# syntax=docker/dockerfile:1

# ---- Builder stage ----
# Go 1.27.4 (security release), pinned by multi-arch index digest (task ds4).
FROM docker.io/library/golang:1.27.4-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280 AS builder

WORKDIR /build

# Install git for go mod download if needed.
RUN apk add --no-cache git

COPY go.mod go.sum ./
RUN go mod download

COPY . .

# Build the binary.
RUN GOMAXPROCS=2 CGO_ENABLED=0 GOOS=linux go build -p 2 -ldflags="-s -w" 	-o player ./cmd/player

# ---- Runtime stage ----
FROM docker.io/library/alpine:3.24.4@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf

# Install ffmpeg and ffprobe.
RUN apk add --no-cache ffmpeg

# Create a non-root user (nobody already exists as 65534).
USER 65534:65534

WORKDIR /app

# Copy the binary and static assets from the builder.
COPY --from=builder --chown=65534:65534 /build/player /app/player
COPY --from=builder --chown=65534:65534 /build/web /app/web

# Expose the default HTTP port.
EXPOSE 8080

ENTRYPOINT ["/app/player"]
