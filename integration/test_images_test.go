//go:build integration

package integration_test

import (
	"os"
	"strings"
)

const (
	defaultKafkaImage  = "docker.io/confluentinc/confluent-local:7.5.0"
	defaultValkeyImage = "docker.io/valkey/valkey:7.2-alpine"
)

func imageFromEnv(key, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	return value
}

func kafkaImage() string {
	return imageFromEnv("KAFKA_TEST_IMAGE", defaultKafkaImage)
}

func valkeyImage() string {
	return imageFromEnv("VALKEY_IMAGE", defaultValkeyImage)
}
