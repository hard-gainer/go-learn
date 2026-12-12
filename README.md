# Go Learn

Инструкции по запуску и проверке сервисов доступны в [Ledger](ledger/README.md) и [Gateway](gateway/README.md).

## Структура приложения

| Каталог | Ответственность |
| --- | --- |
| `ledger/internal/domain` | Бюджеты и транзакции, валидация сущностей, интерфейсы репозиториев |
| `ledger/internal/service` | Операции с бюджетами и транзакциями, проверка лимита, параллельный расчёт сводки и пакетный импорт |
| `ledger/internal/repository/pg` | SQL-запросы PostgreSQL и атомарные операции записи по категории |
| `ledger/app`, `ledger/internal/db` | Фабрика сервиса, настройки подключения из окружения и управление пулом PostgreSQL |
| `ledger/internal/rpc` | gRPC-сервер, преобразование сообщений и ошибок Ledger |
| `gateway/internal/api` | HTTP-маршруты, DTO, вызовы Ledger и преобразование gRPC-статусов |
| `proto/ledger/v1` | Общий контракт Protobuf для обоих сервисов |

Ledger запускает gRPC-сервер и подключается к PostgreSQL. Gateway проверяет доступность Ledger через gRPC Health при запуске и передаёт контекст HTTP-запроса в каждый RPC. `/ping` проверяет HTTP-сервер Gateway.

## Запуск через Docker Compose

Compose запускает PostgreSQL, Ledger и Gateway. Миграции Goose выполняются с хоста через опубликованный порт PostgreSQL. Внутри сети Compose Ledger подключается к `db:5432`, а Gateway обращается к `ledger:50051`.

Выполните из корня репозитория.

```bash
cp .env.example .env
GOBIN="$PWD/ledger/.bin" go install github.com/pressly/goose/v3/cmd/goose@v3.30.1
docker compose up -d --wait db
make migrate-up
make compose-up
docker compose ps
```

При запуске по шагам после `make migrate-up` можно сначала выполнить `docker compose up -d --build ledger`, затем `docker compose up -d --build --wait gateway`. `make logs` выводит логи всех трёх сервисов. `make compose-down` останавливает стенд и сохраняет том PostgreSQL.

```bash
curl -i http://localhost:8080/ping
curl -i http://localhost:8080/api/transactions
docker compose exec gateway wget -qO- http://localhost:8080/ping
```

