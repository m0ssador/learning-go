# Публикация стенда на виртуальной машине

Минимум: Linux, 2 vCPU, 2 ГБ RAM, один публичный IP. Ниже команды, которыми поднимается этот репозиторий.

Подключение:

```bash
ssh root@<VM_IP>
```

Пакеты на Ubuntu 22.04:

```bash
sudo apt update && sudo apt -y upgrade
sudo apt -y install docker.io docker-compose-plugin make git golang-go
sudo usermod -aG docker $USER
```

После `usermod` нужен новый вход в сессию, иначе `docker` просит `sudo`.

Каталог и окружение:

```bash
git clone https://github.com/m0ssador/learning-go.git cashapp && cd cashapp
cp .env.example .env
```

В `.env` оставить `LEDGER_ADDR=ledger:50051`, `COMPOSE_DATABASE_URL=postgres://postgres:postgres@db:5432/cashapp?sslmode=disable`, `DATABASE_URL=postgres://postgres:postgres@127.0.0.1:5434/cashapp?sslmode=disable`. `GATEWAY_PORT=8080`. Goose на хосте ходит в опубликованный порт базы `5434`, сервисы внутри сети ходят в `db:5432`.

Если включён UFW:

```bash
sudo ufw allow 8080/tcp
```

База и миграции. Goose лежит в `PATH` (`go install github.com/pressly/goose/v3/cmd/goose@latest`).

```bash
docker compose up -d db
docker compose ps db
make migrate-up
```

Дождаться `healthy` у `db`, затем `make migrate-up`.

Сервисы:

```bash
docker compose up -d ledger gateway
docker compose ps
```

Проверка снаружи:

```bash
curl http://<VM_IP>:8080/ping
curl http://<VM_IP>:8080/api/transactions
```
