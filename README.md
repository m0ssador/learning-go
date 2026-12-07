# learning-go

Gateway отдаёт HTTP API поверх Ledger. Бюджеты и расходы лежат в PostgreSQL. Список бюджетов кэшируется в Redis на 30 секунд. Сводка за период считается параллельно, отдельной горутиной на категорию.

## Слои

Зависимости направлены к домену.

`functions/ledger/internal/domain` хранит `Budget`, `Transaction` и их `Validate`. Там же интерфейсы репозиториев: бюджет сохраняется, читается по категории и списком; расход добавляется, читается списком, суммируется по категории и собирается в сводку за период. Этот пакет не импортирует SQL и HTTP.

`functions/ledger/internal/repository/pg` выполняет эти операции в PostgreSQL. `internal/repository/cached` кэширует список бюджетов в Redis на 30 секунд и удаляет ключ `budgets:all` после сохранения бюджета.

`functions/ledger/service` проверяет сущность и правило бюджета. Если для категории есть лимит и текущая сумма вместе с новой транзакцией больше лимита, `AddTransaction` возвращает `budget exceeded` и запись не создаётся. К базе сервис обращается только через интерфейсы домена.

`app.New(ctx)` в `functions/ledger/app` читает `DATABASE_URL` или `DB_*`, открывает PostgreSQL, вызывает `PingContext`, подключает Redis, собирает репозитории и возвращает сервис, `closeFn` и ошибку. Миграции фабрика не запускает.

Пакеты `service` и `app` лежат вне `internal`, их вызывает процесс Ledger.

Контракт между процессами — `proto/ledger/v1/ledger.proto`, пакет `ledger.v1`. Сообщения повторяют домен: `Transaction` (`id`, `amount`, `category`, `description`, `date`), `Budget` (`category`, `limit`, `period`). Сервис `LedgerService`: `AddTransaction`, `ListTransactions`, `SetBudget`, `ListBudgets`, `GetReportSummary`. Пакетный импорт — отдельный метод `ImportTransactions`, чтобы конвейер воркеров остался в Ledger. Код генерируется в оба модуля, каждый импортирует свой пакет `ledger/v1`:

```text
make proto
```

`make proto` вызывает:

```text
protoc -I ./proto \
  --go_out=./functions/ledger --go_opt=paths=source_relative \
  --go-grpc_out=./functions/ledger --go-grpc_opt=paths=source_relative \
  proto/ledger/v1/ledger.proto
protoc -I ./proto \
  --go_out=./functions/gateway --go_opt=paths=source_relative \
  --go-grpc_out=./functions/gateway --go-grpc_opt=paths=source_relative \
  proto/ledger/v1/ledger.proto
```

Плагины: `go install google.golang.org/protobuf/cmd/protoc-gen-go@latest` и `go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest`.

Ledger (`functions/ledger/cmd/server`) вызывает `app.New`, поднимает gRPC на `LEDGER_LISTEN_ADDR`, по умолчанию `:50051` (`0.0.0.0:50051`). Ошибки: невалидные данные — `InvalidArgument`, превышение бюджета — `FailedPrecondition` с текстом `budget exceeded`, обрыв по времени — `DeadlineExceeded`, прочее — `Internal`.

Gateway при старте создаёт клиент `grpc.NewClient` на `LEDGER_ADDR` (в Compose `ledger:50051`, локально `localhost:50051`) и пишет в лог `gRPC-клиент Ledger: …`. HTTP-обработчики собирают запрос из DTO и передают `r.Context()` с таймаутом middleware. Коды: `InvalidArgument` → 400, `FailedPrecondition` и `Aborted` → 409 `budget exceeded`, `DeadlineExceeded` → 504 `request timeout`, прочие → 500. Gateway не импортирует `ledger/app`, `ledger/service`, `database/sql`, `pgx` и `repository`. `GET /ping` остаётся в Gateway.

## База и Redis

База по умолчанию — `cashapp`. Строка подключения берётся из `DATABASE_URL`. Если её нет, Ledger собирает её из `DB_HOST` (`localhost`), `DB_PORT` (`5432`), `DB_USER` (`postgres`), `DB_PASS` (`postgres`) и `DB_NAME` (`cashapp`), с `sslmode=disable`.

