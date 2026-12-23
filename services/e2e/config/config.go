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
	MaxTotalInputs          uint64
	OtelCollectorEndpoint   string
}

// Load reads config/e2e from Vault. Tests use local defaults and never contact Vault.
func Load(ctx context.Context, env environment.Env) (*Config, error) {
	if env == environment.Test {
		return &Config{
			LogLevel:                "error",
			ServerPort:              9004,
			ControllerGRPCServerURL: "127.0.0.1:9002",
			MaxTotalInputs:          10000,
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
	configuration := &Config{
		LogLevel:                client.GetStringFromMap(values, "LOG_LEVEL"),
		ServerPort:              client.GetIntFromMap(values, "E2E_SERVER_PORT"),
		ControllerGRPCServerURL: client.GetStringFromMap(values, "CONTROLLER_GRPC_SERVER_URL"),
		OtelCollectorEndpoint:   client.GetStringFromMap(values, "OTEL_COLLECTOR_ENDPOINT"),
	}
	if configuration.ServerPort <= 0 || configuration.ServerPort > 65535 {
		return nil, errors.New("E2E_SERVER_PORT must be a valid TCP port")
	}
	if configuration.ControllerGRPCServerURL == "" {
		return nil, errors.New("CONTROLLER_GRPC_SERVER_URL is required")
	}
	if maxTotalInputs <= 0 {
		return nil, errors.New("E2E_MAX_TOTAL_INPUTS must be positive")
	}
	configuration.MaxTotalInputs = uint64(maxTotalInputs)
	return configuration, nil
}
