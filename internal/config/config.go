package config

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/viper"
)

const envPrefix = "SITE_OBS"

type Config struct {
	Service  Service  `mapstructure:"service"`
	GRPC     GRPC     `mapstructure:"grpc"`
	Postgres Postgres `mapstructure:"postgres"`
	OTel     OTel     `mapstructure:"otel"`
}

type Service struct {
	Name        string `mapstructure:"name"`
	Environment string `mapstructure:"environment"`
}

type GRPC struct {
	Addr string `mapstructure:"addr"`
}

type Postgres struct {
	URL string `mapstructure:"url"`
}

type OTel struct {
	Endpoint string `mapstructure:"endpoint"`
	Insecure bool   `mapstructure:"insecure"`
}

var (
	ErrMissingServiceName  = errors.New("service.name is required")
	ErrMissingGRPCAddr     = errors.New("grpc.addr is required")
	ErrMissingPostgresURL  = errors.New("postgres.url is required")
	ErrMissingOTelEndpoint = errors.New("otel.endpoint is required")
)

func Load(path string) (Config, error) {
	v := viper.New()
	v.SetConfigFile(path)
	v.SetEnvPrefix(envPrefix)
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	for _, key := range []string{
		"service.name",
		"service.environment",
		"grpc.addr",
		"postgres.url",
		"otel.endpoint",
		"otel.insecure",
	} {
		v.SetDefault(key, nil)
	}

	err := v.ReadInConfig()
	if err != nil {
		return Config{}, fmt.Errorf("read config %q: %w", path, err)
	}

	var cfg Config

	err = v.Unmarshal(&cfg)
	if err != nil {
		return Config{}, fmt.Errorf("decode config %q: %w", path, err)
	}

	err = cfg.validate()
	if err != nil {
		return Config{}, fmt.Errorf("validate config %q: %w", path, err)
	}

	return cfg, nil
}

func (c Config) validate() error {
	var errs []error

	if c.Service.Name == "" {
		errs = append(errs, ErrMissingServiceName)
	}

	if c.GRPC.Addr == "" {
		errs = append(errs, ErrMissingGRPCAddr)
	}

	if c.Postgres.URL == "" {
		errs = append(errs, ErrMissingPostgresURL)
	}

	if c.OTel.Endpoint == "" {
		errs = append(errs, ErrMissingOTelEndpoint)
	}

	return errors.Join(errs...)
}
