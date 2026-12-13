# syntax=docker/dockerfile:1
FROM golang:1.27-alpine3.24 AS builder
WORKDIR /src/auth

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /out/auth .

FROM alpine:3.24
WORKDIR /app
COPY --from=builder /out/auth ./auth
USER nobody
ENTRYPOINT ["/app/auth"]
