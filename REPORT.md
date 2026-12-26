# Домашнее задание 2

Проект состоит из двух отдельных Go-модулей.

## Gateway

HTTP-шлюз. `GET /ping` отвечает `pong` со статусом 200.

```powershell
cd services/gateway
go run .
```

Прослушиватель `http://localhost:8080`.

![alt text](../docs/functions/image.png)

Проверка:

```powershell
curl.exe http://localhost:8080/ping
```

Ожидаемый ответ: `pong`.

![alt text](../docs/functions/image-1.png)

## Ledger

Бизнес-логика (финансовые транзакции).

```powershell
cd services/ledger
go run ./cmd/ledger
```

![alt text](../docs/functions/image-2.png)

# Домашнее задание 3

В сервисе Ledger бюджеты хранятся в map[string]Budget и проверяются в AddTransaction до записи транзакции.

Budget содержит **Category**, **Limit** и **Period**. Лимит действует на всю категорию: **Period** сохраняется, а сумма сравнивается с Limit без разбиения по месяцу или году. **SetBudget** добавляет или обновляет запись. **LoadBudgets** читает JSON-массив, при ошибке чтения возвращает read budgets: ..., при ошибке разбора — parse budgets: ..., и только после проверки всех элементов вызывает **SetBudget**.

Если для категории бюджет задан и текущая сумма транзакций вместе с новой превышает **Limit**, **AddTransaction** возвращает budget exceeded и ничего не записывает. Сумма, равная лимиту, проходит. Категория без бюджета не ограничивается.

![alt text](../docs/functions/image-3.png)

# Домашнее задание 4

Проверка полей в Ledger вынесена в интерфейс `Validatable` с методом `Validate() error`. Его реализуют `Transaction` и `Budget`. Функция `CheckValid(v Validatable) error` вызывает `Validate` и возвращает результат. Сами методы `Validate` ничего не печатают: сообщение об отказе выводит вызывающий код.

`Transaction.Validate` возвращает ошибку, если `Amount` равен 0 (`transaction amount must not be zero`), если `Amount` отрицательный (`transaction amount must not be negative`) или если `Category` пустая (`transaction category must not be empty`). Формат `Date` не проверяется: поле строковое.

`Budget.Validate` возвращает ошибку, если `Limit` не положительный (`budget limit must be positive`) или если `Category` пустая (`budget category must not be empty`).

`AddTransaction` вызывает `Validate` до проверки лимита и до записи в срез. `SetBudget` вызывает `Validate` и при ошибке не меняет `map`. `LoadBudgets` сначала проверяет каждый элемент JSON-массива и только потом вызывает `SetBudget`, поэтому одна неверная запись не сохраняет остальные.

В `main` одна и та же `CheckValid` получает и `Transaction`, и `Budget`. Корректные значения проходят. Нулевая и отрицательная сумма, пустая категория и неположительный лимит возвращают ошибку. Попытка записать такой бюджет не затирает уже загруженные лимиты: «еда» остаётся 5000, «транспорт» 200, «жильё» 10000. Транзакции с нулевой суммой, отрицательной суммой и пустой категорией в итоговый список не попадают. В списке остаются пять транзакций, принятых раньше по правилам бюджета.

# Домашнее задание 5

Gateway импортирует модуль ledger и отдаёт HTTP API на порту `:8080`. `POST` создаёт запись и возвращает `201`, `GET` возвращает `200`. Пустой список приходит как `[]`. Неверные данные дают `400` и `{"error":"..."}`, превышение бюджета — `409` и `{"error":"budget exceeded"}`. Ответы `/api` идут с заголовком `Content-Type: application/json; charset=utf-8`.

Проверка выполнена на `127.0.0.1:8080`: адрес `0.0.0.0:8080` в этот момент занимал Docker.

Запуск и журнал запросов:

![alt text](../docs/functions/image-4.png)

Бюджеты: пустые списки, создание, повторное чтение, нулевой лимит и неверный JSON.

![alt text](../docs/functions/image-5.png)

Транзакции: создание, список, отказ при превышении лимита без записи и неверный JSON.

![alt text](../docs/functions/image-6.png)

# Домашнее задание 6

`Reset()` очищает транзакции и бюджеты перед сценарием. `Validate` для `Transaction` и `Budget` проверяется таблицей случаев. Транзакция сверх лимита возвращает `budget exceeded` и не попадает в `ListTransactions`. HTTP-проверки разложены по `t.Run`: `ok`, `exceeded`, `bad_json`, `bad_limit`. `t.Parallel()` стоит только на проверках `Validate`, без общего хранилища.

