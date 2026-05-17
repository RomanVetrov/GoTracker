# syntax=docker/dockerfile:1.7

FROM golang:1.26-alpine AS builder

ARG GOOSE_VERSION=v3.26.0

WORKDIR /src

RUN apk add --no-cache ca-certificates git

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux \
	go build -trimpath -ldflags="-s -w" -o /out/gotracker ./cmd/api

RUN CGO_ENABLED=0 GOOS=linux \
	go build -trimpath -ldflags="-s -w" -o /out/gotracker-consumer ./cmd/consumer

RUN GOBIN=/out go install github.com/pressly/goose/v3/cmd/goose@${GOOSE_VERSION}

FROM alpine:3.22 AS runtime

RUN apk add --no-cache ca-certificates tzdata wget \
	&& addgroup -S gotracker \
	&& adduser -S -G gotracker gotracker

WORKDIR /app

FROM runtime AS api

COPY --from=builder /out/gotracker /app/gotracker

USER gotracker

EXPOSE 8080

ENTRYPOINT ["/app/gotracker"]

FROM runtime AS consumer

COPY --from=builder /out/gotracker-consumer /app/gotracker-consumer

USER gotracker

ENTRYPOINT ["/app/gotracker-consumer"]

FROM alpine:3.22 AS migrate

RUN apk add --no-cache ca-certificates

WORKDIR /app

COPY --from=builder /out/goose /usr/local/bin/goose
COPY migrations /app/migrations

ENTRYPOINT ["goose"]
