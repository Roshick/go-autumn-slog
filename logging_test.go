package logging_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	logging "github.com/Roshick/go-autumn-slog"
)

type synchronizedBuffer struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

func (b *synchronizedBuffer) Write(value []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.Write(value)
}

func (b *synchronizedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.String()
}

func testLogger(writer *synchronizedBuffer) *slog.Logger {
	return slog.New(slog.NewTextHandler(writer, &slog.HandlerOptions{Level: slog.Level(-100)}))
}

func TestLogging_FluentAttributesAreIsolated(t *testing.T) {
	t.Parallel()

	var output synchronizedBuffer
	base := logging.New().WithLogger(testLogger(&output)).NoCtx()
	sharedLevel := base.Info()

	sharedLevel.With("operation", "first").WithErr(errors.New("failed")).Print("first entry")
	sharedLevel.With("operation", "second").Print("second entry")
	sharedLevel.WithErr(nil).Print("base entry")

	lines := strings.Split(strings.TrimSpace(output.String()), "\n")
	assert.Len(t, lines, 3)
	assert.Contains(t, lines[0], `msg="first entry"`)
	assert.Contains(t, lines[0], "operation=first")
	assert.Contains(t, lines[0], "error=failed")
	assert.Contains(t, lines[1], `msg="second entry"`)
	assert.Contains(t, lines[1], "operation=second")
	assert.NotContains(t, lines[1], "error=")
	assert.Contains(t, lines[2], `msg="base entry"`)
	assert.NotContains(t, lines[2], "operation=")
	assert.NotContains(t, lines[2], "error=")
}

func TestLogging_ContextLoggerTakesPrecedence(t *testing.T) {
	t.Parallel()

	var defaultOutput, contextOutput synchronizedBuffer
	defaultLogger := testLogger(&defaultOutput)
	contextLogger := testLogger(&contextOutput)
	ctx := logging.ContextWithLogger(context.Background(), contextLogger)

	logging.New().WithLogger(defaultLogger).Ctx(ctx).Info().Print("context selected")

	assert.Empty(t, defaultOutput.String())
	assert.Contains(t, contextOutput.String(), `msg="context selected"`)
}

func TestLogging_SharedFluentChainCanBeReusedConcurrently(t *testing.T) {
	t.Parallel()

	const workers = 32
	var output synchronizedBuffer
	sharedLevel := logging.New().WithLogger(testLogger(&output)).NoCtx().Info()
	var wg sync.WaitGroup
	for i := range workers {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			sharedLevel.With("worker", strconv.Itoa(worker)).Print("concurrent entry")
		}(i)
	}
	wg.Wait()

	lines := strings.Split(strings.TrimSpace(output.String()), "\n")
	assert.Len(t, lines, workers)
	seen := make(map[string]bool, workers)
	for _, line := range lines {
		assert.Contains(t, line, `msg="concurrent entry"`)
		var worker string
		for field := range strings.FieldsSeq(line) {
			if after, ok := strings.CutPrefix(field, "worker="); ok {
				worker = after
			}
		}
		assert.NotEmpty(t, worker, "each record should contain its own worker attribute")
		assert.False(t, seen[worker], "worker attributes must not leak between records")
		seen[worker] = true
	}
}

func TestLogging_ForwardsLevelAndFormattedMessage(t *testing.T) {
	t.Parallel()

	var output synchronizedBuffer
	logger := logging.New().WithLogger(testLogger(&output)).NoCtx()
	logger.Info().Print("plain message")
	logger.Warn().Printf("count %d", 2)
	logger.Error().With("request", "r1").Print("failed request")

	lines := strings.Split(strings.TrimSpace(output.String()), "\n")
	assert.Len(t, lines, 3)
	assert.Contains(t, lines[0], `level=INFO msg="plain message"`)
	assert.Contains(t, lines[1], `level=WARN msg="count 2"`)
	assert.Contains(t, lines[2], `level=ERROR msg="failed request" request=r1`)
}

func TestLogging_ConcurrentMessagesRemainDistinct(t *testing.T) {
	t.Parallel()

	var output synchronizedBuffer
	logger := logging.New().WithLogger(testLogger(&output)).NoCtx()
	const count = 4
	var wg sync.WaitGroup
	for i := range count {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			logger.Info().Printf("entry-%d", index)
		}(i)
	}
	wg.Wait()

	lines := strings.Split(strings.TrimSpace(output.String()), "\n")
	assert.Len(t, lines, count)
	for i := range count {
		found := false
		for _, line := range lines {
			if strings.Contains(line, fmt.Sprintf("level=INFO msg=entry-%d", i)) {
				found = true
				break
			}
		}
		assert.True(t, found, "missing message for entry %d", i)
	}
}

func TestLoggingAllLevelMethodsProduceRecords(t *testing.T) {
	t.Parallel()

	var output synchronizedBuffer
	base := logging.New().WithLogger(testLogger(&output)).NoCtx()
	base.Trace().Print("trace entry")
	base.Debug().Print("debug entry")
	base.Fatal().Print("fatal entry")
	base.Panic().Print("panic entry")

	lines := strings.Split(strings.TrimSpace(output.String()), "\n")
	assert.Len(t, lines, 4)
	assert.Contains(t, lines[0], `msg="trace entry"`)
	assert.Contains(t, lines[1], `msg="debug entry"`)
	assert.Contains(t, lines[2], `msg="fatal entry"`)
	assert.Contains(t, lines[3], `msg="panic entry"`)
}

func TestNewLoggerFromEnv(t *testing.T) {
	t.Setenv("LOG_STYLE", "JSON")
	jsonLogger, err := logging.NewLoggerFromEnv()
	require.NoError(t, err)
	assert.NotNil(t, jsonLogger)

	t.Setenv("LOG_STYLE", "PLAIN")
	plainLogger, err := logging.NewLoggerFromEnv()
	require.NoError(t, err)
	assert.NotNil(t, plainLogger)

	t.Setenv("LOG_STYLE", "bogus")
	failedLogger, err := logging.NewLoggerFromEnv()
	require.Error(t, err)
	assert.Nil(t, failedLogger)
}