```powershell
go test ./... -v -cover -coverprofile=cover.out
go tool cover -func=cover.out
```

Ledger. Покрытие пакета `ledger` — 65.0%, по модулю вместе с `cmd/ledger` — 41.9%.

![alt text](../docs/functions/image-7.png)

Gateway. Покрытие `internal/api` — 82.0%, по модулю вместе с `main` — 63.3%.

![alt text](../docs/functions/image-8.png)

# Домашнее задание 7

Ledger пишет бюджеты и расходы в PostgreSQL.

Миграции Goose лежат в `services/ledger/migrations`: таблицы `budgets` и `expenses`.

Подключение идёт через `sql.Open("pgx", dsn)` и `Ping`.

Строка берётся из `DATABASE_URL`, иначе из `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASS` и `DB_NAME`.

По умолчанию база `cashapp` на `localhost:5432`, пользователь `postgres`, `sslmode=disable`.

Пул: 10 открытых соединений, 5 простаивающих, время жизни соединения 30 минут.

`SetBudget` делает upsert по категории и пользователю. `AddTransaction` вызывает `Validate`, затем в одной транзакции блокирует строку бюджета через `FOR UPDATE` и сверяет сумму расходов с лимитом. Если сумма больше лимита, возвращается `budget exceeded` и строка не вставляется. Список бюджетов кэшируется в Redis на 30 секунд ключом `budgets:{user:<id>}` или `budgets:{admin}`. Отчёт кэшируется ключом `report:{user:<id>}:v<поколение>:<from>:<to>`. После записи бюджета или траты ключ списка удаляется, а номер поколения отчёта увеличивается. Ошибка Redis пишется в журнал, данные читаются из PostgreSQL.

Миграция вниз и вверх, версия базы 1:

![alt text](../docs/functions/image-9.png)

Запуск Gateway. На снимке журнала той проверки есть подключение к PostgreSQL и Redis, затем `cache miss` и `cache hit` для одного и того же отчёта:

![alt text](../docs/functions/image-10.png)

Бюджет `еда` 5000, расход 450, отказ `409` на сумму сверх лимита:

![alt text](../docs/functions/image-11.png)

Два одинаковых запроса `GET /api/reports/summary?from=2025-09-01&to=2025-09-30`.

![alt text](../docs/functions/image-12.png)

Gateway перезапущен. На снимке той проверки ключ `budgets:all` перед чтением удалён из Redis, в журнале `cache miss`:

![alt text](../docs/functions/image-13.png)

# Домашнее задание 8

Ledger разложен по слоям. `internal/domain` описывает сущности и интерфейсы хранилища. `internal/repository/pg` содержит SQL. `service` выполняет `Validate` и правило бюджета и ходит в базу только через эти интерфейсы. `app.New(ctx)` открывает PostgreSQL, собирает репозитории и возвращает сервис вместе с `closeFn`. Gateway вызывает фабрику, передаёт сервис в `api.New` и закрывает ресурсы через `defer closeFn()`. Пакеты `service` и `app` стоят вне `internal`, потому что Gateway — отдельный модуль.

`go test ./... -count=1 -v` при `DATABASE_URL` и `REDIS_ADDR`. Табличные проверки `Validate` идут с `t.Parallel()`. Сумма сверх лимита не попадает в список. HTTP-сценарии `ok`, `exceeded`, `bad_json` и `bad_limit` сохраняют прежние коды.

Ledger:

![alt text](../docs/functions/image-14.png)

Gateway:

![alt text](../docs/functions/image-15.png)

Пустые списки, бюджет «еда» 5000, нулевой лимит и неверный JSON:

![alt text](../docs/functions/image-16.png)

Расход 450, отказ `409` на сумму сверх лимита:

![alt text](../docs/functions/image-17.png)

# Домашнее задание 9

`GET /api/reports/summary?from=YYYY-MM-DD&to=YYYY-MM-DD` возвращает объект сумм по категориям. Ledger считает каждую категорию в отдельной горутине. Пока расчёт идёт, раз в 400 мс пишется `идёт расчёт отчёта`, по окончании — `расчёт отчёта завершён`. На маршруты `/api` стоит таймаут: по умолчанию 2 с, другое значение задаётся `REQUEST_TIMEOUT`. Если время вышло, ответ `504` и `{"error":"request timeout"}`.

Проверка на `127.0.0.1:8080`: адрес `0.0.0.0:8080` занят Docker. PostgreSQL был на `127.0.0.1:5433`. В журнале таймаут 2 с, затем `pong`, списки и сводка. Расчёт отчёта завершился.

![alt text](../docs/functions/image-19.png)

