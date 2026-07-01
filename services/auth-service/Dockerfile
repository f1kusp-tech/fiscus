FROM golang:1.23-alpine AS builder

WORKDIR /app

RUN apk add --no-cache git

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -o /auth-service ./services/auth-service/cmd/server

FROM alpine:3.20

RUN apk add --no-cache ca-certificates

WORKDIR /app

COPY --from=builder /auth-service /auth-service
COPY services/auth-service/migrations /app/migrations

ENV MIGRATIONS_PATH=/app/migrations

EXPOSE 8081

CMD ["/auth-service"]
