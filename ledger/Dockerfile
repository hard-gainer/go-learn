# syntax=docker/dockerfile:1
FROM golang:1.27-alpine3.24 AS builder
WORKDIR /src/ledger

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /out/ledger .

FROM golang:1.27-alpine3.24 AS goose-builder
RUN CGO_ENABLED=0 go install -tags='no_clickhouse no_libsql no_mssql no_mysql no_sqlite3 no_vertica no_ydb' github.com/pressly/goose/v3/cmd/goose@v3.30.1

FROM alpine:3.24 AS migrator
COPY --from=goose-builder /go/bin/goose /usr/local/bin/goose
COPY migrations /migrations
USER nobody
ENTRYPOINT ["goose", "-dir", "/migrations", "postgres", "postgres://db:5432"]
CMD ["up"]

FROM alpine:3.24 AS runner
WORKDIR /app
COPY --from=builder /out/ledger ./ledger
USER nobody
ENTRYPOINT ["/app/ledger"]