Ответы: `pong`, бюджеты «еда» 5000 и «транспорт» 1000, две транзакции и сводка `{"еда":450,"транспорт":89}`.

![alt text](../docs/functions/image-20.png)

# Домашнее задание 10

`POST /api/transactions/bulk` принимает JSON-массив в том же формате, что и одиночный `POST /api/transactions`. Число воркеров задаётся `?workers=N`. Если параметра нет, воркеров 4. Ledger отправляет элементы в канал `jobs`. N горутин читают задания, вызывают `AddTransaction` и пишут итог в канал `results`. Канал `jobs` закрывается после отправки всех заданий. Канал `results` закрывается, когда `sync.WaitGroup` дожидается воркеров. Коллектор увеличивает `accepted` и `rejected` через `atomic` и собирает ошибки с индексом исходного элемента. Ответ `200` и сводка, даже если часть элементов отклонена. Отклонённая запись в базу не попадает. Если контекст отменён или истёк таймаут, воркеры перестают брать новые задания, а Gateway отвечает `504` и `{"error":"request timeout"}`.

`go test ./... -race -count=1` ничего не сообщает.

![alt text](docs/functions/image-21.png)

Импорт из трёх транзакций с `workers=2` принимает одну и отклоняет две. В списке остаётся `amount: 100`.

![alt text](docs/functions/image-22.png)

При `REQUEST_TIMEOUT=1ms` тот же импорт возвращает `504`. В журнале есть `таймаут запроса 1ms` и `import transactions: context deadline exceeded`.

![alt text](docs/functions/image-23.png)

# Домашнее задание 11

`services/gateway/Dockerfile` и `services/ledger/Dockerfile` собирают бинарник в два этапа. Сборка запускается командой: `CGO_ENABLED=0 go build -ldflags "-s -w"`.

`docker-compose.yml` поднимает Postgres 18, Redis и Gateway. Redis добавлен отдельно. Если Redis не отвечает на `Ping`, Ledger стартует без кэша и читает PostgreSQL. Gateway проверяется командой `wget -qO- http://localhost:8080/ping`.

![alt text](docs/functions/image-24.png)

![alt text](docs/functions/image-25.png)

![alt text](docs/functions/image-26.png)

![alt text](docs/functions/image-27.png)

# Домашнее задание 12

`proto/ledger/v1/ledger.proto` описывает `Transaction`, `Budget`, запросы создания, списки, `ReportSummaryRequest`/`ReportSummaryResponse` и сервис `LedgerService`. 

Пакетный импорт вынесен в `ImportTransactions`, конвейер воркеров остаётся в Ledger. `make proto` генерирует код в `services/ledger/ledger/v1` и `services/gateway/ledger/v1`. 

Gateway этот пакет импортирует локально и больше не тянет модуль Ledger.

Проверки:

![alt text](docs/functions/image-28.png)

![alt text](docs/functions/image-29.png)

![alt text](docs/functions/image-30.png)

![alt text](docs/functions/image-31.png)

![alt text](docs/functions/image-32.png)

# Итоговое домашнее задание

## Реализация Auth

Auth реализован в виде отдельного микросервиса. 

`POST /api/auth/register` и `POST /api/auth/login` принимают `email` и `password` и возвращают JWT (HS256).

Пароль в PostgreSQL хранится как bcrypt. 

Gateway проверяет заголовок `Authorization: Bearer` на остальных маршрутах `/api`. `GET /ping` открыт.

В логе Auth строка `Auth gRPC слушает :50052`. В логе Gateway строка `gRPC-клиент Auth: auth:50052`.

![alt text](docs/functions/image-33.png)

Без токена `GET /api/transactions` отвечает `401` и `unauthorized`. 

Регистрация `report@example.com` — `201` и токен. 

Повтор того же email — `409` `email already registered`. 

Пароль короче 8 символов — `400`.

Неверный пароль при логине — `401` `invalid credentials`. 

Логин с верным паролем — `200` и токен. С этим токеном список транзакций отвечает `200`.

![alt text](docs/functions/image-34.png)

## Swagger

Спецификация OpenAPI вшита в Gateway.

`GET /openapi.yaml` отвечает `200` и `application/yaml`. `GET /swagger/` отвечает `200` и `text/html`. JWT для этих адресов не нужен.

Заголовок спецификации — «Система учёта личных трат», версия `1.0.0`. В ней есть импорт CSV и отчёт за период.

![alt text](docs/functions/image-35.png)

## Импорт и экспорт CSV

`POST /api/transactions/import` принимает `text/csv` и требует JWT. Ответ — сводка `accepted`, `rejected`, `errors`, как у пакетного импорта.

