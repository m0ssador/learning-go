# Система учёта и анализа личных трат

Система представляет собой микросервисное приложение для фиксации личных расходов и бюджетов по категориям.

Компоненты сервиса: шлюз HTTP, учётный сервис, служба аутентификации, PostgreSQL и Redis.

Данные бюджетов и транзакций общие для всех зарегистрированных пользователей: токен подтверждает право вызвать интерфейс, но не выделяет отдельный контур данных.

Интерфейс для пользователя – Google Таблица. Скрипт в каталоге `sheets` читает введённые строки, вызывает шлюз и записывает отчёт обратно в лист. Порядок подключения описан в `sheets/README.md`.

## Термины и обозначения

Шлюз (Gateway) принимает запросы по протоколу HTTP и передаёт их учётным и аутентификационным процедурам. Учётный сервис (Ledger) хранит бюджеты и транзакции и проверяет лимит категории. Служба аутентификации (Auth) регистрирует пользователя, проверяет пароль и выпускает маркер доступа.

Удалённый вызов процедур gRPC (gRPC) связывает шлюз с учётным сервисом и со службой аутентификации. Внешний клиент говорит со шлюзом только по HTTP. JSON Web Token (JWT) – подписанный маркер. В этой системе алгоритм подписи – HMAC-SHA256 (HS256). В полезной нагрузке находятся идентификатор пользователя (`sub`), адрес электронной почты (`email`) и срок действия (`exp`).

PostgreSQL хранит бюджеты, расходы и учётные записи. Redis хранит кэш списка бюджетов. Миграции схемы применяет утилита Goose до старта приложений. Хеш пароля вычисляется функцией bcrypt.

## Архитектура

Зависимости учёта направлены к домену. Пакет `functions/ledger/internal/domain` задаёт сущности `Budget` и `Transaction`, их проверку `Validate` и интерфейсы хранилищ. Бюджет сохраняется, читается по категории и списком. Расход добавляется, читается списком, суммируется по категории и собирается в сводку за период. Доменный пакет не обращается ни к SQL, ни к HTTP.

Пакет `functions/ledger/internal/repository/pg` выполняет эти операции в PostgreSQL. Пакет `internal/repository/cached` держит список бюджетов в Redis 30 секунд и удаляет ключ `budgets:all` после сохранения бюджета. Пакет `functions/ledger/service` проверяет сущность и правило лимита. Если для категории задан лимит и уже потраченная сумма вместе с новой транзакцией превышает его, `AddTransaction` возвращает ошибку `budget exceeded`, и запись не создаётся. При отсутствии бюджета на категорию транзакция допускается. Сервис обращается к базе только через интерфейсы домена.

Фабрика `app.New` в `functions/ledger/app` читает `DATABASE_URL` либо набор `DB_*`, открывает PostgreSQL, вызывает `PingContext`, подключает Redis и возвращает сервис вместе с функцией закрытия. Миграции фабрика не применяет. Пакеты `service` и `app` лежат вне `internal`, поскольку их вызывает процесс учёта.

Контракт учёта записан в `proto/ledger/v1/ledger.proto`, пакет `ledger.v1`. Сообщения повторяют домен: `Transaction` (`id`, `amount`, `category`, `description`, `date`) и `Budget` (`category`, `limit`, `period`). Служба `LedgerService` содержит методы `AddTransaction`, `ListTransactions`, `SetBudget`, `ListBudgets` и `GetReportSummary`. Пакетный импорт выделен в метод `ImportTransactions`, чтобы конвейер обработчиков остался внутри учёта. Команда `make proto` порождает код в модулях учёта и шлюза. Каждый модуль импортирует собственную копию пакета `ledger/v1`.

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

Те же команды для `proto/auth/v1/auth.proto` записывают код в `functions/auth` и `functions/gateway`. Плагины генерации устанавливаются так: `go install google.golang.org/protobuf/cmd/protoc-gen-go@latest` и `go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest`.

Процесс учёта (`functions/ledger/cmd/server`) вызывает `app.New` и слушает gRPC на адресе `LEDGER_LISTEN_ADDR`. По умолчанию это `:50051`, то есть все сетевые интерфейсы, порт 50051. Некорректные данные отображаются в код `InvalidArgument`, превышение бюджета – в `FailedPrecondition` с текстом `budget exceeded`, истечение срока запроса – в `DeadlineExceeded`, прочие сбои – в `Internal`.

Служба аутентификации (`functions/auth`) хранит пользователей в таблице `users`. Контракт `proto/auth/v1/auth.proto` содержит методы `Register` и `Login`. Срок маркера задаёт `JWT_TTL` и по умолчанию равен 24 часам. Подпись проверяется общим секретом `JWT_SECRET`. Процесс слушает `AUTH_LISTEN_ADDR`, по умолчанию `:50052`.

