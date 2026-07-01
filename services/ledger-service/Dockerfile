FROM golang:1.23-alpine AS builder

WORKDIR /app

RUN apk add --no-cache git

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -o /ledger-service ./services/ledger-service/cmd/server

FROM alpine:3.20

RUN apk add --no-cache ca-certificates

WORKDIR /app

COPY --from=builder /ledger-service /ledger-service
COPY services/ledger-service/migrations /app/migrations

ENV MIGRATIONS_PATH=/app/migrations

EXPOSE 8083

CMD ["/ledger-service"]
