FROM golang:1.27.1-alpine AS builder

WORKDIR /src

COPY ledger/go.mod ledger/go.sum ./ledger/
COPY gateway/go.mod gateway/go.sum ./gateway/

WORKDIR /src/gateway
RUN go mod download

WORKDIR /src
COPY ledger ./ledger
COPY gateway ./gateway

WORKDIR /src/gateway
RUN CGO_ENABLED=0 go build -ldflags "-s -w" -o /out/gateway .

FROM alpine:latest

RUN apk add --no-cache wget

WORKDIR /app
COPY --from=builder /out/gateway /app/gateway

EXPOSE 8080
CMD ["/app/gateway"]
