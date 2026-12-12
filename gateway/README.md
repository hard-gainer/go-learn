# Gateway

Gateway на порту `8080` обслуживает бюджеты, транзакции и сводку расходов. Данные хранятся в PostgreSQL. Отдельный отчёт Ledger можно запустить на порту `8081` с кешем Redis.

## Запуск

Создайте базу `cashapp` командой `createdb -h localhost -U postgres cashapp` или при запуске контейнера с `POSTGRES_DB=cashapp`. Установите Goose по [инструкции Ledger](../ledger/README.md). Из корня репозитория выполните следующие команды.

```bash
export DATABASE_URL='postgres://postgres:postgres@localhost:5432/cashapp?sslmode=disable'
make migrate-up
go -C gateway run .
```

## Проверка через cURL

```bash
curl -i http://127.0.0.1:8080/ping

curl -i -X POST http://127.0.0.1:8080/api/budgets \
  -H 'Content-Type: application/json' \
  -d '{"category":"Еда","limit":500}'

curl -i -X POST http://127.0.0.1:8080/api/transactions \
  -H 'Content-Type: application/json' \
  -d '{"amount":450,"category":"Еда","description":"ланч","date":"2025-09-10"}'

curl -i http://127.0.0.1:8080/api/budgets
curl -i http://127.0.0.1:8080/api/transactions
curl -i 'http://127.0.0.1:8080/api/reports/summary?from=2025-09-01&to=2025-09-30'
```

При первом прогоне на пустой базе оба запроса `POST` вернут `201 Created`, а сводка вернёт `{"Еда":450}`. Повторная транзакция превысит лимит и вернёт `409 Conflict`. Настройка `REQUEST_TIMEOUT` и ответ `504` описаны в разделе [«Таймауты запросов»](../README.md#таймауты-запросов).

Проверка кешируемого отчёта на порту `8081` описана в [README Ledger](../ledger/README.md#запуск-и-проверка-отчёта).
