// Package config loads the E2E service's environment and Vault configuration.
package config

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/ongruent/gruent/libs/legacy/engine/environment"
	"github.com/ongruent/gruent/libs/secrets"
)

// Config contains the E2E service's runtime configuration.
type Config struct {
	LogLevel                string
	ServerPort              int
	ControllerGRPCServerURL string
	HTTPAPIBaseURL          string
	MaxTotalInputs          uint64
	MaxConcurrentRuns       int
	OtelCollectorEndpoint   string
}

// Load reads config/e2e from Vault. Tests use local defaults and never contact Vault.
func Load(ctx context.Context, env environment.Env) (*Config, error) {
	if env == environment.Test {
		return &Config{
			LogLevel:                "error",
			ServerPort:              9004,
			ControllerGRPCServerURL: "127.0.0.1:9002",
			HTTPAPIBaseURL:          "http://127.0.0.1:9001",
			MaxTotalInputs:          10000,
			MaxConcurrentRuns:       2,
		}, nil
	}

	var client secrets.SecretsClient
	var err error
	switch env {
	case environment.Development:
		client, err = secrets.NewClient(
			os.Getenv("VAULT_ADDRESS"),
			os.Getenv("API_VAULT_USERNAME"),
			os.Getenv("API_VAULT_PASSWORD"),
			"",
		)
	case environment.Production:
		client, err = secrets.NewClient(os.Getenv("VAULT_ADDRESS"), "", "", secrets.VaultTokenFilePath)
	default:
		return nil, fmt.Errorf("unknown or empty environment: %v", env)
	}
	if err != nil {
		return nil, fmt.Errorf("connect to Vault: %w", err)
	}
	values, err := client.ReadKeyValue(ctx, "config/e2e")
	if err != nil {
		return nil, fmt.Errorf("read config/e2e from Vault: %w", err)
	}

	maxTotalInputs := client.GetIntFromMap(values, "E2E_MAX_TOTAL_INPUTS")
	maxConcurrentRuns := client.GetIntFromMap(values, "E2E_MAX_CONCURRENT_RUNS")
	configuration := &Config{
		LogLevel:                client.GetStringFromMap(values, "LOG_LEVEL"),
		ServerPort:              client.GetIntFromMap(values, "E2E_SERVER_PORT"),
		ControllerGRPCServerURL: client.GetStringFromMap(values, "CONTROLLER_GRPC_SERVER_URL"),
		HTTPAPIBaseURL:          client.GetStringFromMap(values, "E2E_HTTP_API_BASE_URL"),
		MaxConcurrentRuns:       maxConcurrentRuns,
		OtelCollectorEndpoint:   client.GetStringFromMap(values, "OTEL_COLLECTOR_ENDPOINT"),
	}
	if configuration.ServerPort <= 0 || configuration.ServerPort > 65535 {
		return nil, errors.New("E2E_SERVER_PORT must be a valid TCP port")
	}
	if configuration.ControllerGRPCServerURL == "" {
		return nil, errors.New("CONTROLLER_GRPC_SERVER_URL is required")
	}
	if configuration.HTTPAPIBaseURL == "" {
		return nil, errors.New("E2E_HTTP_API_BASE_URL is required")
	}
	if maxTotalInputs <= 0 {
		return nil, errors.New("E2E_MAX_TOTAL_INPUTS must be positive")
	}
	if maxConcurrentRuns <= 0 {
		return nil, errors.New("E2E_MAX_CONCURRENT_RUNS must be positive")
	}
	configuration.MaxTotalInputs = uint64(maxTotalInputs)
	return configuration, nil
}
