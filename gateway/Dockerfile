# syntax=docker/dockerfile:1
FROM golang:1.27.1-alpine3.24 AS builder
WORKDIR /src/gateway

COPY go.mod go.sum ./
COPY --from=ledger /go.mod /go.sum /src/ledger/
RUN go mod download

COPY . .
COPY --from=ledger /app /src/ledger/app
COPY --from=ledger /internal /src/ledger/internal
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /out/gateway .

FROM alpine:3.24 AS runner
WORKDIR /app
COPY --from=builder /out/gateway ./gateway
USER nobody
EXPOSE 8080
ENTRYPOINT ["/app/gateway"]