Шлюз при старте создаёт клиенты `grpc.NewClient` по адресам `LEDGER_ADDR` и `AUTH_ADDR`. В сети Docker Compose это `ledger:50051` и `auth:50052`, при локальном запуске – `localhost:50051` и `localhost:50052`. Маршруты `POST /api/auth/register` и `POST /api/auth/login` обращаются к службе аутентификации и сами маркер не требуют. Остальные маршруты `/api` проходят проверку `RequireJWT`: заголовок `Authorization: Bearer <token>`, алгоритм HS256 и неистёкшее поле `exp`. При отсутствии или неверности маркера шлюз отвечает `401` и телом `{"error":"unauthorized"}`. Маршрут `GET /ping` остаётся открытым и отвечает текстом `pong`.

Коды учёта на границе HTTP таковы. `InvalidArgument` даёт 400. `FailedPrecondition` и `Aborted` дают 409 с телом `budget exceeded`. `DeadlineExceeded` даёт 504 с телом `request timeout`. Остальные коды дают 500. Коды аутентификации: неверный адрес почты или пароль вне диапазона 8–72 символов при регистрации дают 400, уже занятый адрес даёт 409 и текст `email already registered`, неверная пара при входе даёт 401 и текст `invalid credentials`. Шлюз не импортирует пакеты `ledger/app`, `ledger/service`, `database/sql`, `pgx` и `repository`.

## Хранение данных и параметры среды

База по умолчанию называется `cashapp`. Строка подключения берётся из `DATABASE_URL`. Если переменная пуста, учётный сервис собирает её из `DB_HOST` (`localhost`), `DB_PORT` (`5432`), `DB_USER` (`postgres`), `DB_PASS` (`postgres`) и `DB_NAME` (`cashapp`) с параметром `sslmode=disable`. Для Redis используются `REDIS_ADDR` (`localhost:6379`), `REDIS_DB` (`0`) и пустой `REDIS_PASSWORD`.

Миграции учёта лежат в `functions/ledger/migrations`. Миграция таблицы `users` лежит в `functions/auth/migrations` и применяется в отдельную таблицу версий `goose_auth_version`, чтобы номера версий двух наборов не пересекались. Пул соединений учёта ограничен десятью открытыми соединениями, пятью простаивающими, а предельный возраст соединения составляет 30 минут.

На машине разработчика порт 5432 занят локальным PostgreSQL, поэтому Compose публикует базу на `127.0.0.1:5434`. Redis внутри сети Compose доступен как `redis:6379` и наружу не публикуется.

`docker-compose.yml` читает перечисленные ниже переменные из файла `.env`. Для каждой задано значение по умолчанию.

- `DATABASE_URL` – строка подключения для Goose на хосте. В `.env.example` указан адрес `127.0.0.1:5434`.
- `COMPOSE_DATABASE_URL` – строка подключения процессов учёта и аутентификации внутри сети Compose, хост `db`, порт `5432`.
- `REDIS_ADDR` – адрес Redis для контейнера учёта, `redis:6379`.
- `LEDGER_ADDR` – адрес учёта для шлюза: `ledger:50051` в Compose и `localhost:50051` при локальном запуске.
- `LEDGER_LISTEN_ADDR` – адрес прослушивания учёта, по умолчанию `:50051`.
- `AUTH_ADDR` – адрес службы аутентификации для шлюза: `auth:50052` в Compose и `localhost:50052` локально.
- `AUTH_LISTEN_ADDR` – адрес прослушивания этой службы, по умолчанию `:50052`.
- `JWT_SECRET` – общий секрет подписи HS256 у службы аутентификации и у шлюза.
- `JWT_TTL` – срок маркера, по умолчанию `24h`.
- `GATEWAY_PORT` – публикация HTTP, по умолчанию `8080`.
- `DB_PUBLISH_PORT` – публикация PostgreSQL, по умолчанию `5434`.
- `REQUEST_TIMEOUT` – предел длительности маршрутов `/api`, по умолчанию `2s`.
- `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB` – учётные данные сервера базы.

## Порядок запуска

Из корня репозитория выполняются три команды. Файл окружения копируется из примера, миграции применяются к уже доступной базе, затем стенд собирается и запускается.

