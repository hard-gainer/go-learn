# Gateway

Gateway на порту `8080` принимает HTTP-запросы к бюджетам, транзакциям и сводке расходов. Операции выполняет Ledger через gRPC.

## Запуск

Для запуска общего стенда используйте [инструкцию Docker Compose](../README.md#запуск-через-docker-compose). После запуска Ledger отдельно Gateway можно запустить из корня репозитория.

```bash
LEDGER_ADDR=localhost:50051 go -C gateway run .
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
