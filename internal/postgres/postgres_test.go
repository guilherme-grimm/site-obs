package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/guilherme-grimm/site-obs/internal/postgres"
)

func startPostgres(t *testing.T) string {
	t.Helper()

	ctx := t.Context()

	ctr, err := tcpostgres.Run(ctx, "postgres:18-alpine",
		tcpostgres.WithDatabase("site_obs"),
		tcpostgres.WithUsername("site_obs"),
		tcpostgres.WithPassword("site_obs"),
		tcpostgres.BasicWaitStrategies(),
	)
	testcontainers.CleanupContainer(t, ctr)
	require.NoError(t, err)

	url, err := ctr.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)

	return url
}

func TestNew(t *testing.T) {
	t.Parallel()

	url := startPostgres(t)

	t.Run("connects and applies options", func(t *testing.T) {
		t.Parallel()

		pool, err := postgres.New(t.Context(), url,
			postgres.WithMaxConns(7),
			postgres.WithMinConns(2),
			postgres.WithMaxConnLifetime(time.Minute),
		)
		require.NoError(t, err)
		t.Cleanup(pool.Close)

		var one int
		require.NoError(t, pool.QueryRow(t.Context(), "select 1").Scan(&one))
		assert.Equal(t, 1, one)

		cfg := pool.Config()
		assert.Equal(t, int32(7), cfg.MaxConns)
		assert.Equal(t, int32(2), cfg.MinConns)
		assert.Equal(t, time.Minute, cfg.MaxConnLifetime)
	})

	t.Run("traces queries", func(t *testing.T) {
		t.Parallel()

		recorder := tracetest.NewSpanRecorder()
		tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))

		pool, err := postgres.New(t.Context(), url, postgres.WithTracerProvider(tp))
		require.NoError(t, err)
		t.Cleanup(pool.Close)

		ctx, parent := tp.Tracer("test").Start(t.Context(), "parent")
		_, err = pool.Exec(ctx, "select pg_sleep(0)")
		parent.End()
		require.NoError(t, err)

		var statements []string

		for _, span := range recorder.Ended() {
			if span.Parent().SpanID() != parent.SpanContext().SpanID() {
				continue
			}

			for _, attr := range span.Attributes() {
				if attr.Key == "db.query.text" || attr.Key == "db.statement" {
					statements = append(statements, attr.Value.AsString())
				}
			}
		}

		assert.Contains(t, statements, "select pg_sleep(0)")
	})
}

func TestNewErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		url  string
	}{
		{name: "invalid url", url: "://nope"},
		{name: "unreachable", url: "postgres://u@127.0.0.1:1/db?sslmode=disable&connect_timeout=1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()

			pool, err := postgres.New(ctx, tt.url)
			require.Error(t, err)
			assert.Nil(t, pool)
		})
	}
}
