package callbackhandler_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	callbackhandler "github.com/Roshick/go-autumn-slog/handlers/callback"
)

type testContextKey struct{}

func newTestHandler(writer io.Writer, level slog.Level) slog.Handler {
	return slog.NewTextHandler(writer, &slog.HandlerOptions{
		Level: level,
		ReplaceAttr: func(_ []string, attr slog.Attr) slog.Attr {
			if attr.Key == slog.TimeKey {
				attr.Value = slog.TimeValue(time.Time{})
			}
			return attr
		},
	})
}

func TestHandler_RegisterContextCallback_AddsContextValueToAttribute(t *testing.T) {
	t.Parallel()

	result := bytes.NewBuffer(nil)
	testHandler := newTestHandler(result, slog.LevelInfo)
	callbackHandler := callbackhandler.New(testHandler)
	err := callbackHandler.RegisterContextCallback(func(ctx context.Context, record *slog.Record) error {
		record.Add("some-attr-key", ctx.Value(testContextKey{}))
		return nil
	}, "test")
	require.NoError(t, err)

	logger := slog.New(callbackHandler)
	ctx := context.Background()
	ctx = context.WithValue(ctx, testContextKey{}, "some-attr-value")
	logger.InfoContext(ctx, "this is a test")
	assert.Equal(
		t,
		"time=0001-01-01T00:00:00.000Z level=INFO msg=\"this is a test\" some-attr-key=some-attr-value\n",
		result.String(),
	)
}

func TestHandler_RegisterContextCallback_ProducesErrorOnDuplicateCallbackRegistration(t *testing.T) {
	t.Parallel()

	result := bytes.NewBuffer(nil)
	testHandler := newTestHandler(result, slog.LevelInfo)
	callbackHandler := callbackhandler.New(testHandler)
	err := callbackHandler.RegisterContextCallback(func(_ context.Context, _ *slog.Record) error {
		return nil
	}, "test")
	require.NoError(t, err)
	err = callbackHandler.RegisterContextCallback(func(_ context.Context, _ *slog.Record) error {
		return nil
	}, "test")
	assert.Errorf(t, err, "failed to register callback with key test: callback with such key already exists")
}

func TestHandler_RegisterContextCallback_OnlyOneConcurrentRegistrationSucceeds(t *testing.T) {
	t.Parallel()

	callbackHandler := callbackhandler.New(newTestHandler(io.Discard, slog.LevelInfo))
	const registrations = 32
	start := make(chan struct{})
	results := make(chan error, registrations)
	var wg sync.WaitGroup
	for range registrations {
		wg.Go(func() {
			<-start
			results <- callbackHandler.RegisterContextCallback(func(context.Context, *slog.Record) error {
				return nil
			}, "shared-key")
		})
	}
	close(start)
	wg.Wait()
	close(results)

	succeeded := 0
	for err := range results {
		if err == nil {
			succeeded++
		} else {
			//nolint:testifylint // require would abort the loop before the final succeeded-count assertion runs.
			assert.ErrorContains(t, err, "callback with such key already exists")
		}
	}
	assert.Equal(t, 1, succeeded)
}

func TestHandler_CallbackErrorDropsRecord(t *testing.T) {
	t.Parallel()

	t.Run("direct Handle returns the callback error", func(t *testing.T) {
		t.Parallel()

		var output bytes.Buffer
		callbackHandler := callbackhandler.New(newTestHandler(&output, slog.LevelInfo))
		callbackErr := errors.New("reject record")
		require.NoError(t, callbackHandler.RegisterContextCallback(func(context.Context, *slog.Record) error {
			return callbackErr
		}, "reject"))

		err := callbackHandler.Handle(context.Background(), slog.NewRecord(time.Now(), slog.LevelInfo, "dropped", 0))
		require.ErrorIs(t, err, callbackErr)
		assert.Empty(t, output.String(), "records with callback errors must not reach the wrapped handler")
	})

	t.Run("slog.Logger drops the record without exposing the error", func(t *testing.T) {
		t.Parallel()

		var output bytes.Buffer
		callbackHandler := callbackhandler.New(newTestHandler(&output, slog.LevelInfo))
		require.NoError(t, callbackHandler.RegisterContextCallback(func(context.Context, *slog.Record) error {
			return errors.New("reject record")
		}, "reject"))

		assert.NotPanics(t, func() {
			slog.New(callbackHandler).Info("dropped")
		})
		assert.Empty(t, output.String(), "slog.Logger does not expose Handle errors and the record is dropped")
	})
}

func TestHandler_DeregisterContextCallback(t *testing.T) {
	t.Parallel()

	result := bytes.NewBuffer(nil)
	testHandler := newTestHandler(result, slog.LevelInfo)
	callbackHandler := callbackhandler.New(testHandler)
	err := callbackHandler.RegisterContextCallback(func(ctx context.Context, record *slog.Record) error {
		record.Add("some-attr-key", ctx.Value(testContextKey{}))
		return nil
	}, "test")
	require.NoError(t, err)
	callbackHandler.DeregisterContextCallback("test")

	logger := slog.New(callbackHandler)
	ctx := context.Background()
	ctx = context.WithValue(ctx, testContextKey{}, "some-attr-value")
	logger.InfoContext(ctx, "this is a test")
	assert.Equal(t, "time=0001-01-01T00:00:00.000Z level=INFO msg=\"this is a test\"\n", result.String())
}

