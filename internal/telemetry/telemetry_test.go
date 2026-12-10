package telemetry_test

import (
	"io"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/log"

	"github.com/guilherme-grimm/site-obs/internal/telemetry"
)

const collectorConfig = `receivers:
  otlp:
    protocols:
      grpc:
        endpoint: 0.0.0.0:4317
exporters:
  debug:
    verbosity: detailed
service:
  pipelines:
    traces:
      receivers: [otlp]
      exporters: [debug]
    metrics:
      receivers: [otlp]
      exporters: [debug]
    logs:
      receivers: [otlp]
      exporters: [debug]
`

func startCollector(t *testing.T) (*testcontainers.DockerContainer, string) {
	t.Helper()

	ctx := t.Context()

	ctr, err := testcontainers.Run(ctx, "otel/opentelemetry-collector-contrib:0.166.0",
		testcontainers.WithFiles(testcontainers.ContainerFile{
			Reader:            strings.NewReader(collectorConfig),
			ContainerFilePath: "/etc/otelcol-contrib/config.yaml",
			FileMode:          0o644,
		}),
		testcontainers.WithExposedPorts("4317/tcp"),
		testcontainers.WithWaitStrategy(wait.ForLog("Everything is ready")),
	)
	testcontainers.CleanupContainer(t, ctr)
	require.NoError(t, err)

	endpoint, err := ctr.PortEndpoint(ctx, "4317/tcp", "")
	require.NoError(t, err)

	return ctr, endpoint
}

func collectorLogs(t *testing.T, ctr *testcontainers.DockerContainer) string {
	t.Helper()

	rc, err := ctr.Logs(t.Context())
	require.NoError(t, err)

	defer func() { require.NoError(t, rc.Close()) }()

	b, err := io.ReadAll(rc)
	require.NoError(t, err)

	return string(b)
}

func TestSetupExportsAllSignals(t *testing.T) {
	t.Parallel()

	ctr, endpoint := startCollector(t)

	shutdown, err := telemetry.Setup(t.Context(),
		telemetry.WithServiceName("site-obs-test"),
		telemetry.WithServiceVersion("0.0.0-test"),
		telemetry.WithEnvironment("test"),
		telemetry.WithEndpoint(endpoint),
		telemetry.WithInsecure(true),
	)
	require.NoError(t, err)

	ctx, span := otel.Tracer("test").Start(t.Context(), "probe-span")

	counter, err := otel.Meter("test").Int64Counter("probe_counter")
	require.NoError(t, err)
	counter.Add(ctx, 1)

	var record log.Record
	record.SetBody(attribute.StringValue("probe-log"))
	otel.GetLoggerProvider().Logger("test").Emit(ctx, record)

	span.End()

	require.NoError(t, shutdown(t.Context()))

	want := []string{"probe-span", "probe_counter", "probe-log", "site-obs-test", "deployment.environment.name: Str(test)"}

	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		logs := collectorLogs(t, ctr)
		for _, w := range want {
			assert.Contains(c, logs, w)
		}
	}, 10*time.Second, 250*time.Millisecond)
}

func TestSetupRejectsMissingRequired(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		opts []telemetry.Option
		want error
	}{
		{
			name: "service name",
			opts: []telemetry.Option{telemetry.WithEndpoint("localhost:4317")},
			want: telemetry.ErrMissingServiceName,
		},
		{
			name: "endpoint",
			opts: []telemetry.Option{telemetry.WithServiceName("svc")},
			want: telemetry.ErrMissingEndpoint,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			shutdown, err := telemetry.Setup(t.Context(), tt.opts...)
			require.ErrorIs(t, err, tt.want)
			assert.Nil(t, shutdown)
		})
	}
}
