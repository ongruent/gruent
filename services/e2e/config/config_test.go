package config

import (
	"context"
	"testing"

	"github.com/ongruent/gruent/libs/legacy/engine/environment"
)

func TestLoadUsesTestDefaultsWithoutVault(t *testing.T) {
	configuration, err := Load(context.Background(), environment.Test)
	if err != nil {
		t.Fatal(err)
	}
	if configuration.ServerPort != 9004 || configuration.ControllerGRPCServerURL == "" || configuration.MaxTotalInputs == 0 || configuration.MaxConcurrentRuns <= 0 || configuration.HTTPAPIBaseURL == "" || configuration.ArtifactStorageEndpoint == "" || configuration.ArtifactStorageBucket == "" {
		t.Fatalf("incomplete test configuration: %+v", configuration)
	}
}
