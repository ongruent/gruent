// Package e2e provides the optional API client for channel test runs.
package e2e

import (
	"errors"
	"strings"

	"github.com/ongruent/gruent/libs/protocols/testrunner"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// ErrDisabled indicates that no E2E service endpoint was configured. Normal channel execution does
// not depend on this client.
var ErrDisabled = errors.New("E2E test service is not configured")

// Client owns an optional connection to the E2E test service.
type Client struct {
	testrunner.TestRunnerServiceClient
	connection *grpc.ClientConn
}

// New creates a lazy gRPC client. An empty endpoint disables channel testing without affecting API
// startup or normal channel execution.
func New(endpoint string) (*Client, error) {
	if strings.TrimSpace(endpoint) == "" {
		return nil, ErrDisabled
	}
	connection, err := grpc.NewClient(
		endpoint,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
	)
	if err != nil {
		return nil, err
	}
	return &Client{
		TestRunnerServiceClient: testrunner.NewTestRunnerServiceClient(connection),
		connection:              connection,
	}, nil
}

// Close releases the underlying gRPC connection.
func (c *Client) Close() error {
	return c.connection.Close()
}
