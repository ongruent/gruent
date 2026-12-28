// Package config loads the E2E service's configuration from environment variables.
package config

import (
	"errors"
	"fmt"

	"github.com/ongruent/gruent/libs/legacy/engine/environment"
)

// Config contains the E2E service's runtime configuration.
type Config struct {
	LogLevel                       string `env:"LOG_LEVEL"`
	ServerPort                     int    `env:"E2E_SERVER_PORT,required"`
	ControllerGRPCServerURL        string `env:"CONTROLLER_GRPC_SERVER_URL,required"`
	HTTPAPIBaseURL                 string `env:"E2E_HTTP_API_BASE_URL,required"`
	MaxTotalInputs                 uint64 `env:"E2E_MAX_TOTAL_INPUTS,required"`
	MaxConcurrentRuns              int    `env:"E2E_MAX_CONCURRENT_RUNS,required"`
	OtelCollectorEndpoint          string `env:"OTEL_COLLECTOR_ENDPOINT"`
	ArtifactStorageEndpoint        string `env:"ARTIFACT_STORAGE_ENDPOINT,required"`
	ArtifactStorageAccessKeyID     string `env:"ARTIFACT_STORAGE_ACCESS_KEY_ID"`
	ArtifactStorageSecretAccessKey string `env:"ARTIFACT_STORAGE_SECRET_ACCESS_KEY"`
	ArtifactStorageBucket          string `env:"ARTIFACT_STORAGE_BUCKET,required"`
	ArtifactStorageRegion          string `env:"ARTIFACT_STORAGE_REGION"`
	ArtifactStorageUseSSL          bool   `env:"ARTIFACT_STORAGE_USE_SSL"`
}

// Load reads the environment variables. Tests use local defaults instead.
func Load(env environment.Env) (*Config, error) {
	if env == environment.Test {
		return &Config{
			LogLevel:                       "error",
			ServerPort:                     9004,
			ControllerGRPCServerURL:        "127.0.0.1:9002",
			HTTPAPIBaseURL:                 "http://127.0.0.1:9001",
			MaxTotalInputs:                 10000,
			MaxConcurrentRuns:              2,
			ArtifactStorageEndpoint:        "127.0.0.1:8675",
			ArtifactStorageAccessKeyID:     "gruent",
			ArtifactStorageSecretAccessKey: "gruentstorage!",
			ArtifactStorageBucket:          "channel-artifacts",
			ArtifactStorageRegion:          "us-east-1",
		}, nil
	}

	if env != environment.Development && env != environment.Production {
		return nil, fmt.Errorf("unknown or empty environment: %v", env)
	}

	configuration := &Config{}
	if err := environment.Load(configuration); err != nil {
		return nil, err
	}
	if configuration.ServerPort <= 0 || configuration.ServerPort > 65535 {
		return nil, errors.New("E2E_SERVER_PORT must be a valid TCP port")
	}
	if configuration.MaxTotalInputs == 0 {
		return nil, errors.New("E2E_MAX_TOTAL_INPUTS must be positive")
	}
	if configuration.MaxConcurrentRuns <= 0 {
		return nil, errors.New("E2E_MAX_CONCURRENT_RUNS must be positive")
	}
	return configuration, nil
}