Redis: `REDIS_ADDR` (`localhost:6379`), `REDIS_DB` (`0`), `REDIS_PASSWORD` (пусто).

Миграции Goose лежат в `functions/ledger/migrations`. Команды запускаются из `functions/ledger`:

```powershell
goose -dir ./migrations postgres $env:DATABASE_URL up
goose -dir ./migrations postgres $env:DATABASE_URL down
```

Пул соединений Ledger: `SetMaxOpenConns(10)`, `SetMaxIdleConns(5)`, `SetConnMaxLifetime(30 * time.Minute)`.

На этой машине порт 5432 занят локальным PostgreSQL, Compose публикует базу на `127.0.0.1:5434`. Redis внутри сети Compose — `redis:6379`, наружу порт не публикуется.

Переменные:

- `DATABASE_URL` — DSN для Goose на хосте, в `.env.example` это `127.0.0.1:5434`;
- `COMPOSE_DATABASE_URL` — DSN процесса Ledger в сети Compose, хост `db`, порт `5432`;
- `REDIS_ADDR` — для контейнера Ledger `redis:6379`;
- `LEDGER_ADDR` — адрес, куда звонит Gateway (`ledger:50051` в Compose, `localhost:50051` при локальном `go run`);
- `LEDGER_LISTEN_ADDR` — адрес прослушивания gRPC, по умолчанию `:50051`;
- `GATEWAY_PORT` — публикация HTTP, по умолчанию `8080`;
- `DB_PUBLISH_PORT` — публикация Postgres, по умолчанию `5434`;
- `REQUEST_TIMEOUT` — таймаут маршрутов `/api`, по умолчанию `2s`;
- `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB`.

`docker-compose.yml` подставляет эти переменные из `.env`, для каждой есть значение по умолчанию.

## Запуск

```powershell
cp .env.example .env
make migrate-up
make compose-up
curl.exe http://127.0.0.1:8080/ping
curl.exe http://127.0.0.1:8080/api/transactions
```

`make migrate-up` читает `DATABASE_URL` из `.env` и гоняет Goose по `functions/ledger/migrations`. База к этому моменту должна слушать опубликованный порт: `docker compose up -d db`, дождаться `healthy`, затем `make migrate-up`, затем `make compose-up`. `make compose-up` собирает и поднимает `db`, `redis`, `ledger` и `gateway`.

Остальные цели `Makefile`: `make build` (бинари в `bin/`), `make test` (`go test ./...` в каждом модуле), `make migrate-down`, `make compose-down`, `make logs` (поток `gateway` и `db`), `make proto`.

Gateway слушает `:8080`. Ответы `/api` приходят с заголовком `Content-Type: application/json; charset=utf-8`. Ошибка имеет вид `{"error":"..."}`:

- `400` — неверный JSON, данные не прошли `Validate`, у отчёта неверные даты или у пакетного импорта неверный `workers`;
- `409` — сумма по категории превышает лимит, тело `{"error":"budget exceeded"}`;
- `504` — запрос не уложился в таймаут, тело `{"error":"request timeout"}`;
- `500` — прочая внутренняя ошибка, в том числе сбой базы.

`GET /ping` по-прежнему отвечает текстом `pong`.

Отдельный сценарий Ledger, из каталога `functions/ledger`:

```powershell
go run ./cmd/ledger
```

Он тоже подключается к PostgreSQL и Redis и читает `budgets.json`.

## Эндпоинты

`POST /api/transactions` создаёт транзакцию. Тело: `amount`, `category`, `description`, `date` в формате `YYYY-MM-DD`. Успех: `201` и созданная транзакция, включая `id`.

`GET /api/transactions` возвращает массив транзакций и `200`. Если записей нет, тело равно `[]`.

