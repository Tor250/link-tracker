# LinkTracker (hw-7)

Scrapper и Bot поддерживают доставку уведомлений:
- `kafka` (по умолчанию)
- `http` / `grpc`

Реализовано:
- retry + DLQ в Bot consumer
- Transactional Outbox в Scrapper
- JSON и Avro (через Schema Registry)
- Кэширование запросов GET /list через Valkey кластер
- Per-user кэширование на основе заголовка Tg-Chat-Id
- Инвалидация кэша при добавлении/удалении ссылок
- Timeout/Retry/Circuit Breaker для исходящих HTTP-запросов
- Rate Limiting для Scrapper API
- Fallback отправки уведомлений HTTP -> Kafka

## 1. Запуск инфраструктуры

```bash
make infra-up
```

Инфраструктура включает:
- PostgreSQL 16
- Kafka кластер (3 брокера) + Zookeeper + Schema Registry
- Valkey кластер (3 ноды) для кэширования
- Kafka UI

## 2. Конфигурация

Создайте `.env`:

```bash
# Основные настройки
APP_TELEGRAM_TOKEN=your_telegram_bot_token
LOG_LEVEL=info
DATABASE_URL=postgres://postgres:postgres@localhost:5432/link_tracker?sslmode=disable
ACCESS_TYPE=sql

# Адреса серверов
SCRAPPER_HTTP_ADDR=:8080
SCRAPPER_GRPC_ADDR=:8090
BOT_HTTP_ADDR=:8081
BOT_GRPC_ADDR=:8091

# Транспорт
SCRAPPER_TRANSPORT=http
BOT_TRANSPORT=kafka

# Kafka
KAFKA_BROKERS=localhost:9092,localhost:9093,localhost:9094
KAFKA_TOPIC=link-updates
KAFKA_DLQ_TOPIC=link-updates-dlq
KAFKA_GROUP_ID=link-tracker-bot
KAFKA_MESSAGE_FORMAT=json
KAFKA_SCHEMA_REGISTRY_URL=http://localhost:8085
KAFKA_MAX_RETRIES=3
KAFKA_RETRY_BACKOFF_SECONDS=2

# Outbox
OUTBOX_ENABLED=true
OUTBOX_POLL_INTERVAL_SECONDS=2
OUTBOX_BATCH_SIZE=100

# Valkey (кэширование)
VALKEY_ENABLED=true
VALKEY_ADDRS=localhost:6381,localhost:6382,localhost:6383
VALKEY_TTL_SECONDS=300

# Resilience patterns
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

## 5. Valkey кэширование

### Архитектура кэширования

Кэширование реализовано для эндпоинта `GET /list`:
- **Ключ кэша**: формируется на основе заголовка `Tg-Chat-Id` в формате `list:chat:{chatID}`
- **Значение**: JSON-сериализованный список ссылок
- **TTL**: настраивается через `VALKEY_TTL_SECONDS` (по умолчанию 5 минут)
- **Invalidation**: кэш автоматически инвалидируется при добавлении/удалении ссылок для конкретного чата

### Пример запроса с кэшированием

```bash
curl -H "Tg-Chat-Id: 123" http://localhost:8080/list
```

### Valkey кластер

Docker Compose разворачивает отказоустойчивый кластер из 3 нод:
- `valkey-1:6379` (порт 6381 наружу)
- `valkey-2:6379` (порт 6382 наружу)
- `valkey-3:6379` (порт 6383 наружу)

Кластер инициализируется автоматически при старте.

## 6. Тесты

```bash
make test
make test-integration-db
make test-integration-app
make test-integration
make test-kafka-e2e
make test-valkey-e2e
```

### Интеграционные тесты Valkey

Тест `TestValkeyCache_E2E` проверяет:
1. Кэширование ответов GET /list
2. Использование кэша при повторных запросах
3. Инвалидацию кэша при добавлении ссылки
4. Работу с Valkey кластером через Testcontainers

### Тесты resilience (hw-7)

```bash
go test ./internal/infrastructure/client ./internal/infrastructure/httpserver -count=1
```

## 7. Нагрузочное тестирование

Нагрузочное тестирование реализовано через Go-скрипт.

### Запуск

```bash
make load-test
```

Или напрямую:

```bash
go run ./tests/loadtest/main.go -addr=http://localhost:8080 -duration=5m -threads=8
```

### Параметры теста

- **Потоки**: 8 параллельных пользователей
- **Ramp-up**: 60 секунд
- **Длительность**: 5 минут (настраивается)
- **Соотношение операций**:
  - 99% - GET /list (чтение с кэшем)
  - 1% - POST /links (запись с инвалидацией)

### Отчёт о производительности

См. [tests/loadtest/report.md](./tests/loadtest/report.md)

## 8. GUI инструменты

- **Kafka UI**: `http://localhost:8086`
- **Redis Insight** (для Valkey): можно подключить к любому узлу кластера
