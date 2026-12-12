# syntax=docker/dockerfile:1
FROM golang:1.27.1-alpine3.24 AS builder
WORKDIR /src/ledger

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /out/ledger .

FROM alpine:3.24 AS runner
WORKDIR /app
COPY --from=builder /out/ledger ./ledger
USER nobody
ENTRYPOINT ["/app/ledger"]