`POST /api/transactions/bulk` принимает JSON-массив транзакций в том же формате, что и одиночный `POST /api/transactions`: `amount`, `category`, `description`, `date`. Ledger разбирает массив конвейером. Задания идут в канал `jobs`, их читают N воркеров. Каждый воркер вызывает `AddTransaction`: проверка полей, лимит категории и запись в базу. Итог каждой позиции уходит в канал `results`. Канал `jobs` закрывается после отправки всех заданий. Канал `results` закрывается, когда `sync.WaitGroup` дождётся всех воркеров. Отдельная горутина-коллектор читает `results` и собирает сводку. Счётчики `accepted` и `rejected` увеличиваются через `atomic`. Список ошибок дописывает только коллектор. Число воркеров задаётся query-параметром `workers`. Если параметра нет, берётся `DefaultImportWorkers` — 4. `workers` меньше 1 или не число дают `400` и `{"error":"invalid workers"}`.

Успех импорта — `200`, даже если часть элементов отклонена:

```json
{"accepted":1,"rejected":2,"errors":[{"index":1,"error":"transaction amount must not be zero"},{"index":2,"error":"budget exceeded"}]}
```

`index` — позиция в исходном массиве, с нуля. Отклонённая транзакция в базу не пишется. Если запрос оборван по таймауту или клиент отменил его, ответ тот же, что у остальных маршрутов `/api`: `504` и `{"error":"request timeout"}`. Воркеры на `ctx.Done()` прекращают брать новые задания.

`POST /api/budgets` создаёт или обновляет бюджет категории. Тело: `category`, `limit`. Успех: `201` и бюджет.

`GET /api/budgets` возвращает массив бюджетов и `200`. Если записей нет, тело равно `[]`.

`GET /api/reports/summary?from=YYYY-MM-DD&to=YYYY-MM-DD` возвращает `200` и объект сумм по категориям, например `{"еда":450,"транспорт":89}`. Даты включительно. Если расходов за период нет, тело равно `{}`. Ledger берёт категории за период и считает сумму каждой в отдельной горутине. Пока расчёт идёт, раз в 400 мс в журнал пишется `идёт расчёт отчёта`. По окончании пишется `расчёт отчёта завершён`, при отмене контекста — `расчёт отчёта остановлен`.

Каждый запрос пишется в консоль сервера: метод, путь и длительность.

## Примеры

Задать бюджет категории «еда»:

```shell
curl -X POST http://localhost:8080/api/budgets \
-H "Content-Type: application/json" \
-d '{"category":"еда","limit":5000}'
```

Создать транзакцию:

```shell
curl -X POST http://localhost:8080/api/transactions \
-H "Content-Type: application/json" \
-d '{"amount":450,"category":"еда","description":"ланч","date":"2025-09-10"}'
```

Пакетный импорт, два воркера. Вторая транзакция с нулевой суммой отклоняется, третья не проходит лимит:

```shell
curl -X POST "http://localhost:8080/api/transactions/bulk?workers=2" \
-H "Content-Type: application/json" \
-d '[{"amount":100,"category":"еда","description":"хлеб","date":"2025-09-10"},{"amount":0,"category":"еда","description":"пусто","date":"2025-09-10"},{"amount":6000,"category":"еда","description":"сверх","date":"2025-09-11"}]'
```

Список транзакций:

```shell
curl http://localhost:8080/api/transactions
```

Список бюджетов:

```shell
curl http://localhost:8080/api/budgets
```

Сводка за сентябрь:

```shell
curl "http://localhost:8080/api/reports/summary?from=2025-09-01&to=2025-09-30"
```

Пример ответа, если за сентябрь есть только обед на 450:

```json
{"еда":450}
```

## Таймауты запросов

На все маршруты `/api` вешается middleware `RequestTimeout`. По умолчанию лимит `2s`, константа `DefaultRequestTimeout`. Другое значение задаётся переменной `REQUEST_TIMEOUT` в формате Go (`50ms`, `1s`, `2s`). Пустое или неразобранное значение оставляет 2 секунды. При старте Gateway пишет выбранный лимит в журнал.

Middleware кладёт `context.WithTimeout` в запрос. Ledger передаёт этот контекст в `QueryContext` и `ExecContext`. Если время вышло или клиент оборвал соединение, API отвечает `504` и `{"error":"request timeout"}`. Тикер расчёта при этом останавливается.