```powershell
cp .env.example .env
make migrate-up
make compose-up
curl.exe http://127.0.0.1:8080/ping
curl.exe -X POST http://127.0.0.1:8080/api/auth/register -H "Content-Type: application/json" -d "{\"email\":\"ada@example.com\",\"password\":\"password1\"}"
curl.exe http://127.0.0.1:8080/api/transactions -H "Authorization: Bearer <token>"
```

`make migrate-up` читает `DATABASE_URL` из `.env` и последовательно применяет каталоги `functions/ledger/migrations` и `functions/auth/migrations`. К этому моменту база должна слушать опубликованный порт. Практически это означает `docker compose up -d db`, ожидание состояния `healthy`, затем `make migrate-up` и `make compose-up`. Последняя цель поднимает `db`, `redis`, `ledger`, `auth` и `gateway`.

Остальные цели `Makefile` таковы. `make build` собирает три исполняемых файла в каталог `bin/`. `make test` запускает `go test ./...` в каждом модуле. `make migrate-down` откатывает миграции аутентификации и затем миграции учёта. `make compose-down` останавливает стенд. `make logs` показывает поток журналов шлюза и базы. `make proto` повторяет команды `protoc`, приведённые выше.

Шлюз слушает `:8080`. Описание интерфейса в формате OpenAPI отдаётся по адресу `GET /openapi.yaml`, Swagger UI – по адресу `http://127.0.0.1:8080/swagger/`.

Отдельный демонстрационный сценарий учёта запускается из каталога `functions/ledger` командой `go run ./cmd/ledger`. Он подключается к PostgreSQL и Redis и читает файл `budgets.json`.

Сервер учёта запускается как `go run ./cmd/server`.

## Google Таблицы

Меню «Учёт трат» создаёт листы «Настройки», «Транзакции», «Бюджеты» и «Отчёт». Вход выполняется через `POST /api/auth/login`. Новые транзакции без `id` отправляются по одной в `POST /api/transactions`, бюджеты – в `POST /api/budgets`. Загрузка списков вызывает `GET /api/transactions` и `GET /api/budgets` и заменяет строки под заголовком. Отчёт читает даты `from` и `to` из листа и записывает категории, лимиты, проценты и общий итог из `GET /api/reports/summary`.

Скрипт работает на серверах Google, поэтому `API_URL` должен быть доступен из интернета. Адрес `127.0.0.1` из таблицы не открывается.

## Контракт HTTP

`POST /api/auth/register` создаёт пользователя. Тело содержит `email` и `password` длиной от 8 до 72 символов. Успех отвечает кодом 201 и телом `{"token":"<jwt>"}`. Адрес почты приводится к нижнему регистру.

`POST /api/auth/login` проверяет пароль по тому же телу. Успех отвечает кодом 200 и тем же видом тела. Несуществующий адрес и неверный пароль дают один и тот же ответ, чтобы по коду нельзя было установить, зарегистрирован ли адрес.

Для последующих маршрутов обязателен заголовок `Authorization: Bearer <token>`.

`POST /api/transactions` создаёт транзакцию. Тело содержит `amount`, `category`, `description` и `date` в формате `YYYY-MM-DD`. Успех отвечает кодом 201 и созданной транзакцией, включая `id`.

`GET /api/transactions` возвращает массив транзакций и код 200. При отсутствии записей тело равно `[]`.

`POST /api/transactions/bulk` принимает JSON-массив транзакций в том же составе полей, что и одиночное создание. Учётный сервис разбирает массив конвейером. Задания поступают в канал `jobs`, их читают N обработчиков. Каждый обработчик вызывает `AddTransaction`: проверка полей, лимит категории и запись в базу. Итог позиции уходит в канал `results`. Канал `jobs` закрывается после отправки всех заданий. Канал `results` закрывается, когда группа ожидания `sync.WaitGroup` дожидается всех обработчиков. Отдельная горутина-сборщик читает `results` и составляет сводку. Счётчики `accepted` и `rejected` увеличиваются атомарно. Список ошибок дополняет только сборщик. Число обработчиков задаётся параметром запроса `workers`. Если параметр опущен, берётся значение 4 (`DefaultImportWorkers`). Значение меньше 1 или нечисловая строка дают код 400 и текст `invalid workers`.

Успех импорта отвечает кодом 200 и тогда, когда часть элементов отклонена.

```json
{"accepted":1,"rejected":2,"errors":[{"index":1,"error":"transaction amount must not be zero"},{"index":2,"error":"budget exceeded"}]}
```

Поле `index` – позиция в исходном массиве, начиная с нуля. Отклонённая транзакция в базу не записывается. Если клиент оборвал запрос или истёк срок контекста, ответ совпадает с остальными маршрутами `/api`: код 504 и текст `request timeout`. Обработчики по сигналу `ctx.Done()` прекращают брать новые задания.

