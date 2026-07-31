FROM golang:1.25-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/cli-login-system ./cmd/cli-login-system

FROM alpine:3.21

RUN addgroup -S app && adduser -S app -G app

WORKDIR /app

COPY --from=builder /out/cli-login-system /app/cli-login-system

USER app

ENTRYPOINT ["/app/cli-login-system"]
