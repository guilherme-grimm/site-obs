package telemetry

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
)

const defaultMetricInterval = 15 * time.Second

var (
	ErrMissingServiceName = errors.New("telemetry: service name is required")
	ErrMissingEndpoint    = errors.New("telemetry: endpoint is required")
)

type options struct {
	serviceName    string
	serviceVersion string
	environment    string
	endpoint       string
	insecure       bool
	metricInterval time.Duration
}

type Option func(*options)

func WithServiceName(name string) Option {
	return func(o *options) { o.serviceName = name }
}

func WithServiceVersion(version string) Option {
	return func(o *options) { o.serviceVersion = version }
}

func WithEnvironment(env string) Option {
	return func(o *options) { o.environment = env }
}

func WithEndpoint(endpoint string) Option {
	return func(o *options) { o.endpoint = endpoint }
}

func WithInsecure(insecure bool) Option {
	return func(o *options) { o.insecure = insecure }
}

func WithMetricInterval(d time.Duration) Option {
	return func(o *options) { o.metricInterval = d }
}

type Shutdown func(context.Context) error

func Setup(ctx context.Context, opts ...Option) (Shutdown, error) {
	o := options{metricInterval: defaultMetricInterval}
	for _, opt := range opts {
		opt(&o)
	}

	if o.serviceName == "" {
		return nil, ErrMissingServiceName
	}

	if o.endpoint == "" {
		return nil, ErrMissingEndpoint
	}

	res, err := newResource(ctx, o)
	if err != nil {
		return nil, err
	}

	var shutdowns []Shutdown

	shutdown := func(ctx context.Context) error {
		errs := make([]error, 0, len(shutdowns))
		for _, fn := range shutdowns {
			errs = append(errs, fn(ctx))
		}

		return errors.Join(errs...)
	}

	tp, err := newTracerProvider(ctx, o, res)
	if err != nil {
		return nil, err
	}

	shutdowns = append(shutdowns, tp.Shutdown)

	mp, err := newMeterProvider(ctx, o, res)
	if err != nil {
		return nil, errors.Join(err, shutdown(ctx))
	}

	shutdowns = append(shutdowns, mp.Shutdown)

	lp, err := newLoggerProvider(ctx, o, res)
	if err != nil {
		return nil, errors.Join(err, shutdown(ctx))
	}

	shutdowns = append(shutdowns, lp.Shutdown)

	otel.SetTracerProvider(tp)
	otel.SetMeterProvider(mp)
	otel.SetLoggerProvider(lp)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	return shutdown, nil
}

func newResource(ctx context.Context, o options) (*resource.Resource, error) {
	res, err := resource.New(ctx,
		resource.WithSchemaURL(semconv.SchemaURL),
		resource.WithTelemetrySDK(),
		resource.WithFromEnv(),
		resource.WithAttributes(
			semconv.ServiceName(o.serviceName),
			semconv.ServiceVersion(o.serviceVersion),
			semconv.DeploymentEnvironmentNameKey.String(o.environment),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("telemetry resource: %w", err)
	}

	return res, nil
}

func newTracerProvider(ctx context.Context, o options, res *resource.Resource) (*sdktrace.TracerProvider, error) {
	opts := []otlptracegrpc.Option{otlptracegrpc.WithEndpoint(o.endpoint)}
	if o.insecure {
		opts = append(opts, otlptracegrpc.WithInsecure())
	}

	exp, err := otlptracegrpc.New(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("telemetry trace exporter: %w", err)
	}

	return sdktrace.NewTracerProvider(
		sdktrace.WithResource(res),
		sdktrace.WithBatcher(exp),
	), nil
}

func newMeterProvider(ctx context.Context, o options, res *resource.Resource) (*sdkmetric.MeterProvider, error) {
	opts := []otlpmetricgrpc.Option{otlpmetricgrpc.WithEndpoint(o.endpoint)}
	if o.insecure {
		opts = append(opts, otlpmetricgrpc.WithInsecure())
	}

	exp, err := otlpmetricgrpc.New(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("telemetry metric exporter: %w", err)
	}

	return sdkmetric.NewMeterProvider(
		sdkmetric.WithResource(res),
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(exp, sdkmetric.WithInterval(o.metricInterval))),
	), nil
}

func newLoggerProvider(ctx context.Context, o options, res *resource.Resource) (*sdklog.LoggerProvider, error) {
	opts := []otlploggrpc.Option{otlploggrpc.WithEndpoint(o.endpoint)}
	if o.insecure {
		opts = append(opts, otlploggrpc.WithInsecure())
	}

	exp, err := otlploggrpc.New(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("telemetry log exporter: %w", err)
	}

	return sdklog.NewLoggerProvider(
		sdklog.WithResource(res),
		sdklog.WithProcessor(sdklog.NewBatchProcessor(exp)),
	), nil
}
