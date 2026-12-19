# syntax=docker/dockerfile:1

FROM golang:1.26-alpine AS builder
WORKDIR /app

RUN apk add --no-cache git ca-certificates

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -o /out/api ./cmd/api \
    && CGO_ENABLED=0 GOOS=linux go build -o /out/worker ./cmd/worker \
    && CGO_ENABLED=0 GOOS=linux go build -o /out/migrate ./cmd/migrate \
    && CGO_ENABLED=0 GOOS=linux go build -o /out/seed ./cmd/seed \
    && CGO_ENABLED=0 GOOS=linux go build -o /out/seed-loadtest ./cmd/seed-loadtest

FROM alpine:3.21
WORKDIR /app

RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S siakad && adduser -S siakad -G siakad \
    && mkdir -p /var/lib/siakadcore/transcripts \
    && chown -R siakad:siakad /var/lib/siakadcore/transcripts

COPY --from=builder /out/api /usr/local/bin/api
COPY --from=builder /out/worker /usr/local/bin/worker
COPY --from=builder /out/migrate /usr/local/bin/migrate
COPY --from=builder /out/seed /usr/local/bin/seed
COPY --from=builder /out/seed-loadtest /usr/local/bin/seed-loadtest
COPY --from=builder /app/migrations /app/migrations

USER siakad

EXPOSE 8080
CMD ["api"]
