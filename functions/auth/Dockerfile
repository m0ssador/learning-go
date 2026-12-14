FROM golang:1.27.1-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -ldflags "-s -w" -o /out/auth ./cmd/server

FROM alpine:latest

WORKDIR /app
COPY --from=builder /out/auth /app/auth

EXPOSE 50052
ENTRYPOINT ["/app/auth"]
