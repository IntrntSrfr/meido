FROM golang:1.27.1-alpine AS builder
WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN go build -o meido cmd/meido/main.go

FROM alpine:latest
WORKDIR /app

COPY --from=builder /app/meido .

COPY internal/database/migrations /app/database/migrations

RUN apk add --no-cache curl jq bash

RUN curl -fL https://github.com/golang-migrate/migrate/releases/download/v4.20.1/migrate.linux-amd64.tar.gz \
    | tar -xz -C /usr/local/bin
RUN chmod +x /usr/local/bin/migrate

COPY entrypoint.sh  /app/entrypoint.sh
RUN chmod +x  /app/entrypoint.sh

ENTRYPOINT ["/app/entrypoint.sh"]
