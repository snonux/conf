# goat (the official AT Protocol CLI) on Alpine, for the bluesky-backup
# CronJob. goat is pinned through GOAT_VERSION in the Justfile; the image tag
# carries the same version so a deployed tag never changes underneath.
FROM golang:1.27-alpine3.24 AS builder

ARG GOAT_VERSION
RUN CGO_ENABLED=0 go install github.com/bluesky-social/goat@${GOAT_VERSION}

FROM alpine:3.24.4

# apk upgrade pulls Alpine security fixes published after the base image was
# built; curl fetches the PLC audit log, ca-certificates for HTTPS.
RUN apk upgrade --no-cache && apk add --no-cache ca-certificates curl

COPY --from=builder /go/bin/goat /usr/local/bin/goat

ENTRYPOINT ["/usr/local/bin/goat"]
