package e2e

import (
	"errors"
	"testing"
)

func TestNewDisabled(t *testing.T) {
	client, err := New("  ")
	if !errors.Is(err, ErrDisabled) {
		t.Fatalf("New returned %v; want ErrDisabled", err)
	}
	if client != nil {
		t.Fatal("disabled client must be nil")
	}
}

func TestNewConfigured(t *testing.T) {
	client, err := New("127.0.0.1:9004")
	if err != nil {
		t.Fatal(err)
	}
	if client.TestRunnerServiceClient == nil {
		t.Fatal("test-runner client is not configured")
	}
	if err := client.Close(); err != nil {
		t.Fatal(err)
	}
}