Файл с разделителем `;` и заголовками `дата`, `сумма`, `категория`, `описание` загружен с `workers=2`. Строка на `7,50` в категории «прочее» за `01.10.2025` принята: `accepted` 1, `rejected` 0.

`GET /api/transactions/export?from=2025-10-01&to=2025-10-01` ответил `200`. Тип — `text/csv; charset=utf-8`, имя файла — `transactions.csv`. В файле эта строка. Длина 79 байт: в начале стоит метка UTF-8.

Строка `???` не записана. Ответ `200`, `rejected` 1, в `errors` текст `invalid amount`.

![alt text](docs/functions/image-36.png)

## Отчёт за период

`GET /api/reports/summary?from=2025-09-01&to=2025-09-30` отвечает `200`.

Тело содержит массив `categories` и общий итог `total`. За сентябрь итог `711.5`.

У «еды» сумма `570`, лимит `5000`, процент `11.4`. Процент — доля суммы за период от лимита категории. У «csv» и «транспорта» бюджета нет, поэтому `limit` и `percent` в этих строках отсутствуют.

![alt text](docs/functions/image-37.png)

## Google Таблицы

Скрипт интерфейса лежит в `sheets/Code.gs`. Рядом манифест `appsscript.json` и `sheets/README.md`.

Меню «Учёт трат» готовит листы, выполняет вход и отправляет транзакции и бюджеты в те же маршруты `/api`. Пункт «Обновить отчёт» вызывает `GET /api/reports/summary` и записывает в лист итог, лимит и процент.

Apps Script выполняется на серверах Google. В листе «Настройки» поле `API_URL` должно указывать на публичный адрес шлюза.

![alt text](docs/functions/image-38.png)

## Кэш

Кэш (cache) списка бюджетов и отчёта за период хранится в Redis. Срок жизни записи (TTL) составляет 30 секунд. Список бюджетов обычного пользователя записывается под ключом `budgets:{user:<id>}`, список администратора записывается под ключом `budgets:{admin}`. Фигурные скобки выделяют метку слота (hash tag): в кластере Redis связанные ключи одного пользователя попадают на один узел. Отчёт читается после номера поколения. Ключ поколения пользователя имеет вид `report:{user:<id>}:ver`, тело отчёта имеет вид `report:{user:<id>}:v<поколение>:<from>:<to>`. Если ключ поколения отсутствует, поколение равно нулю.

После успешного сохранения бюджета удаляются ключ списка этого пользователя и ключ списка администратора, затем увеличиваются оба счётчика поколения. После успешной записи траты увеличиваются те же счётчики поколения. Ключ списка бюджетов при записи траты остаётся в Redis, поскольку в кэше хранятся лимиты категорий. Старое тело отчёта остаётся в Redis до истечения срока жизни, следующий запрос строит ключ уже с новым поколением. Ошибка чтения или записи Redis записывается в журнал, ответ клиенту собирается по данным PostgreSQL. Если при старте Redis не отвечает на проверку соединения, учётный сервис работает без кэша. Счётчики попаданий, промахов и ошибок кэша публикуются обработчиком `/metrics`.

Проверка выполнена по ответам HTTP и значениям Redis на локальном стенде Compose. Перед проверкой ключи пользователя 6 удалены. Первый `GET /api/budgets` вернул код `200` и бюджет «еда» с лимитом 5000. Команда `TTL` для `budgets:{user:6}` показала 30. Повторный запрос вернул то же тело и код `200`, срок ключа остался 30. Запрос отчёта за 1–30 сентября 2025 года вернул код `200` и итог 450. Срок жизни ключа `report:{user:6}:v0:2025-09-01:2025-09-30` равен 30. Повторный запрос отчёта вернул то же тело. Команды и ответы приведены на снимке ниже.

![alt text](docs/functions/image-39.png)

Сохранение того же бюджета ответило кодом `201`. Сразу после записи `TTL` ключа `budgets:{user:6}` равен `-2`: ключа в Redis нет. Счётчик `report:{user:6}:ver` равен 1. Ключ отчёта поколения 0 ещё существует, его `TTL` равен 30. Следующее чтение списка бюджетов вернуло код `200` и снова установило срок ключа 30. Следующий отчёт записан под ключом поколения 1, срок этого ключа равен 30. На обработчике метрик после проверки `cache_hits` равен 8, `cache_misses` равен 8, `cache_errors` равен 0. Команды записи бюджета, повторного чтения и счётчики приведены на снимке ниже.

![alt text](docs/functions/image-40.png)