`POST /api/transactions/import` загружает тот же набор полей из CSV. Тело запроса – сам файл (`text/csv`) либо форма `multipart/form-data` с полем `file`. Размер не больше 1 МиБ. Разделитель – запятая или точка с запятой, если точек с запятой в первой строке больше. Заголовок распознаётся по именам `amount`/`сумма`, `category`/`категория`, `description`/`описание`, `date`/`дата`. Без заголовка порядок столбцов фиксирован: сумма, категория, описание, дата. Дата принимается как `YYYY-MM-DD` или `DD.MM.YYYY`. Десятичная запятая в сумме приводится к точке. Строка с ошибкой не записывается и попадает в `errors` под индексом строки данных, с нуля. Ответ тот же, что у пакетного импорта: код 200 и сводка `accepted`, `rejected`, `errors`. Параметр `workers` действует так же. Нераспознанный файл целиком даёт код 400 и текст `invalid csv`.

`GET /api/transactions/export` отдаёт транзакции файлом `transactions.csv`. Тип ответа – `text/csv; charset=utf-8`, в начале файла стоит метка UTF-8, чтобы табличный редактор открыл кириллицу. Необязательные параметры `from` и `to` ограничивают период включительно. Если задан только один из них или дата неверна, ответ – код 400 и текст `invalid date`. Без параметров выгружаются все транзакции.

`POST /api/budgets` создаёт или обновляет бюджет категории. Тело содержит `category` и `limit`. Успех отвечает кодом 201 и бюджетом.

`GET /api/budgets` возвращает массив бюджетов и код 200. При отсутствии записей тело равно `[]`.

`GET /api/reports/summary?from=YYYY-MM-DD&to=YYYY-MM-DD` возвращает код 200 и отчёт за период. Границы включены. Тело содержит массив `categories` и число `total` – сумму трат за период. Элемент массива хранит `category` и `total`. Если для категории задан бюджет, рядом стоят `limit` и `percent`: доля суммы периода от лимита, в процентах, с округлением до сотых. Категория без бюджета этих полей не получает. Бюджет без трат за период входит в массив с `total` 0 и `percent` 0. Строки упорядочены по названию категории. При отсутствии и трат, и бюджетов массив равен `[]`, а `total` равен 0. Учётный сервис получает категории, по которым были траты, и считает сумму каждой в отдельной горутине, затем присоединяет бюджеты. Пока расчёт идёт, раз в 400 мс в журнал пишется строка `идёт расчёт отчёта`. По завершении пишется `расчёт отчёта завершён`, при отмене контекста – `расчёт отчёта остановлен`.

Каждый входящий запрос шлюз записывает в журнал: метод, путь и длительность.

## Примеры вызова

Ниже адрес `127.0.0.1:8080`. Вызовы, кроме регистрации и входа, содержат заголовок `Authorization`. В PowerShell используется `curl.exe`, а продолжение строки задаётся обратной кавычкой. Подстановка `<token>` означает маркер из ответа регистрации или входа.

Задать бюджет категории «еда»:

```shell
curl.exe -X POST http://127.0.0.1:8080/api/budgets \
-H "Authorization: Bearer <token>" \
-H "Content-Type: application/json" \
-d "{\"category\":\"еда\",\"limit\":5000}"
```

Создать транзакцию:

```shell
curl.exe -X POST http://127.0.0.1:8080/api/transactions \
-H "Authorization: Bearer <token>" \
-H "Content-Type: application/json" \
-d "{\"amount\":450,\"category\":\"еда\",\"description\":\"ланч\",\"date\":\"2025-09-10\"}"
```

Пакетный импорт при двух обработчиках. Вторая транзакция с нулевой суммой отклоняется, третья не проходит лимит:

```shell
curl.exe -X POST "http://127.0.0.1:8080/api/transactions/bulk?workers=2" \
-H "Authorization: Bearer <token>" \
-H "Content-Type: application/json" \
-d "[{\"amount\":100,\"category\":\"еда\",\"description\":\"хлеб\",\"date\":\"2025-09-10\"},{\"amount\":0,\"category\":\"еда\",\"description\":\"пусто\",\"date\":\"2025-09-10\"},{\"amount\":6000,\"category\":\"еда\",\"description\":\"сверх\",\"date\":\"2025-09-11\"}]"
```

Список транзакций, список бюджетов и сводка за сентябрь:

```shell
curl.exe http://127.0.0.1:8080/api/transactions -H "Authorization: Bearer <token>"
curl.exe http://127.0.0.1:8080/api/budgets -H "Authorization: Bearer <token>"
curl.exe "http://127.0.0.1:8080/api/reports/summary?from=2025-09-01&to=2025-09-30" -H "Authorization: Bearer <token>"
```

