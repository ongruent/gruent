package channelsPublish

import (
	"context"
	"fmt"
	"time"

	"github.com/gofiber/fiber/v2"
	gruenthttp "github.com/ongruent/gruent/libs/http"
	pbController "github.com/ongruent/gruent/libs/protocols/controller"
	"github.com/ongruent/gruent/services/http-api/config"
	"github.com/ongruent/gruent/services/http-api/services/channelversions"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"go.opentelemetry.io/otel/attribute"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

func execute(request *gruenthttp.Request[Input]) (*Output, error) {
	request.Span.AddEvent("execute")
	request.Span.SetAttributes(
		attribute.String("request.Input.ChannelId", request.Input.ChannelId),
		attribute.String("request.Input.SpaceId", request.Input.SpaceId),
	)

	// The controller compiles the saved draft, so the version being published is the draft's
	versions, err := channelversions.New()
	if err != nil {
		request.Span.RecordError(err)
		return nil, channelversions.ResponseError(err)
	}
	version, err := versions.Current(request.Context, request.Input.SpaceId, request.Input.ChannelId)
	if err != nil {
		request.Span.RecordError(err)
		return nil, channelversions.ResponseError(err)
	}

	// Set up controller client
	// TODO: Add TLS to this connection for production
	controllerConn, err := grpc.NewClient(config.VaultConf.ControllerGrpcServiceUrl,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
	)

	defer func() {
		if err := controllerConn.Close(); err != nil {
			request.Span.SetAttributes(
				attribute.String("error.type", "grpc_request"),
				attribute.String("error.message", fmt.Sprintf("failed to close controller grpc client: %v", err)),
			)
		}
	}()

	if err != nil {
		request.Span.SetAttributes(
			attribute.String("error.type", "grpc_request"),
			attribute.String("error.message", fmt.Sprintf("failed to setup controller grpc client: endpoint is %v and error is %v", config.VaultConf.ControllerGrpcServiceUrl, err)),
		)
		response := gruenthttp.NewErrorResponse([]any{
			"Could not get the status of the channel at this time. Please try again.",
		})
		responseJson, _ := response.MarshalJson()
		return nil, fiber.NewError(fiber.StatusServiceUnavailable, string(responseJson))
	}

	client := pbController.NewControllerServiceClient(controllerConn)

	// Send Publish message to the controller
	ctx, cancel := context.WithTimeout(request.Context, time.Second*5)
	defer cancel()
	_, err = client.Publish(ctx, &pbController.PublishRequest{
		ChannelId: request.Input.ChannelId,
	})
	if err != nil {
		request.Span.SetAttributes(
			attribute.String("error.type", "grpc_request"),
			attribute.String("error.message", fmt.Sprintf("could not send publish message to the controller: %s", err)),
		)
		// The controller rejects channels that do not compile, e.g. without a memory budget or
		// concurrency limit. Retrying does not help, so report the reason.
		if grpcStatus, ok := status.FromError(err); ok && grpcStatus.Code() == codes.InvalidArgument {
			response := gruenthttp.NewErrorResponse([]any{grpcStatus.Message()})
			responseJson, _ := response.MarshalJson()
			return nil, fiber.NewError(fiber.StatusBadRequest, string(responseJson))
		}
		response := gruenthttp.NewErrorResponse([]any{
			"Could not publish the channel at this time. Please try again.",
		})
		responseJson, _ := response.MarshalJson()
		return nil, fiber.NewError(fiber.StatusServiceUnavailable, string(responseJson))
	}

	// The channel is already published, so failing to label its version must not fail the request
	if err := versions.MarkPublished(request.Context, request.Input.ChannelId, version); err != nil {
		request.Span.RecordError(err)
	}

	return nil, nil
}
