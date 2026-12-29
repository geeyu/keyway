# syntax=docker/dockerfile:1

FROM golang:1.26-alpine AS builder

ARG VERSION=dev
ARG COMMIT=none
ARG BUILD_DATE=unknown

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 go build \
    -trimpath \
    -ldflags "-s -w -X main.version=${VERSION} -X main.commit=${COMMIT} -X main.buildDate=${BUILD_DATE}" \
    -o /out/keyway \
    ./cmd/keyway

FROM alpine:3.21

RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S -g 1000 keyway \
    && adduser -S -u 1000 -G keyway -h /app keyway \
    && mkdir -p /app/data \
    && chown -R keyway:keyway /app \
    && chmod 0700 /app/data

COPY --from=builder /out/keyway /usr/local/bin/keyway

USER keyway
WORKDIR /app

ENV KEYWAY_HOST=0.0.0.0 \
    KEYWAY_PORT=1314 \
    KEYWAY_DATA_DIR=/app/data

VOLUME ["/app/data"]
EXPOSE 1314

HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
    CMD wget -qO- http://127.0.0.1:1314/_/healthz >/dev/null || exit 1

ENTRYPOINT ["/usr/local/bin/keyway"]
CMD ["serve"]
