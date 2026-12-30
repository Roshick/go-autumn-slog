package level_test

import (
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Roshick/go-autumn-slog/level"
)

func TestParseLogLevel(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		input string
		want  level.LogLevel
	}{
		{"TRACE", level.LogLevel(level.Trace)},
		{"DEBUG", level.LogLevel(slog.LevelDebug)},
		{"INFO", level.LogLevel(slog.LevelInfo)},
		{"WARN", level.LogLevel(slog.LevelWarn)},
		{"ERROR", level.LogLevel(slog.LevelError)},
		{"FATAL", level.LogLevel(level.Fatal)},
		{"PANIC", level.LogLevel(level.Panic)},
		{"SILENT", level.LogLevel(level.Silent)},
	} {
		got, err := level.ParseLogLevel(testCase.input)
		require.NoError(t, err, testCase.input)
		assert.Equal(t, testCase.want, got, testCase.input)
	}
}

func TestParseLogLevelRejectsUnknown(t *testing.T) {
	t.Parallel()

	got, err := level.ParseLogLevel("bogus")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "bogus")
	assert.Equal(t, level.LogLevel(level.Silent), got, "an unknown level must fall back to Silent")
}

func TestLogLevelToString(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		input level.LogLevel
		want  string
	}{
		{level.LogLevel(level.Trace), "TRACE"},
		{level.LogLevel(slog.LevelDebug), "DEBUG"},
		{level.LogLevel(slog.LevelInfo), "INFO"},
		{level.LogLevel(slog.LevelWarn), "WARN"},
		{level.LogLevel(slog.LevelError), "ERROR"},
		{level.LogLevel(level.Fatal), "FATAL"},
		{level.LogLevel(level.Panic), "PANIC"},
		{level.LogLevel(level.Silent), "SILENT"},
	} {
		assert.Equal(t, testCase.want, level.LogLevelToString(testCase.input), testCase.want)
	}
}

func TestLogLevelToStringRejectsUnknown(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "UNKNOWN", level.LogLevelToString(level.LogLevel(42)))
}

func TestParseLogLevelRoundTrip(t *testing.T) {
	t.Parallel()

	for _, input := range []string{"TRACE", "DEBUG", "INFO", "WARN", "ERROR", "FATAL", "PANIC", "SILENT"} {
		parsed, err := level.ParseLogLevel(input)
		require.NoError(t, err)
		assert.Equal(t, input, level.LogLevelToString(parsed))
	}
}
