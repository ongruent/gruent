package spacesDelete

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
		attribute.String("request.Input.SpaceId", request.Input.SpaceId),
	)

	spaceId := request.Input.SpaceId

	dbCtx, dbSpan := otel.Tracer("sqlc").Start(request.Context, "Get space")
	_, err := sqlc.Queries.GetSpace(dbCtx, spaceId)
	if err != nil {
		if err == pgx.ErrNoRows {
			dbSpan.SetAttributes(
				attribute.String("error.type", "database"),
				attribute.String("error.message", fmt.Sprintf("no space found with ID %s", spaceId)),
			)
			dbSpan.End()
			return nil, fiber.NewError(fiber.StatusBadRequest)
		}
		dbSpan.SetAttributes(
			attribute.String("error.type", "database"),
			attribute.String("error.message", fmt.Sprintf("error getting space from the database: %s", err)),
		)
		dbSpan.End()
		return nil, err
	}
	dbSpan.End()

	// Get published channels for this space from the database
	dbCtx, dbSpan = otel.Tracer("sqlc").Start(request.Context, "Get published channels")
	publishedChannels, err := sqlc.Queries.ListPublishedChannels(dbCtx, spaceId)
	if err != nil {
		dbSpan.SetAttributes(
			attribute.String("error.type", "database"),
			attribute.String("error.message", fmt.Sprintf("error getting published channels from the database: %s", err)),
		)
		dbSpan.End()
		return nil, err
	}
	dbSpan.End()

	// Do not delete space if there are published channels
	if len(publishedChannels) > 0 {
		request.Span.SetAttributes(
			attribute.String("error.type", "context_validation"),
			attribute.String("error.message", "delete space failed since there are published channels linked to the space"),
		)
		response := gruenthttp.NewErrorResponse([]any{"unpublish or delete all channels in this space before deleting the space"})
		responseJson, _ := response.MarshalJson()
		return nil, fiber.NewError(fiber.StatusConflict, string(responseJson))
	}

	// Remove the workers of the space's channels, e.g. running sandboxes, before anything is deleted
	dbCtx, dbSpan = otel.Tracer("sqlc").Start(request.Context, "List channels")
	channels, err := sqlc.Queries.ListChannels(dbCtx, spaceId)
	if err != nil {
		dbSpan.SetAttributes(
			attribute.String("error.type", "database"),
			attribute.String("error.message", fmt.Sprintf("error getting channels from the database: %s", err)),
		)
		dbSpan.End()
		return nil, err
	}
	dbSpan.End()

	channelIds := make([]string, 0, len(channels))
	for _, channel := range channels {
		channelIds = append(channelIds, channel.ID)
	}
	if err := controller.DeleteDeployments(request.Context, config.EnvConf.ControllerGrpcServiceUrl, channelIds...); err != nil {
		request.Span.SetAttributes(
			attribute.String("error.type", "grpc_request"),
			attribute.String("error.message", err.Error()),
		)
		response := gruenthttp.NewErrorResponse([]any{
			"Could not stop the channels in this space at this time. Please try again.",
		})
		responseJson, _ := response.MarshalJson()
		return nil, fiber.NewError(fiber.StatusServiceUnavailable, string(responseJson))
	}

	// Delete models
	dbCtx, dbSpan = otel.Tracer("sqlc").Start(request.Context, "Delete models")
	err = sqlc.Queries.DeleteModelsBySpace(dbCtx, spaceId)
	if err != nil {
		dbSpan.SetAttributes(
			attribute.String("error.type", "database"),
			attribute.String("error.message", fmt.Sprintf("error deleting models from the database: %s", err)),
		)
		dbSpan.End()
		return nil, err
	}

	dbSpan.End()

	// Delete connections
	dbCtx, dbSpan = otel.Tracer("sqlc").Start(request.Context, "Delete connections")
	err = sqlc.Queries.DeleteConnectionsBySpace(dbCtx, spaceId)
	if err != nil {
		dbSpan.SetAttributes(
			attribute.String("error.type", "database"),
			attribute.String("error.message", fmt.Sprintf("error deleting connections from the database: %s", err)),
		)
		dbSpan.End()
		return nil, err
	}

	dbSpan.End()

	// Delete certificates
	dbCtx, dbSpan = otel.Tracer("sqlc").Start(request.Context, "Delete certificates")
	err = sqlc.Queries.DeleteCertificatesBySpace(dbCtx, spaceId)
	if err != nil {
		dbSpan.SetAttributes(
			attribute.String("error.type", "database"),
			attribute.String("error.message", fmt.Sprintf("error deleting certificates from the database: %s", err)),
		)
		dbSpan.End()
		return nil, err
	}

	dbSpan.End()

	// Delete api keys
	dbCtx, dbSpan = otel.Tracer("sqlc").Start(request.Context, "Delete API keys")
	err = sqlc.Queries.DeleteApiKeysBySpace(dbCtx, &spaceId)
	if err != nil {
		dbSpan.SetAttributes(
			attribute.String("error.type", "database"),
			attribute.String("error.message", fmt.Sprintf("error deleting API keys from the database: %s", err)),
		)
		dbSpan.End()
		return nil, err
	}

	dbSpan.End()

	// Delete permission sets
	dbCtx, dbSpan = otel.Tracer("sqlc").Start(request.Context, "Delete permission sets")
	err = sqlc.Queries.DeletePermissionSetsBySpace(dbCtx, &spaceId)
	if err != nil {
		dbSpan.SetAttributes(
			attribute.String("error.type", "database"),
			attribute.String("error.message", fmt.Sprintf("error deleting permission sets from the database: %s", err)),
		)
		dbSpan.End()
		return nil, err
	}

	dbSpan.End()

	// Delete channels
	dbCtx, dbSpan = otel.Tracer("sqlc").Start(request.Context, "Delete channels")
	err = sqlc.Queries.DeleteChannelsBySpace(dbCtx, request.Input.SpaceId)
	if err != nil {
		dbSpan.SetAttributes(
			attribute.String("error.type", "database"),
			attribute.String("error.message", fmt.Sprintf("error deleting channels from the database: %s", err)),
		)
		dbSpan.End()

		return nil, err
	}

	dbSpan.End()

	// Delete space
	dbCtx, dbSpan = otel.Tracer("sqlc").Start(request.Context, "Delete space")
	err = sqlc.Queries.DeleteSpace(dbCtx, spaceId)
	if err != nil {
		dbSpan.SetAttributes(
			attribute.String("error.type", "database"),
			attribute.String("error.message", fmt.Sprintf("error deleting space from the database: %s", err)),
		)
		dbSpan.End()
		return nil, err
	}

	dbSpan.End()

	output := Output{}

	return &output, nil
}
