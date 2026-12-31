package channelsDelete

import (
	"fmt"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"
	gruenthttp "github.com/ongruent/gruent/libs/http"
	"github.com/ongruent/gruent/services/http-api/config"
	"github.com/ongruent/gruent/services/http-api/services/controller"
	"github.com/ongruent/gruent/services/http-api/services/sqlc"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
)

func execute(request *gruenthttp.Request[Input]) (*Output, error) {
	request.Span.AddEvent("execute")
	request.Span.SetAttributes(
		attribute.String("request.Input.ChannelId", request.Input.ChannelId),
		attribute.String("request.Input.SpaceId", request.Input.SpaceId),
	)

	// get channel
	dbCtx, dbSpan := otel.Tracer("sqlc").Start(request.Context, "Get channel")
	channel, err := sqlc.Queries.GetChannel(dbCtx, request.Input.ChannelId)
	if err != nil {
		if err == pgx.ErrNoRows {
			dbSpan.SetAttributes(
				attribute.String("error.type", "database"),
				attribute.String("error.message", fmt.Sprintf("no channel found with ID %s", request.Input.ChannelId)),
			)
			dbSpan.End()
			return nil, fiber.NewError(fiber.StatusBadRequest)
		}

		dbSpan.SetAttributes(
			attribute.String("error.type", "database"),
			attribute.String("error.message", fmt.Sprintf("could not get channel from the database: %s", err)),
		)
		dbSpan.End()

		return nil, err
	}

	dbSpan.End()

	// verify channel is not published
	if channel.PublishedAt.Valid || channel.PublishedBy != nil {
		dbSpan.SetAttributes(
			attribute.String("error.type", "context_validation"),
			attribute.String("error.message", fmt.Sprintf("no channel found with ID %s", request.Input.ChannelId)),
		)
		errorResponse := gruenthttp.NewErrorResponse([]any{
			"could not delete a published channel",
		})
		errorResponseJson, _ := errorResponse.MarshalJson()
		return nil, fiber.NewError(fiber.StatusConflict, string(errorResponseJson))
	}

	// Remove the channel's workers first. If this fails, the channel is kept and deleting it can be retried.
	if err := controller.DeleteDeployments(request.Context, config.EnvConf.ControllerGrpcServiceUrl, channel.ID); err != nil {
		request.Span.SetAttributes(
			attribute.String("error.type", "grpc_request"),
			attribute.String("error.message", err.Error()),
		)
		response := gruenthttp.NewErrorResponse([]any{
			"Could not stop the channel at this time. Please try again.",
		})
		responseJson, _ := response.MarshalJson()
		return nil, fiber.NewError(fiber.StatusServiceUnavailable, string(responseJson))
	}

	// delete channel
	dbCtx, dbSpan = otel.Tracer("sqlc").Start(request.Context, "Delete channel")
	err = sqlc.Queries.DeleteChannel(dbCtx, request.Input.ChannelId)
	if err != nil {
		dbSpan.SetAttributes(
			attribute.String("error.type", "database"),
			attribute.String("error.message", fmt.Sprintf("could not delete channel from the database: %s", err)),
		)
		dbSpan.End()
		return nil, err
	}

	dbSpan.End()

	return nil, nil
}
