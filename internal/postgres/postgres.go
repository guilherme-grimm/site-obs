package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/exaring/otelpgx"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
)

type options struct {
	maxConns        int32
	minConns        int32
	maxConnLifetime time.Duration
	tracerProvider  trace.TracerProvider
	meterProvider   metric.MeterProvider
}

type Option func(*options)

func WithMaxConns(n int32) Option {
	return func(o *options) { o.maxConns = n }
}

func WithMinConns(n int32) Option {
	return func(o *options) { o.minConns = n }
}

func WithMaxConnLifetime(d time.Duration) Option {
	return func(o *options) { o.maxConnLifetime = d }
}

func WithTracerProvider(tp trace.TracerProvider) Option {
	return func(o *options) { o.tracerProvider = tp }
}

func WithMeterProvider(mp metric.MeterProvider) Option {
	return func(o *options) { o.meterProvider = mp }
}

func New(ctx context.Context, url string, opts ...Option) (*pgxpool.Pool, error) {
	o := options{
		tracerProvider: otel.GetTracerProvider(),
		meterProvider:  otel.GetMeterProvider(),
	}
	for _, opt := range opts {
		opt(&o)
	}

	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("parse postgres url: %w", err)
	}

	if o.maxConns > 0 {
		cfg.MaxConns = o.maxConns
	}

	if o.minConns > 0 {
		cfg.MinConns = o.minConns
	}

	if o.maxConnLifetime > 0 {
		cfg.MaxConnLifetime = o.maxConnLifetime
	}

	cfg.ConnConfig.Tracer = otelpgx.NewTracer(
		otelpgx.WithTracerProvider(o.tracerProvider),
		otelpgx.WithMeterProvider(o.meterProvider),
	)

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create postgres pool: %w", err)
	}

	err = pool.Ping(ctx)
	if err != nil {
		pool.Close()

		return nil, fmt.Errorf("ping postgres: %w", err)
	}

	err = otelpgx.RecordStats(pool, otelpgx.WithStatsMeterProvider(o.meterProvider))
	if err != nil {
		pool.Close()

		return nil, fmt.Errorf("record postgres pool stats: %w", err)
	}

	return pool, nil
}
