# Наблюдаемость

## Что входит

- Prometheus для сбора метрик из `/metrics` и Pushgateway.
- Grafana с заранее настроенным дашбордом.
- Pushgateway для периодической отправки метрик из сервисов.
- Правила alerting для доступности сервисов, задержек и использования памяти.

## Как поднять стек

```bash
make infra-up
```

Команда поднимает:

- PostgreSQL
- кластер Kafka
- Schema Registry
- Kafka UI
- кластер Valkey
- Pushgateway
- Prometheus
- Grafana

## Полезные адреса

- Prometheus: `http://localhost:9090`
- Grafana: `http://localhost:3000`
- Pushgateway: `http://localhost:9091`
- Kafka UI: `http://localhost:8086`

## Метрики сервисов

- Bot: `http://localhost:8011/metrics`
- Scrapper: `http://localhost:8080/metrics`

## Режим Pushgateway

Чтобы сервисы периодически отправляли метрики в Pushgateway, задайте:

```bash
METRICS_PUSHGATEWAY_URL=http://localhost:9091
METRICS_PUSH_INTERVAL_SECONDS=15
```

## Примеры PromQL

См. файл [`example_pql.txt`](./example_pql.txt).