func TestHandler_Enabled(t *testing.T) {
	t.Parallel()

	result := bytes.NewBuffer(nil)
	testHandler := newTestHandler(result, slog.LevelWarn)
	callbackHandler := callbackhandler.New(testHandler)

	logger := slog.New(callbackHandler)
	assert.False(t, logger.Enabled(context.TODO(), slog.LevelInfo))
}

func TestHandler_WithAttrs(t *testing.T) {
	t.Parallel()

	result := bytes.NewBuffer(nil)
	testHandler := newTestHandler(result, slog.LevelInfo)
	callbackHandler := callbackhandler.New(testHandler)

	logger := slog.New(callbackHandler).With("some-attr-key", "some-attr-value")
	logger.Info("this is a test")
	assert.Equal(
		t,
		"time=0001-01-01T00:00:00.000Z level=INFO msg=\"this is a test\" some-attr-key=some-attr-value\n",
		result.String(),
	)
}

func TestHandler_WithAttrs_InheritsIndependentCallbacks1(t *testing.T) {
	t.Parallel()

	result := bytes.NewBuffer(nil)
	testHandler := newTestHandler(result, slog.LevelInfo)
	callbackHandler := callbackhandler.New(testHandler)
	err := callbackHandler.RegisterContextCallback(func(_ context.Context, record *slog.Record) error {
		record.Add("some-attr-key", "some-attr-value")
		return nil
	}, "test")
	require.NoError(t, err)

	loggerParent := slog.New(callbackHandler)
	loggerChild := loggerParent.With("some-other-attr-key", "some-other-attr-value")
	callbackHandler.DeregisterContextCallback("test")
	loggerChild.Info("this is a test")
	assert.Equal(
		t,
		"time=0001-01-01T00:00:00.000Z level=INFO msg=\"this is a test\" some-other-attr-key=some-other-attr-value some-attr-key=some-attr-value\n",
		result.String(),
	)
}

func TestHandler_WithAttrs_InheritsIndependentCallbacks2(t *testing.T) {
	t.Parallel()

	result := bytes.NewBuffer(nil)
	testHandler := newTestHandler(result, slog.LevelInfo)
	callbackHandlerParent := callbackhandler.New(testHandler)

	loggerParent := slog.New(callbackHandlerParent)
	loggerChild := loggerParent.With("some-other-attr-key", "some-other-attr-value")

	callbackHandlerChild, ok := loggerChild.Handler().(*callbackhandler.Handler)
	assert.True(t, ok)
	err := callbackHandlerChild.RegisterContextCallback(func(_ context.Context, record *slog.Record) error {
		record.Add("some-attr-key", "some-attr-value")
		return nil
	}, "test")
	require.NoError(t, err)

	loggerParent.Info("this is a test")
	assert.Equal(t, "time=0001-01-01T00:00:00.000Z level=INFO msg=\"this is a test\"\n", result.String())
}

func TestHandler_WithGroup(t *testing.T) {
	t.Parallel()

	result := bytes.NewBuffer(nil)
	testHandler := newTestHandler(result, slog.LevelInfo)
	callbackHandler := callbackhandler.New(testHandler)

	logger := slog.New(callbackHandler).WithGroup("some-group").With("some-attr-key", "some-attr-value")
	logger.Info("this is a test")
	assert.Equal(
		t,
		"time=0001-01-01T00:00:00.000Z level=INFO msg=\"this is a test\" some-group.some-attr-key=some-attr-value\n",
		result.String(),
	)
}

func TestHandler_WithGroup_InheritsIndependentCallbacks1(t *testing.T) {
	t.Parallel()

	result := bytes.NewBuffer(nil)
	testHandler := newTestHandler(result, slog.LevelInfo)
	callbackHandler := callbackhandler.New(testHandler)
	err := callbackHandler.RegisterContextCallback(func(_ context.Context, record *slog.Record) error {
		record.Add("some-attr-key", "some-attr-value")
		return nil
	}, "test")
	require.NoError(t, err)

	loggerParent := slog.New(callbackHandler)
	loggerChild := loggerParent.WithGroup("some-group")
	callbackHandler.DeregisterContextCallback("test")
	loggerChild.Info("this is a test")
	assert.Equal(
		t,
		"time=0001-01-01T00:00:00.000Z level=INFO msg=\"this is a test\" some-group.some-attr-key=some-attr-value\n",
		result.String(),
	)
}

func TestHandler_WithGroup_InheritsIndependentCallbacks2(t *testing.T) {
	t.Parallel()

	result := bytes.NewBuffer(nil)
	testHandler := newTestHandler(result, slog.LevelInfo)
	callbackHandlerParent := callbackhandler.New(testHandler)

	loggerParent := slog.New(callbackHandlerParent)
	loggerChild := loggerParent.WithGroup("some-group")

	callbackHandlerChild, ok := loggerChild.Handler().(*callbackhandler.Handler)
	assert.True(t, ok)
	err := callbackHandlerChild.RegisterContextCallback(func(_ context.Context, record *slog.Record) error {
		record.Add("some-attr-key", "some-attr-value")
		return nil
	}, "test")
	require.NoError(t, err)

	loggerParent.Info("this is a test")
	assert.Equal(t, "time=0001-01-01T00:00:00.000Z level=INFO msg=\"this is a test\"\n", result.String())
}