Если за сентябрь есть только запись на 450 в категории «еда», а лимит этой категории равен 5000, тело отчёта равно `{"categories":[{"category":"еда","total":450,"limit":5000,"percent":9}],"total":450}`.

## Предел длительности запроса

На маршруты `/api` устанавливается промежуточный обработчик `RequestTimeout`. Предел по умолчанию равен 2 с, константа `DefaultRequestTimeout`. Иное значение задаётся переменной `REQUEST_TIMEOUT` в формате длительности Go (`50ms`, `1s`, `2s`). Пустая или неразобранная строка, а также неположительная длительность оставляют 2 с. При старте шлюз записывает выбранный предел в журнал.

Обработчик помещает в запрос `context.WithTimeout`. Учётный сервис передаёт этот контекст в `QueryContext` и `ExecContext`. Если время истекло или клиент закрыл соединение, интерфейс отвечает кодом 504 и текстом `request timeout`. Периодическая запись о ходе расчёта при этом прекращается.

Проверка на данной машине выполнялась по адресу `127.0.0.1:8080`, поскольку адрес `localhost` разрешался в интерфейс, уже занятый другим контейнером.

## Развёртывание

Файлы `functions/gateway/Dockerfile`, `functions/ledger/Dockerfile` и `functions/auth/Dockerfile` собирают статичные исполняемые файлы в два этапа: образ `golang:1.27.1-alpine`, затем `alpine:latest`. В `go.mod` указан Go 1.27.1, поэтому образ 1.24 не подходит. Сборка идёт с `CGO_ENABLED=0` и `-ldflags "-s -w"`. Контекст шлюза – каталог `functions/gateway`, контекст учёта – `functions/ledger`, контекст аутентификации – `functions/auth`. Учёт и аутентификация собирают `./cmd/server`.

`docker-compose.yml` поднимает `db` (PostgreSQL 18, база `cashapp`, том `ledger_pg` смонтирован в `/var/lib/postgresql`, проверка `pg_isready`), `redis`, `ledger`, `auth` и `gateway`. Redis необходим, потому что `app.New` в учёте при старте вызывает `Ping`. Порты 50051 и 50052 наружу не публикуются. Поскольку порт 5432 на хосте занят, Compose публикует базу как `${DB_PUBLISH_PORT:-5434}`. Шлюз публикует `${GATEWAY_PORT:-8080}:8080`, получает `LEDGER_ADDR=ledger:50051` и `AUTH_ADDR=auth:50052` и проверяет доступность командой `wget -qO- http://localhost:8080/ping`. Порт 8080 на хосте должен быть свободен.

Сначала запускается только база, из корня репозитория:

```powershell
docker compose up -d db
docker compose ps db
```

После состояния `healthy` применяются миграции на опубликованный порт:

```powershell
cd functions/ledger
$env:DATABASE_URL = "postgres://postgres:postgres@127.0.0.1:5434/cashapp?sslmode=disable"
goose -dir ./migrations postgres $env:DATABASE_URL up
cd ..\..
goose -dir functions/auth/migrations -table goose_auth_version postgres $env:DATABASE_URL up
```

Затем поднимаются остальные процессы:

```powershell
docker compose up -d auth ledger
docker compose logs auth ledger
docker compose up -d gateway
docker compose ps
```

В журнале учёта ожидается строка `Ledger gRPC слушает :50051`. В журнале аутентификации – `Auth gRPC слушает :50052`. В журнале шлюза – `gRPC-клиент Ledger: ledger:50051` и `gRPC-клиент Auth: auth:50052`.

Проверка с хоста повторяет регистрацию и вызовы с заголовком `Authorization`, приведённые в разделе о запуске. Проверка из контейнера шлюза: `docker compose exec gateway wget -qO- http://localhost:8080/ping`. Остановка без удаления данных: `docker compose stop`. Остановка с удалением тома базы: `docker compose down -v`.

Пошаговый перечень команд для виртуальной машины записан в `functions/gateway/README_DEPLOY.md`.

## Проверка тестами

Команды выполняются из каталога соответствующего модуля: `functions/ledger`, `functions/gateway` или `functions/auth`. Проверки, которым нужна база или Redis, требуют `DATABASE_URL` и `REDIS_ADDR` и пропускаются, если строка подключения не задана.

```powershell
go test ./... -race
go test ./... -cover -coverprofile=cover.out
go tool cover -func=cover.out
go tool cover -html=cover.out -o cover.html
```
