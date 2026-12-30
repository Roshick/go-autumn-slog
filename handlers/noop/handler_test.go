package noophandler_test

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	noophandler "github.com/Roshick/go-autumn-slog/handlers/noop"
)

func TestNoopHandlerDiscardsEverything(t *testing.T) {
	t.Parallel()

	h := noophandler.New()
	require.NotNil(t, h)

	assert.False(t, h.Enabled(context.Background(), slog.LevelInfo), "the noop handler must never be enabled")
	assert.NoError(t, h.Handle(context.Background(), slog.NewRecord(time.Now(), slog.LevelInfo, "discarded", 0)))
}

func TestNoopHandlerReturnsItselfForChaining(t *testing.T) {
	t.Parallel()

	h := noophandler.New()
	assert.Same(t, h, h.WithAttrs([]slog.Attr{slog.String("key", "value")}))
	assert.Same(t, h, h.WithGroup("group"))
}
