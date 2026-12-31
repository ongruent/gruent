// Package controller calls the controller service on behalf of several API endpoints.
package controller

import (
	"context"
	"fmt"
	"time"

	pb "github.com/ongruent/gruent/libs/protocols/controller"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// deleteTimeout bounds the removal of one channel's deployments.
const deleteTimeout = 10 * time.Second

// DeleteDeployments removes the production and sandbox deployments of channels. Call it before deleting the
// channels: their workers can't be found afterwards. It stops at the first failure and can be retried.
func DeleteDeployments(ctx context.Context, endpoint string, channelIDs ...string) error {
	if len(channelIDs) == 0 {
		return nil
	}
	// TODO: Add TLS to this connection for production
	connection, err := grpc.NewClient(endpoint,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
	)
	if err != nil {
		return fmt.Errorf("create controller client: %w", err)
	}
	defer connection.Close() //nolint:errcheck // nothing to recover
	client := pb.NewControllerServiceClient(connection)

	for _, channelID := range channelIDs {
		if err := deleteDeployments(ctx, client, channelID); err != nil {
			return fmt.Errorf("delete deployments of channel %s: %w", channelID, err)
		}
	}
	return nil
}

func deleteDeployments(ctx context.Context, client pb.ControllerServiceClient, channelID string) error {
	ctx, cancel := context.WithTimeout(ctx, deleteTimeout)
	defer cancel()
	_, err := client.DeleteDeployments(ctx, &pb.DeleteDeploymentsRequest{ChannelId: channelID})
	return err
}