Примеры записи данных и проверки сводки приведены в разделах [«Проверка через cURL»](#проверка-через-curl), [«Сводка расходов в Gateway»](#сводка-расходов-в-gateway) и [«Пакетный импорт транзакций»](#пакетный-импорт-транзакций).

## Переменные окружения

| Переменная | Назначение |
| --- | --- |
| `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB` | Пользователь, пароль и база в Compose, по умолчанию `postgres`, `postgres`, `cashcraft` |
| `POSTGRES_PORT` | Порт PostgreSQL на хосте, по умолчанию `5432` |
| `DATABASE_URL` | DSN с хоста для `make migrate-up` и `make migrate-down`, например `postgres://postgres:postgres@localhost:5432/cashcraft?sslmode=disable`. Ledger также читает его при локальном запуске |
| `LEDGER_DATABASE_URL` | Необязательный DSN для Ledger внутри Compose. По умолчанию Ledger собирает DSN из `DB_HOST=db` и настроек PostgreSQL |
| `LEDGER_PORT` | Порт gRPC в Ledger, по умолчанию `50051`. В Compose он доступен во внутренней сети |
| `LEDGER_ADDR` | Адрес Ledger для Gateway, `ledger:50051` в Compose и `localhost:50051` при локальном запуске |
| `GATEWAY_PORT` | Порт HTTP на хосте, по умолчанию `8080`. Внутри контейнера Gateway слушает `8080` |
| `REQUEST_TIMEOUT` | Таймаут HTTP-запроса и его RPC, по умолчанию `2s`. Проверка доступности Ledger при запуске Gateway ограничена 10 секундами |

Если меняете `POSTGRES_PORT`, обновите порт в `DATABASE_URL`. Если меняете `LEDGER_PORT`, укажите тот же порт в `LEDGER_ADDR`.

## Сборка и запуск вне Compose

`make build` собирает `bin/ledger` и `bin/gateway`. После миграций запустите Ledger с `DATABASE_URL`, затем запустите Gateway в другом терминале.

```bash
DATABASE_URL='postgres://postgres:postgres@localhost:5432/cashcraft?sslmode=disable' ./bin/ledger
LEDGER_ADDR=localhost:50051 ./bin/gateway
```

Образы можно собрать отдельно командой `docker build -t go-learn-gateway ./gateway` и `docker build -t go-learn-ledger ./ledger`.

## Генерация gRPC-кода

Установите `protoc` и Go-плагины. `make proto` генерирует локальные пакеты для обоих модулей из одного контракта. Готовые файлы входят в репозиторий. [Руководство gRPC для Go](https://grpc.io/docs/languages/go/quickstart/)

```bash
go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
export PATH="$PATH:$(go env GOPATH)/bin"
make proto
```

## Миграции PostgreSQL

Из корня репозитория установите Goose в локальный каталог Ledger. [Документация по установке Goose](https://pressly.github.io/goose/installation/)

```bash
GOBIN="$PWD/ledger/.bin" go install github.com/pressly/goose/v3/cmd/goose@v3.30.1
```

Запустите PostgreSQL локально или в Docker и создайте базу `cashapp`. Укажите её адрес в `DATABASE_URL`. Makefile объединяет два исходных SQL-файла во временный файл миграции Goose. [Документация по SQL-миграциям Goose](https://pressly.github.io/goose/documentation/annotations/)

```bash
export DATABASE_URL='postgres://postgres:postgres@localhost:5432/cashapp?sslmode=disable'
make migrate-up
```

Чтобы откатить миграцию, выполните команду в том же терминале. Откат удаляет обе таблицы вместе с данными.

```bash
make migrate-down
```

Применяйте миграции перед первым запуском Ledger и после каждого изменения схемы. CLI и кешируемый HTTP-отчёт Ledger используют ту же `DATABASE_URL`.

Если `DATABASE_URL` не задана, Ledger собирает адрес из `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASS` и `DB_NAME`. Значения по умолчанию для локальной разработки — `localhost`, `5432`, `postgres`, `postgres` и `cashapp` соответственно, с `sslmode=disable`.

## Redis и отчёт Ledger

Запустите Redis, например в Docker. Ledger читает `REDIS_ADDR` (по умолчанию `localhost:6379`), `REDIS_DB` (по умолчанию `0`) и необязательный `REDIS_PASSWORD`.

```bash
docker run -d --name cashcraft-redis -p 127.0.0.1:6379:6379 redis:7-alpine
go -C ledger run . -from 2025-09-01 -to 2025-09-30
```

Ledger выводит JSON-массив с суммой расходов по каждой категории. Обе даты входят в отчёт. Сводка хранится в Redis 30 секунд по ключу `report:summary:<from>:<to>`. При недоступности Redis Ledger строит отчёт напрямую из PostgreSQL.

Чтобы запросить тот же отчёт по HTTP, запустите `go -C ledger run . -listen 127.0.0.1:8081`. Примеры двух запросов и проверка заголовка `X-Cache` приведены в [README Ledger](ledger/README.md#запуск-и-проверка-отчёта).

## Тесты и покрытие

Из корня репозитория запустите тесты обоих модулей. Для интеграционных тестов задайте `TEST_DATABASE_URL` с адресом тестовой базы PostgreSQL. Тесты создают и удаляют отдельную схему для каждого сценария. Для проверки кеша также задайте `TEST_REDIS_ADDR` с адресом тестового Redis и при необходимости `REDIS_DB` и `REDIS_PASSWORD`. Без этих адресов соответствующие тесты пропускаются. Флаг `-v` показывает отдельные сценарии.

```bash
make test
```

Чтобы получить общий профиль покрытия и HTML-отчёт, выполните из корня репозитория следующее.

```bash
(
  coverage_workspace=$(mktemp -d) &&
  GOWORK=off go -C "$coverage_workspace" work init "$PWD/gateway" "$PWD/ledger" &&
  export GOWORK="$coverage_workspace/go.work" &&
  go test ./gateway/... ./ledger/... -cover \
    -coverpkg=./gateway,./gateway/internal/api,./ledger,./ledger/app,./ledger/internal/domain,./ledger/internal/service,./ledger/internal/repository/pg,./ledger/internal/db,./ledger/internal/cache,./ledger/internal/report,./ledger/internal/rpc \
    -coverprofile=cover.out &&
  go tool cover -func=cover.out &&
  go tool cover -html=cover.out -o cover.html
)
```

Итоговый процент указан в строке `total`. Откройте `cover.html` в браузере для просмотра покрытия по файлам.

## Эндпоинты

| Метод и путь | Результат |
| --- | --- |
| `GET /ping` | `200 OK` и JSON-строка `"pong"` |
| `GET /api/transactions` | `200 OK` и массив транзакций от новых дат к старым. Для одной даты первыми идут записи с большим `id` |
| `POST /api/transactions` | `201 Created` и созданная транзакция с `id` |
| `POST /api/transactions/bulk` | `200 OK` и итог импорта с количеством принятых и отклонённых записей |
| `GET /api/budgets` | `200 OK` и массив бюджетов по категориям |
| `POST /api/budgets` | `201 Created` и сохранённый бюджет. Для существующей категории запрос заменяет лимит |
| `PUT /api/budgets/{category}` | Зарезервированный маршрут, который возвращает `501 Not Implemented` |
| `GET /api/reports/summary?from=YYYY-MM-DD&to=YYYY-MM-DD` | `200 OK` и объект с суммами расходов по категориям за период |

Ответы API имеют заголовок `Content-Type: application/json; charset=utf-8`. Ошибки запроса возвращаются в формате `{"error":"описание"}`. Для одиночных операций ошибка валидации даёт `400 Bad Request`, превышение бюджета даёт `409 Conflict`, внутренняя ошибка даёт `500 Internal Server Error`.

Gateway преобразует `InvalidArgument` в `400`, `FailedPrecondition` и `Aborted` в `409`, `DeadlineExceeded` в `504`. Остальные ошибки RPC дают `500`.

## Сводка расходов в Gateway

Обе даты обязательны и входят в период. Пустой период возвращает `{}`. Некорректная дата или `from` позже `to` дают `400 Bad Request` с описанием ошибки.

```bash
curl -i 'http://localhost:8080/api/reports/summary?from=2025-09-01&to=2025-09-30'
```

```json
{"Еда": 450, "Транспорт": 789}
```

Ledger считает суммы по категориям параллельно и каждые 400 мс пишет в лог `report summary in progress`, пока идёт расчёт.

## Таймауты запросов

Gateway даёт каждому запросу 2 секунды. Положительную длительность можно задать переменной `REQUEST_TIMEOUT` при запуске, например `REQUEST_TIMEOUT=50ms go -C gateway run .`. При превышении таймаута Gateway возвращает `504 Gateway Timeout` с телом `{"error":"request timed out or was canceled"}`. Контекст запроса отменяет расчёт и SQL-запросы. В логе Ledger при отмене сводки появляются `report summary heartbeat stopped` и `report summary canceled`.

## Проверка через cURL

В другом терминале проверьте, что Gateway отвечает.

```bash
curl -i http://localhost:8080/ping
```

Установите бюджет для категории «Еда» и запросите список бюджетов.

```bash
curl -i -X POST http://localhost:8080/api/budgets \
  -H 'Content-Type: application/json' \
  -d '{"category":"Еда","limit":500}'

curl -i http://localhost:8080/api/budgets
```

Создайте транзакцию и запросите список. Поле `date` принимает дату `YYYY-MM-DD` или метку времени в формате RFC 3339. Дата без времени возвращается как полночь UTC в формате RFC 3339. Укажите одну и ту же категорию в бюджете и транзакции, чтобы применился заданный лимит.

```bash
curl -i -X POST http://localhost:8080/api/transactions \
  -H 'Content-Type: application/json' \
  -d '{"amount":450,"category":"Еда","description":"ланч","date":"2025-09-10"}'

curl -i http://localhost:8080/api/transactions
```

Повторите запрос на создание транзакции. При лимите 500 две транзакции по 450 превышают бюджет, поэтому повторный запрос вернёт `409 Conflict` с телом `{"error":"budget exceeded"}`.

## Пакетный импорт транзакций

`POST /api/transactions/bulk` принимает JSON-массив объектов в формате `POST /api/transactions`. Параметр `workers` задаёт число воркеров на запрос. По умолчанию их четыре, допустимы целые числа от 1 до 32. Если `workers` задан неверно или тело запроса не является корректным JSON-массивом, Gateway возвращает `400 Bad Request`.

Ответ `200 OK` содержит `accepted`, `rejected` и массив `errors` с причинами отказа отдельных элементов. Индексы ошибок соответствуют позициям во входном массиве и считаются с нуля. Порядок обработки может отличаться от порядка в массиве. Каждая транзакция проходит обычную проверку бюджета.

```bash
curl -i http://localhost:8080/api/budgets \
  -H 'Content-Type: application/json' \
  -d '{"category":"Импорт","limit":500}'

curl -i 'http://localhost:8080/api/transactions/bulk?workers=4' \
  -H 'Content-Type: application/json' \
  -d '[
    {"amount":450,"category":"Импорт","description":"ланч","date":"2025-09-10"},
    {"amount":600,"category":"Импорт","description":"ужин","date":"2025-09-10"}
  ]'
```

На пустой категории с лимитом 500 результат будет таким.

```json
{"accepted":1,"rejected":1,"errors":[{"index":1,"error":"budget exceeded"}]}
```

При отмене или превышении `REQUEST_TIMEOUT` Gateway возвращает `504 Gateway Timeout` с телом `{"error":"request timed out or was canceled"}`. Уже сохранённые транзакции остаются в базе.