В PowerShell те же запросы вызываются через `curl.exe`. Продолжение строки — обратная кавычка, а не `\`. На этой машине проверка шла на `127.0.0.1:8080`: адрес `0.0.0.0:8080` занимал Docker.

## Docker

`functions/gateway/Dockerfile` и `functions/ledger/Dockerfile` собирают статичные бинарники в два этапа: `golang:1.27.1-alpine`, затем `alpine:latest`. В `go.mod` указан Go 1.27.1, поэтому образ 1.24 не подходит. Сборка идёт с `CGO_ENABLED=0` и `-ldflags "-s -w"`. Контекст Gateway — `functions/gateway`, контекст Ledger — `functions/ledger`. Ledger собирает `./cmd/server`.

`docker-compose.yml` поднимает `db` (Postgres 18, база `cashapp`, том `ledger_pg` смонтирован в `/var/lib/postgresql`, healthcheck `pg_isready`), `redis`, `ledger` и `gateway`. Redis нужен, потому что `app.New` в Ledger при старте вызывает `Ping`. Порт `50051` наружу не публикуется. На хосте порт 5432 занят локальным PostgreSQL, поэтому Compose публикует базу как `${DB_PUBLISH_PORT:-5434}`. Gateway публикует `${GATEWAY_PORT:-8080}:8080`, получает `LEDGER_ADDR=ledger:50051` и проверяет `wget -qO- http://localhost:8080/ping`. Порт 8080 на хосте должен быть свободен.

Сначала только база. Команда из корня репозитория:

```powershell
docker compose up -d db
docker compose ps db
```

Дождаться статуса `healthy`. Затем миграции Goose из `functions/ledger`, на опубликованный порт:

```powershell
cd functions/ledger
$env:DATABASE_URL = "postgres://postgres:postgres@127.0.0.1:5434/cashapp?sslmode=disable"
goose -dir ./migrations postgres $env:DATABASE_URL up
```

Проброс `8080:8080` требует свободного порта 8080 на хосте. Затем Ledger и Gateway:

```powershell
cd ..\..
docker compose up -d ledger
docker compose logs ledger
docker compose up -d gateway
docker compose ps
```

В логе Ledger строка `Ledger gRPC слушает :50051`. В логе Gateway строка `gRPC-клиент Ledger: ledger:50051`.

Проверка с хоста:

```powershell
curl.exe http://127.0.0.1:8080/ping
curl.exe -X POST http://127.0.0.1:8080/api/budgets -H "Content-Type: application/json" -d "{\"category\":\"еда\",\"limit\":5000}"
curl.exe http://127.0.0.1:8080/api/budgets
curl.exe -X POST http://127.0.0.1:8080/api/transactions -H "Content-Type: application/json" -d "{\"amount\":450,\"category\":\"еда\",\"description\":\"ланч\",\"date\":\"2025-09-10\"}"
curl.exe http://127.0.0.1:8080/api/transactions
curl.exe "http://127.0.0.1:8080/api/reports/summary?from=2025-09-01&to=2025-09-30"
curl.exe -X POST "http://127.0.0.1:8080/api/transactions/bulk?workers=2" -H "Content-Type: application/json" -d "[{\"amount\":89,\"category\":\"транспорт\",\"description\":\"метро\",\"date\":\"2025-09-12\"}]"
```

`ping` из контейнера: `docker compose exec gateway wget -qO- http://localhost:8080/ping`.

Остановить: `docker compose stop`. Удалить вместе с томом базы: `docker compose down -v`.

## Тесты

Команды запускаются из каталога сервиса, `functions/ledger` или `functions/gateway`. Для проверок базы и Redis нужны `DATABASE_URL` и `REDIS_ADDR`. Без `DATABASE_URL` эти проверки пропускаются.

```powershell
go test ./... -race
go test ./... -cover -coverprofile=cover.out
go tool cover -func=cover.out
go tool cover -html=cover.out -o cover.html
```

С подключенной базой `go test ./... -cover` даёт 38.0% для пакета `ledger` и 58.4% для `gateway/internal/api`. `go tool cover -func` по модулю: Ledger 35.1% (в сумму входят `cmd/ledger`, `internal/db` и `internal/cache` без тестов), Gateway 62.8%.
