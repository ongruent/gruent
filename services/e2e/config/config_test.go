package config

import (
	"strings"
	"testing"

	"github.com/ongruent/gruent/libs/legacy/engine/environment"
)

func TestLoadUsesTestDefaults(t *testing.T) {
	configuration, err := Load(environment.Test)
	if err != nil {
		t.Fatal(err)
	}
	if configuration.ServerPort != 9004 || configuration.ControllerGRPCServerURL == "" || configuration.MaxTotalInputs == 0 || configuration.MaxConcurrentRuns <= 0 || configuration.HTTPAPIBaseURL == "" || configuration.ArtifactStorageEndpoint == "" || configuration.ArtifactStorageBucket == "" {
		t.Fatalf("incomplete test configuration: %+v", configuration)
	}
}

func setVariables(t *testing.T) {
	for name, value := range map[string]string{
		"LOG_LEVEL":                          "debug",
		"E2E_SERVER_PORT":                    "9004",
		"CONTROLLER_GRPC_SERVER_URL":         "controller:9002",
		"E2E_HTTP_API_BASE_URL":              "http://http-api:9001",
		"E2E_MAX_TOTAL_INPUTS":               "10000",
		"E2E_MAX_CONCURRENT_RUNS":            "2",
		"OTEL_COLLECTOR_ENDPOINT":            "otel-collector:4317",
		"ARTIFACT_STORAGE_ENDPOINT":          "minio:8675",
		"ARTIFACT_STORAGE_ACCESS_KEY_ID":     "gruent",
		"ARTIFACT_STORAGE_SECRET_ACCESS_KEY": "secret",
		"ARTIFACT_STORAGE_BUCKET":            "channel-artifacts",
		"ARTIFACT_STORAGE_REGION":            "us-east-1",
		"ARTIFACT_STORAGE_USE_SSL":           "true",
	} {
		t.Setenv(name, value)
	}
}

func TestLoadReadsEnvironmentVariables(t *testing.T) {
	setVariables(t)
	want := Config{
		LogLevel:                       "debug",
		ServerPort:                     9004,
		ControllerGRPCServerURL:        "controller:9002",
		HTTPAPIBaseURL:                 "http://http-api:9001",
		MaxTotalInputs:                 10000,
		MaxConcurrentRuns:              2,
		OtelCollectorEndpoint:          "otel-collector:4317",
		ArtifactStorageEndpoint:        "minio:8675",
		ArtifactStorageAccessKeyID:     "gruent",
		ArtifactStorageSecretAccessKey: "secret",
		ArtifactStorageBucket:          "channel-artifacts",
		ArtifactStorageRegion:          "us-east-1",
		ArtifactStorageUseSSL:          true,
	}
	for _, env := range []environment.Env{environment.Development, environment.Production} {
		configuration, err := Load(env)
		if err != nil {
			t.Fatal(err)
		}
		if *configuration != want {
			t.Errorf("%s: got %+v, want %+v", env, *configuration, want)
		}
	}
}

func TestLoadRejectsInvalidVariables(t *testing.T) {
	for name, value := range map[string]string{
		"E2E_SERVER_PORT":            "70000",
		"CONTROLLER_GRPC_SERVER_URL": "",
		"E2E_MAX_TOTAL_INPUTS":       "0",
		"E2E_MAX_CONCURRENT_RUNS":    "-1",
		"ARTIFACT_STORAGE_BUCKET":    "",
	} {
		t.Run(name, func(t *testing.T) {
			setVariables(t)
			t.Setenv(name, value)
			if _, err := Load(environment.Production); err == nil || !strings.Contains(err.Error(), name) {
				t.Errorf("expected an error about %s, got %v", name, err)
			}
		})
	}
}

func TestLoadRejectsUnknownEnvironments(t *testing.T) {
	setVariables(t)
	if _, err := Load(""); err == nil {
		t.Error("expected an error")
	}
}
