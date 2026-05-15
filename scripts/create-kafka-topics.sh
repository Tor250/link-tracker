#!/usr/bin/env bash
set -euo pipefail

BOOTSTRAP_SERVERS="${KAFKA_BOOTSTRAP_SERVERS:-kafka-1:29092,kafka-2:29092,kafka-3:29092}"
TOPIC_UPDATES="${KAFKA_TOPIC:-link-updates}"
TOPIC_RAW="${AI_KAFKA_INPUT_TOPIC:-link.raw-updates}"
TOPIC_PROCESSED="${AI_KAFKA_OUTPUT_TOPIC:-link.processed-updates}"
TOPIC_DLQ="${KAFKA_DLQ_TOPIC:-link-updates-dlq}"

echo "Creating Kafka topics on ${BOOTSTRAP_SERVERS}..."

kafka-topics --bootstrap-server "${BOOTSTRAP_SERVERS}" \
  --create --if-not-exists \
  --topic "${TOPIC_UPDATES}" \
  --partitions 6 \
  --replication-factor 3 \
  --config min.insync.replicas=2 \
  --config cleanup.policy=delete \
  --config retention.ms=604800000

kafka-topics --bootstrap-server "${BOOTSTRAP_SERVERS}" \
  --create --if-not-exists \
  --topic "${TOPIC_RAW}" \
  --partitions 6 \
  --replication-factor 3 \
  --config min.insync.replicas=2 \
  --config cleanup.policy=delete \
  --config retention.ms=604800000

kafka-topics --bootstrap-server "${BOOTSTRAP_SERVERS}" \
  --create --if-not-exists \
  --topic "${TOPIC_PROCESSED}" \
  --partitions 6 \
  --replication-factor 3 \
  --config min.insync.replicas=2 \
  --config cleanup.policy=delete \
  --config retention.ms=604800000

kafka-topics --bootstrap-server "${BOOTSTRAP_SERVERS}" \
  --create --if-not-exists \
  --topic "${TOPIC_DLQ}" \
  --partitions 3 \
  --replication-factor 3 \
  --config min.insync.replicas=2 \
  --config cleanup.policy=delete \
  --config retention.ms=1209600000

echo "Topics ensured:"
kafka-topics --bootstrap-server "${BOOTSTRAP_SERVERS}" --describe --topic "${TOPIC_UPDATES}"
kafka-topics --bootstrap-server "${BOOTSTRAP_SERVERS}" --describe --topic "${TOPIC_RAW}"
kafka-topics --bootstrap-server "${BOOTSTRAP_SERVERS}" --describe --topic "${TOPIC_PROCESSED}"
kafka-topics --bootstrap-server "${BOOTSTRAP_SERVERS}" --describe --topic "${TOPIC_DLQ}"
