FROM golang:1.27.1-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -ldflags "-s -w" -o /out/gateway .

FROM alpine:latest

RUN apk add --no-cache wget

WORKDIR /app
COPY --from=builder /out/gateway /app/gateway

EXPOSE 8080
CMD ["/app/gateway"]
