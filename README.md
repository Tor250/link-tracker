# LinkTracker (hw-5)

Scrapper и Bot поддерживают доставку уведомлений:
- `kafka` (по умолчанию)
- `http` / `grpc`

Реализовано:
- retry + DLQ в Bot consumer
- Transactional Outbox в Scrapper
- JSON и Avro (через Schema Registry)

## 1. Запуск инфраструктуры

```bash
make infra-up
```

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
```

## 3. Запуск приложения

```bash
export $(cat .env | xargs)
make build
./bin/scrapper
./bin/bot
```

## 4. Настройки Kafka-топиков

Топики создаются скриптом `scripts/create-kafka-topics.sh`:
- `link-updates`: `partitions=6`, `replication-factor=3`, `min.insync.replicas=2`
- `link-updates-dlq`: `partitions=3`, `replication-factor=3`, `min.insync.replicas=2`

Причина выбора:
- `replication-factor=3` для устойчивости к отказу брокера
- `min.insync.replicas=2` + `acks=all` для надёжной записи
- больше партиций в основном топике для масштабирования обработки

## 5. Тесты

```bash
make test
make test-integration-db
make test-integration
make test-kafka-e2e
```

Kafka UI: `http://localhost:8086`
