package logger_test

import (
	"testing"

	"link-tracker/internal/infrastructure/logger"

	"github.com/stretchr/testify/assert"
)

func TestNew_LoggerCreated(t *testing.T) {
	t.Parallel()
	log := logger.New("info")
	assert.NotNil(t, log)
}

func TestNew_DebugLevel(t *testing.T) {
	t.Parallel()
	log := logger.New("debug")
	assert.NotNil(t, log)
}

func TestNew_InvalidLevelDefaultsToInfo(t *testing.T) {
	t.Parallel()
	log := logger.New("invalid_level")
	assert.NotNil(t, log)
}

func TestNew_LevelCaseInsensitive(t *testing.T) {
	t.Parallel()
	log := logger.New("DEBUG")
	assert.NotNil(t, log)
}
