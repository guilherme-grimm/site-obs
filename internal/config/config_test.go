package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/guilherme-grimm/site-obs/internal/config"
)

const validYAML = `service:
  name: site-obs
  environment: test
grpc:
  addr: ":9090"
postgres:
  url: postgres://app@localhost:5432/app?sslmode=disable
otel:
  endpoint: localhost:4317
  insecure: true
`

func writeConfig(t *testing.T, body string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte(body), 0o600))

	return path
}

func TestLoadReadsFile(t *testing.T) {
	t.Parallel()

	cfg, err := config.Load(writeConfig(t, validYAML))
	require.NoError(t, err)

	assert.Equal(t, config.Config{
		Service:  config.Service{Name: "site-obs", Environment: "test"},
		GRPC:     config.GRPC{Addr: ":9090"},
		Postgres: config.Postgres{URL: "postgres://app@localhost:5432/app?sslmode=disable"},
		OTel:     config.OTel{Endpoint: "localhost:4317", Insecure: true},
	}, cfg)
}

func TestLoadEnvOverridesFile(t *testing.T) {
	t.Setenv("SITE_OBS_POSTGRES_URL", "postgres://env@db:5432/env")
	t.Setenv("SITE_OBS_OTEL_INSECURE", "false")

	cfg, err := config.Load(writeConfig(t, validYAML))
	require.NoError(t, err)

	assert.Equal(t, "postgres://env@db:5432/env", cfg.Postgres.URL)
	assert.False(t, cfg.OTel.Insecure)
}

func TestLoadEnvFillsKeyMissingFromFile(t *testing.T) {
	t.Setenv("SITE_OBS_POSTGRES_URL", "postgres://env@db:5432/env")

	body := `service:
  name: site-obs
grpc:
  addr: ":9090"
otel:
  endpoint: localhost:4317
`

	cfg, err := config.Load(writeConfig(t, body))
	require.NoError(t, err)

	assert.Equal(t, "postgres://env@db:5432/env", cfg.Postgres.URL)
}

func TestLoadMissingFile(t *testing.T) {
	t.Parallel()

	_, err := config.Load(filepath.Join(t.TempDir(), "nope.yaml"))
	require.Error(t, err)
}

func TestLoadRejectsMissingRequired(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		body string
		want []error
	}{
		{
			name: "service.name",
			body: "grpc:\n  addr: \":9090\"\npostgres:\n  url: postgres://app@db/app\notel:\n  endpoint: c:4317\n",
			want: []error{config.ErrMissingServiceName},
		},
		{
			name: "grpc.addr",
			body: "service:\n  name: s\npostgres:\n  url: postgres://app@db/app\notel:\n  endpoint: c:4317\n",
			want: []error{config.ErrMissingGRPCAddr},
		},
		{
			name: "postgres.url",
			body: "service:\n  name: s\ngrpc:\n  addr: \":9090\"\notel:\n  endpoint: c:4317\n",
			want: []error{config.ErrMissingPostgresURL},
		},
		{
			name: "otel.endpoint",
			body: "service:\n  name: s\ngrpc:\n  addr: \":9090\"\npostgres:\n  url: postgres://app@db/app\n",
			want: []error{config.ErrMissingOTelEndpoint},
		},
		{
			name: "all",
			body: "service:\n  environment: test\n",
			want: []error{
				config.ErrMissingServiceName,
				config.ErrMissingGRPCAddr,
				config.ErrMissingPostgresURL,
				config.ErrMissingOTelEndpoint,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := config.Load(writeConfig(t, tt.body))
			require.Error(t, err)

			for _, want := range tt.want {
				assert.ErrorIs(t, err, want)
			}
		})
	}
}
