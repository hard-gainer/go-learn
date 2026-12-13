# Система аналитики личных трат

Сервис хранит расходы и бюджеты по категориям, отклоняет расходы сверх лимита и строит отчёты за выбранный период. Пользователь работает с Google Таблицей или HTTP API.

## Архитектура

```mermaid
flowchart LR
    Sheet["Google Таблица / Apps Script"] -->|HTTPS и JWT| Gateway
    Client["HTTP-клиент"] --> Gateway
    Gateway -->|gRPC| Auth
    Gateway -->|gRPC| Ledger
    Auth --> PG[(PostgreSQL)]
    Ledger --> PG
    Ledger --> Redis[(Redis)]
```

- **Gateway** принимает HTTP, проверяет Bearer JWT, передаёт идентификатор пользователя в Ledger и преобразует gRPC-статусы в HTTP.
- **Auth** регистрирует пользователей, сверяет пароли с хешами Argon2id и выдаёт JWT с ограниченным сроком действия.
- **Ledger** отделяет доменные модели и правила (`internal/domain`, `internal/service`) от gRPC, PostgreSQL и Redis. Каждая операция учитывает владельца данных. Проверка лимита и запись расхода выполняются в одной транзакции PostgreSQL.
- **PostgreSQL** хранит аккаунты, бюджеты и расходы. Сервис `migrate` применяет миграции Goose до старта Auth и Ledger. Том базы сохраняется при остановке Compose.
- **Redis** хранит отчёт по пользователю, периоду и версии данных. Ответы содержат `X-Cache: MISS`, `HIT` или `BYPASS`. После записи используется новая версия ключа. Предыдущая версия удаляется по TTL.

## Локальный запуск

Нужны Docker с Compose v2 и OpenSSL. Следующие команды создадут `.env` для нового экземпляра и запустят сервисы.

```bash
cp .env.example .env
printf 'JWT_SECRET=%s\nPOSTGRES_PASSWORD=%s\n' "$(openssl rand -hex 32)" "$(openssl rand -hex 24)" >> .env
make compose-up
curl -fsS http://localhost:8080/ping
```

`GET /ping` возвращает `"pong"`. Локальный Gateway доступен на `127.0.0.1:8080`. Порт PostgreSQL доступен с той же машины для административных задач и тестов. Auth, Ledger и Redis используют сеть Compose.

| Переменная | Назначение |
| --- | --- |
| `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB`, `POSTGRES_PORT` | Настройки PostgreSQL и локальный порт |
| `JWT_SECRET` | Секрет подписи, минимум 32 байта. Используется Auth и Gateway |
| `JWT_TTL` | Срок жизни токена, по умолчанию `1h` |
| `REQUEST_TIMEOUT` | Таймаут Gateway, по умолчанию `10s` |
| `REPORT_CACHE_TTL`, `REDIS_DB` | TTL отчёта (по умолчанию `30s`) и номер базы Redis |
| `GATEWAY_PORT`, `LEDGER_PORT`, `AUTH_PORT` | Локальный HTTP-порт и внутренние gRPC-порты |

```bash
docker compose ps --all
docker compose logs migrate
make logs
make compose-down
```

При обновлении прежней версии проекта миграция сохраняет расходы и бюджеты без владельца под UUID `00000000-0000-0000-0000-000000000000`. Эти записи можно передать нужному существующему аккаунту административной миграцией PostgreSQL. UUID аккаунта возвращается при регистрации. Перед переносом проверьте совпадения категорий бюджетов и обновите версию отчёта владельца в `report_revisions` в той же транзакции.

## Публичный HTTPS для Google Таблиц

```bash
docker compose --profile public up -d tunnel
docker compose logs tunnel
```

