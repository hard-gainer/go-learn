# Go Learn

Инструкции по запуску и проверке сервисов доступны в [Ledger](ledger/README.md) и [Gateway](gateway/README.md).

## Структура приложения

| Каталог | Ответственность |
| --- | --- |
| `ledger/internal/domain` | Бюджеты и транзакции, валидация сущностей, интерфейсы репозиториев |
| `ledger/internal/service` | Операции с бюджетами и транзакциями, проверка лимита, параллельный расчёт сводки и пакетный импорт |
| `ledger/internal/repository/pg` | SQL-запросы PostgreSQL и атомарные операции записи по категории |
| `ledger/app`, `ledger/internal/db` | Фабрика сервиса, настройки подключения из окружения и управление пулом PostgreSQL |
| `gateway/internal/api` | HTTP-маршруты, DTO и преобразование ошибок сервиса в ответы API |

При старте Gateway вызывает `ledger/app.New(ctx)`. Фабрика проверяет подключение через `PingContext`, собирает репозитории и возвращает `Service`, функцию закрытия пула и ошибку. Gateway передаёт сервис HTTP-обработчикам и откладывает вызов функции закрытия через `defer`. Миграции применяются отдельно перед запуском.

## Запуск через Docker Compose

Compose запускает Gateway и PostgreSQL. Gateway использует Ledger как Go-модуль. Дополнительный контекст сборки `ledger` передаёт его исходники для локальной зависимости `replace ledger => ../ledger`. Образ Ledger можно собрать отдельно.

Выполните из корня репозитория.

1. Запустите PostgreSQL и дождитесь статуса `healthy`.

   ```bash
   docker compose up -d --wait db
   docker compose ps
   ```

2. Установите Goose и примените миграции с хоста через опубликованный порт PostgreSQL. Контейнер Gateway подключается к той же базе `cashcraft` по имени `db`.

   ```bash
   GOBIN="$PWD/ledger/.bin" go install github.com/pressly/goose/v3/cmd/goose@v3.30.1
   DATABASE_URL='postgres://postgres:postgres@localhost:5432/cashcraft?sslmode=disable' make migrate-up
   ```

3. Соберите и запустите Gateway.

   ```bash
   docker compose up -d --build --wait gateway
   docker compose ps
   ```

4. Проверьте `/ping` внутри контейнера и с хоста. Оба запроса возвращают `"pong"`.

   ```bash
   docker compose exec gateway wget -qO- http://localhost:8080/ping
   curl -i http://localhost:8080/ping
   ```

   Для остальных маршрутов используйте примеры запросов к [бюджетам и транзакциям](#проверка-через-curl), [сводке расходов](#сводка-расходов-в-gateway) и [пакетному импорту](#пакетный-импорт-транзакций).

### Сборка образов вручную

```bash
docker build --build-context ledger=./ledger -t go-learn-gateway ./gateway
docker build -t go-learn-ledger ./ledger
```

Чтобы проверить образ Gateway через `docker run`, оставьте PostgreSQL из Compose запущенным и примените миграции по шагам выше. Освободите порт `8080`, остановив Compose-сервис `gateway`, если он уже запущен.

```bash
docker compose stop gateway
docker run --rm --network go-learn_default -p 8080:8080 \
  -e DATABASE_URL='postgres://postgres:postgres@db:5432/cashcraft?sslmode=disable' \
  go-learn-gateway
```

В другом терминале выполните `curl -i http://localhost:8080/ping`.

## Запуск Gateway

Выполните из корня репозитория.

```bash
go -C gateway run .
```

Gateway слушает порт `8080` и хранит бюджеты и транзакции в PostgreSQL. Примените миграции перед запуском. В новой базе бюджеты создаются через `POST /api/budgets`.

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

Применяйте миграции перед первым запуском и после каждого изменения схемы. После успешного `make migrate-up` запустите Gateway из того же терминала, чтобы он получил `DATABASE_URL`.

```bash
go -C gateway run .
```

Отдельный процесс Ledger для CLI и кешируемого HTTP-отчёта использует ту же `DATABASE_URL`.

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
go -C ledger test -v ./...
go -C gateway test -v ./...
```

Покрытие операторов в Gateway и Ledger с тестовыми PostgreSQL и Redis составляет **78,5%**. Чтобы получить общий профиль покрытия и HTML-отчёт, выполните из корня репозитория следующее.

```bash
(
  coverage_workspace=$(mktemp -d) &&
  GOWORK=off go -C "$coverage_workspace" work init "$PWD/gateway" "$PWD/ledger" &&
  export GOWORK="$coverage_workspace/go.work" &&
  go test ./gateway/... ./ledger/... -cover \
    -coverpkg=./gateway,./gateway/internal/api,./ledger,./ledger/app,./ledger/internal/domain,./ledger/internal/service,./ledger/internal/repository/pg,./ledger/internal/db,./ledger/internal/cache,./ledger/internal/report \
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
