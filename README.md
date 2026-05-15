# LinkTracker

## 1. Подготовка

```bash
make infra-up
```

Поднимается:
- PostgreSQL
- Kafka-кластер (3 брокера) + Schema Registry + Kafka UI
- Valkey-кластер (3 ноды)

## 2. Конфигурация

Создайте `.env`:

```bash
APP_TELEGRAM_TOKEN=your_telegram_bot_token
LOG_LEVEL=info
DATABASE_URL=postgres://postgres:postgres@localhost:5432/link_tracker?sslmode=disable
ACCESS_TYPE=sql

SCRAPPER_HTTP_ADDR=:8080
SCRAPPER_GRPC_ADDR=:8090
BOT_HTTP_ADDR=:8081
BOT_GRPC_ADDR=:8091

SCRAPPER_TRANSPORT=http
BOT_TRANSPORT=kafka

KAFKA_BROKERS=localhost:9092,localhost:9093,localhost:9094
KAFKA_TOPIC=link-updates
KAFKA_DLQ_TOPIC=link-updates-dlq
KAFKA_GROUP_ID=link-tracker-bot
KAFKA_MESSAGE_FORMAT=json
KAFKA_SCHEMA_REGISTRY_URL=http://localhost:8085
KAFKA_MAX_RETRIES=3
KAFKA_RETRY_BACKOFF_SECONDS=2

OUTBOX_ENABLED=true
OUTBOX_POLL_INTERVAL_SECONDS=2
OUTBOX_BATCH_SIZE=100

VALKEY_ENABLED=true
VALKEY_ADDRS=localhost:6381,localhost:6382,localhost:6383
VALKEY_TTL_SECONDS=300
VALKEY_CLIENT_CACHE_ENABLED=true
```

## 3. Сборка и запуск

```bash
export $(cat .env | xargs)
make build
./bin/scrapper
./bin/bot
```

## 4. Тесты

```bash
make test
make test-integration-db
make test-integration-app
make test-integration
make test-kafka-e2e
make test-valkey-e2e
```

## 5. Нагрузочные тесты (hw-6)

Базовый запуск:

```bash
make load-test
```

Сценарии:

```bash
# 1) перезапустить scrapper с VALKEY_ENABLED=false
make load-test-no-cache

# 2) перезапустить scrapper с VALKEY_ENABLED=true и VALKEY_CLIENT_CACHE_ENABLED=false
make load-test-valkey

# 3) перезапустить scrapper с VALKEY_ENABLED=true и VALKEY_CLIENT_CACHE_ENABLED=true
make load-test-client-cache
```

Отчёт: [tests/loadtest/report.md](./tests/loadtest/report.md)

## 6. Полезные адреса

- Kafka UI: `http://localhost:8086`
- Schema Registry: `http://localhost:8085`
