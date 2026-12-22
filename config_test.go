package logging_test

import (
	"bytes"
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	logging "github.com/Roshick/go-autumn-slog"
	"github.com/Roshick/go-autumn-slog/level"
)

func TestObtainDefaultConfig_TextHandler(t *testing.T) {
	t.Setenv("LOG_LEVEL", "FATAL")
	t.Setenv("LOG_TIME_TRANSFORMER", "ZERO")
	t.Setenv("LOG_ATTRIBUTE_KEY_MAPPINGS", `{"time": "@timestamp"}`)

	config := logging.NewConfig()

	err := config.ObtainValuesFromEnv()
	require.NoError(t, err)
	assert.Equal(t, level.Fatal, config.HandlerOptions().Level)

	result := bytes.NewBuffer(nil)
	handler := slog.NewTextHandler(result, config.HandlerOptions())
	logger := slog.New(handler)
	logger.Log(context.Background(), level.Panic, "this is a test")
	assert.Equal(t, "@timestamp=0001-01-01T00:00:00.000Z level=PANIC msg=\"this is a test\"\n", result.String())
}

func TestObtainDefaultConfig_JSONHandler(t *testing.T) {
	t.Setenv("LOG_LEVEL", "FATAL")
	t.Setenv("LOG_TIME_TRANSFORMER", "ZERO")
	t.Setenv("LOG_ATTRIBUTE_KEY_MAPPINGS", `{"time": "@timestamp"}`)

	config := logging.NewConfig()

	err := config.ObtainValuesFromEnv()
	require.NoError(t, err)
	assert.Equal(t, level.Fatal, config.HandlerOptions().Level)

	result := bytes.NewBuffer(nil)
	handler := slog.NewJSONHandler(result, config.HandlerOptions())
	logger := slog.New(handler)
	logger.Log(context.Background(), level.Panic, "this is a test")
	assert.JSONEq(
		t,
		"{\"@timestamp\":\"0001-01-01T00:00:00Z\",\"level\":\"PANIC\",\"msg\":\"this is a test\"}\n",
		result.String(),
	)
}

func TestHandlerOptions_HandlesDirectConfigAndApplicationFields(t *testing.T) {
	t.Parallel()

	config := logging.NewConfig()
	config.LogAttributeKeyMappings = map[string]string{
		"time":  "@timestamp",
		"level": "log.level",
	}
	options := config.HandlerOptions()

	timestamp := time.Date(2026, time.December, 18, 12, 30, 0, 0, time.FixedZone("test", 3600))
	transformedTime := options.ReplaceAttr(nil, slog.Time(slog.TimeKey, timestamp))
	assert.Equal(t, "@timestamp", transformedTime.Key)
	assert.Equal(t, timestamp, transformedTime.Value.Time(), "nil transformer should leave timestamps unchanged")

	stringTime := options.ReplaceAttr(nil, slog.String(slog.TimeKey, "application time"))
	assert.Equal(t, "@timestamp", stringTime.Key)
	assert.Equal(t, "application time", stringTime.Value.Any())

	for _, groups := range [][]string{nil, {"details"}} {
		applicationLevel := options.ReplaceAttr(groups, slog.String(slog.LevelKey, "beginner"))
		assert.Equal(t, "log.level", applicationLevel.Key)
		assert.Equal(t, "beginner", applicationLevel.Value.Any())
	}

	actualLevel := options.ReplaceAttr(nil, slog.Any(slog.LevelKey, slog.LevelWarn))
	assert.Equal(t, "log.level", actualLevel.Key)
	assert.Equal(t, "WARN", actualLevel.Value.Any())
}

func TestObtainValuesFromEnv_RejectsInvalidConfiguration(t *testing.T) {
	tests := map[string]struct {
		key   string
		value string
	}{
		"invalid log level":          {key: "LOG_LEVEL", value: "LOUD"},
		"invalid time transformer":   {key: "LOG_TIME_TRANSFORMER", value: "LOCAL"},
		"invalid key mapping object": {key: "LOG_ATTRIBUTE_KEY_MAPPINGS", value: "not-json"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Setenv(test.key, test.value)
			err := logging.NewConfig().ObtainValuesFromEnv()
			assert.Error(t, err)
		})
	}
}