Возьмите из лога адрес `https://…trycloudflare.com` и проверьте `GET /ping` через него. Временный адрес действует, пока работает контейнер туннеля. После пересоздания туннеля введите новый адрес в диалоге входа таблицы. Для постоянного URL направьте свой HTTPS-домен на Gateway через обратный прокси или именованный Cloudflare Tunnel. [Cloudflare Quick Tunnels](https://developers.cloudflare.com/tunnel/get-started/quick-tunnels/)

Остановить публикацию можно командой `docker compose --profile public stop tunnel`.

## HTTP API

Пути `/api/*` принимают `Authorization: Bearer <access_token>`. Для регистрации, входа и проверки `/ping` токен не нужен. Ошибки API приходят как JSON `{"error":"сообщение"}`.

| Метод и путь | Результат |
| --- | --- |
| `GET /ping` | Проверка доступности, 200 |
| `POST /auth/register` | Аккаунт и токен, 201 |
| `POST /auth/login` | Новый токен, 200. Неверные данные дают 401 |
| `POST /api/budgets` | Установка или обновление лимита категории, 201 |
| `GET /api/budgets` | Список бюджетов, 200 |
| `PUT /api/budgets/{category}` | Установка лимита по категории из пути, 200 |
| `POST /api/transactions` | Расход, 201. Превышение лимита даёт 409, расход не сохраняется |
| `GET /api/transactions` | Расходы по убыванию даты и ID, 200 |
| `POST /api/transactions/import.csv` | Построчный импорт CSV и сводка, 200 |
| `POST /api/transactions/bulk?workers=4` | Импорт массива JSON и сводка, 200 |
| `GET /api/transactions/export.csv` | CSV текущего пользователя, 200 |
| `GET /api/reports/summary?from=YYYY-MM-DD&to=YYYY-MM-DD` | Расходы, бюджеты, проценты и общий итог, 200 |

### Авторизация и работа с данными

```bash
BASE=http://localhost:8080

curl -fsS "$BASE/auth/register" -H 'Content-Type: application/json' \
  -d '{"email":"student@example.com","password":"Example-local-only-123"}'

TOKEN=$(curl -fsS "$BASE/auth/login" -H 'Content-Type: application/json' \
  -d '{"email":"student@example.com","password":"Example-local-only-123"}' \
  | python3 -c 'import json,sys; print(json.load(sys.stdin)["access_token"])')

curl -fsS "$BASE/api/budgets" -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' -d '{"category":"Продукты","limit":5000}'

curl -fsS "$BASE/api/transactions" -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"amount":450.50,"category":"Продукты","description":"Обед","date":"2026-12-13","request_id":"example-expense-1"}'

curl -fsS "$BASE/api/budgets" -H "Authorization: Bearer $TOKEN"
curl -fsS "$BASE/api/transactions" -H "Authorization: Bearer $TOKEN"

for attempt in 1 2; do
  curl -fsSi "$BASE/api/reports/summary?from=2026-12-01&to=2026-12-31" \
    -H "Authorization: Bearer $TOKEN"
done
```

Ведите расходы и лимиты в одной валюте. Суммы округляются до двух десятичных знаков при записи. Категории чувствительны к регистру. Бюджет задаёт общий лимит по категории без календарного сброса. Отчёт вычисляет, какую долю этого лимита занимают расходы выбранного периода. Границы периода включены. Для категории без бюджета поля `budget` и `budget_used_percent` равны `null`, а в категорию с бюджетом и без расходов попадает нулевая сумма.

`request_id` необязателен. Повтор с тем же идентификатором и теми же данными возвращает ранее созданную транзакцию. Повтор с изменёнными данными даёт `409`. Для новой траты используйте новый идентификатор.

### CSV

Сохраните таблицу в UTF-8 с запятой в качестве разделителя. Заголовок должен содержать `amount,category,description,date`, порядок столбцов свободный. Подойдёт такой файл.

```csv
amount,category,description,date
125.50,Транспорт,"Метро, билет",2026-12-13
90,Продукты,Фрукты,2026-12-13
```

```bash
curl -fsS "$BASE/api/transactions/import.csv" -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: text/csv' --data-binary @expenses.csv

curl -fsS "$BASE/api/transactions/export.csv" -H "Authorization: Bearer $TOKEN" \
  -o transactions.csv
```

Размер запроса до 2 МиБ, до 2000 CSV-записей. Импорт возвращает `accepted`, `rejected` и массив `errors` с номером строки файла и причиной ошибки. Валидные записи проходят проверку бюджета и записываются независимо. Повтор загрузки CSV создаёт новые записи. При пакетном JSON-импорте нумерация элементов в `errors[].index` начинается с нуля, а количество работников задаётся от 1 до 32.

## Google Таблицы

1. Создайте личную Google Таблицу и откройте **Расширения → Apps Script**. Перенесите [Code.gs](sheets/Code.gs) в файл скрипта. Создайте HTML-файл `Auth` и вставьте [Auth.html](sheets/Auth.html).
2. В настройках Apps Script включите отображение манифеста. Скопируйте [appsscript.json](sheets/appsscript.json), сохраните проект и обновите вкладку таблицы.
3. Откройте **Личные траты → Настроить таблицу** и разрешите доступ. Скрипт создаст листы **Транзакции**, **Бюджеты** и **Отчёт**.
4. В меню **Личные траты → Войти или зарегистрироваться** укажите публичный HTTPS-адрес Gateway, почту и пароль. Пароль используется только для входа. JWT хранится в пользовательских свойствах Apps Script. После истечения срока действия токена войдите снова.
5. Выберите **Личные траты → Включить отправку по флажку** и подтвердите разрешения. Заполните строку на листе **Транзакции** или **Бюджеты**, затем поставьте флажок **Отправить**. Статус появится в той же строке. Также можно выделить строки и выбрать **Отправить выбранные строки**.
6. На листе **Отчёт** задайте начало и конец периода в `A2:B2`. Выберите **Личные траты → Обновить отчёт**. Лист заполнится расходами по категориям, лимитами, процентами и общим итогом.

Один файл предназначен для одного пользователя. Установленный триггер выполняется от имени создателя, поэтому доступ на редактирование таблицы следует оставлять у владельца. [Устанавливаемые триггеры Apps Script](https://developers.google.com/apps-script/guides/triggers/installable)

## Тесты, покрытие и генерация кода

```bash
make test
make race
make coverage
go tool cover -func=cover.out
python3 scripts/smoke.py
```

`scripts/smoke.py` создаёт тестовые аккаунты в работающем стеке и проверяет авторизацию, изоляцию данных, бюджетный конфликт, идемпотентность, `MISS/HIT`, CSV и отчёт. Для другого экземпляра задайте `GATEWAY_URL`.

Go-тесты с PostgreSQL используют отдельную временную схему при наличии `TEST_DATABASE_URL`. Для Redis также укажите `TEST_REDIS_ADDR` и при необходимости `REDIS_PASSWORD`, `REDIS_DB`. Без этих настроек соответствующие интеграционные тесты пропускаются.

Для изменений в `proto/` установите `protoc`, `protoc-gen-go@v1.36.12` и `protoc-gen-go-grpc@v1.6.1`, затем запустите `make proto`. Команда `make build` собирает Go-сервисы в `bin/`.
