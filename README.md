# LinkTracker (hw-10)

## 1. Подготовка инфраструктуры

```bash
make infra-up
```

Поднимаются PostgreSQL, Kafka-кластер (3 брокера), Schema Registry, Kafka UI и Valkey-кластер (3 ноды).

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

AI_KAFKA_INPUT_TOPIC=link.raw-updates
AI_KAFKA_OUTPUT_TOPIC=link.processed-updates
AI_KAFKA_GROUP_ID=link-tracker-agent
AI_FILTER_STOP_WORDS=spam,ads,promo
AI_FILTER_EXCLUDED_AUTHORS=bot-user
AI_FILTER_MIN_LENGTH=20
AI_SUMMARY_THRESHOLD=500
AI_SUMMARIZER_MODE=stub
AI_SUMMARIZER_URL=
AI_SUMMARIZER_TOKEN=
AI_SUMMARIZER_TIMEOUT_SECONDS=10
AI_PRIORITY_HIGH_KEYWORDS=critical,urgent,breaking,security
AI_PRIORITY_LOW_KEYWORDS=minor,typo,chore,docs
AI_GROUPING_WINDOW_MS=30000

OUTBOX_ENABLED=true
OUTBOX_POLL_INTERVAL_SECONDS=2
OUTBOX_BATCH_SIZE=100

VALKEY_ENABLED=true
VALKEY_ADDRS=localhost:6381,localhost:6382,localhost:6383
VALKEY_TTL_SECONDS=300
VALKEY_CLIENT_CACHE_ENABLED=true

HTTP_TIMEOUT_SECONDS=10
HTTP_RETRY_ATTEMPTS=3
HTTP_RETRY_DELAY_SECONDS=1
HTTP_RETRY_STRATEGY=constant
HTTP_RETRYABLE_CODES=500,502,503,504

CIRCUIT_BREAKER_ENABLED=true
CIRCUIT_BREAKER_TIMEOUT_SECONDS=30
CIRCUIT_BREAKER_INTERVAL_SECONDS=30
CIRCUIT_BREAKER_THRESHOLD=0.5
CIRCUIT_BREAKER_MIN_REQUESTS=10

RATE_LIMIT_ENABLED=true
RATE_LIMIT_RATE=10
RATE_LIMIT_BURST=20
FALLBACK_ENABLED=true
```

## 3. Запуск сервисов

```bash
export $(cat .env | xargs)
make build
./bin/scrapper
./bin/agent
./bin/bot
```

Для цепочки `Scrapper -> Agent -> Bot`:
- для `scrapper` используйте `KAFKA_TOPIC=link.raw-updates`
- для `bot` используйте `KAFKA_TOPIC=link.processed-updates`
- `agent` читает из `AI_KAFKA_INPUT_TOPIC`, фильтрует/суммаризирует, назначает приоритет (HIGH/MEDIUM/LOW), группирует по `tgChatId` в окне `AI_GROUPING_WINDOW_MS` и пишет в `AI_KAFKA_OUTPUT_TOPIC`

## 4. Тесты

```bash
make test
make test-integration-db
make test-integration-app
make test-kafka-e2e
make test-agent-e2e
make test-valkey-e2e
```

## 5. Нагрузочные тесты (Valkey)

```bash
make load-test
make load-test-no-cache
make load-test-valkey
make load-test-client-cache
```

Отчёт: [tests/loadtest/report.md](./tests/loadtest/report.md)

Чтобы быстро вывести уже сохранённый markdown-отчёт в консоль, используйте:

```bash
go run ./cmd/report -path tests/loadtest/report.md
```

## 6. Мониторинг

```bash
make infra-up
```

Поднимаются Prometheus, Grafana и Pushgateway вместе с базовой инфраструктурой.

Подробнее про дашборды, алерты и PromQL см. [OBSERVABILITY.md](./OBSERVABILITY.md).

Дальше запустите `scrapper` и `bot` локально или из IDE, а затем откройте:

- Prometheus: `http://localhost:9090`
- Grafana: `http://localhost:3000` (`admin` / `admin`)
- Pushgateway: `http://localhost:9091`

Метрики доступны на сервисах:

- Bot: `http://localhost:8011/metrics`
- Scrapper: `http://localhost:8080/metrics`

Если хотите, чтобы сервисы пушили метрики в Pushgateway, задайте:

```bash
METRICS_PUSHGATEWAY_URL=http://localhost:9091
METRICS_PUSH_INTERVAL_SECONDS=15
```

## 7. Полезные адреса

- Kafka UI: `http://localhost:8086`
- Schema Registry: `http://localhost:8085`
