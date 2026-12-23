// Package testruns exposes channel test runs over the HTTP API.
package testruns

import (
	"encoding/json"
	"net/http"

	"github.com/gofiber/fiber/v2"
	gruenthttp "github.com/ongruent/gruent/libs/http"
	gruentpermissions "github.com/ongruent/gruent/libs/http/permissions"
	gruenthttputil "github.com/ongruent/gruent/libs/http/util"
	"github.com/ongruent/gruent/services/http-api/config"
	"go.opentelemetry.io/otel/trace"
)

type input struct {
	BearerToken string
	SpaceID     string
	ChannelID   string
	RunID       string
	Body        startRunBody
}

func Register(router fiber.Router) {
	router.Post("/test-runs", StartHandler)
	router.Get("/test-runs/:runId", GetHandler)
}

// StartHandler authorizes a channel and queues a duration-based test run.
// @Summary Start a channel test run
// @Description Queue a duration-based test against a channel. Planned inputs may not exceed the configured total-input ceiling.
// @Tags channels
// @Accept json
// @Produce json
// @Param spaceId query string true "Space ID"
// @Param channelId path string true "Channel ID"
// @Success 202
// @Router /channels/{channelId}/test-runs [post]
// @Security ApiKeyAuth
func StartHandler(ctx *fiber.Ctx) error {
	request, err := parse(ctx, true)
	if err != nil {
		return err
	}
	if err := authorize(request, gruentpermissions.ActionUpdate); err != nil {
		return err
	}
	output, err := start(request)
	if err != nil {
		return err
	}
	response := gruenthttp.NewCreateResponse(output)
	return ctx.Status(fiber.StatusAccepted).JSON(response)
}

// GetHandler returns a test run only when it belongs to the authorized channel.
// @Summary Get a channel test run
// @Description Get the current status and configuration of a channel test run.
// @Tags channels
// @Accept json
// @Produce json
// @Param spaceId query string true "Space ID"
// @Param channelId path string true "Channel ID"
// @Param runId path string true "Test run ID"
// @Success 200
// @Router /channels/{channelId}/test-runs/{runId} [get]
// @Security ApiKeyAuth
func GetHandler(ctx *fiber.Ctx) error {
	request, err := parse(ctx, false)
	if err != nil {
		return err
	}
	if err := authorize(request, gruentpermissions.ActionGet); err != nil {
		return err
	}
	output, err := get(request)
	if err != nil {
		return err
	}
	return ctx.Status(fiber.StatusOK).JSON(gruenthttp.NewGetResponse(output))
}

func parse(ctx *fiber.Ctx, withBody bool) (*gruenthttp.Request[input], error) {
	span := trace.SpanFromContext(ctx.UserContext())
	span.AddEvent("parse")
	bearerToken, err := gruenthttputil.ParseBearerToken(ctx.Get("Authorization"))
	if err != nil {
		return nil, err
	}
	values := input{
		BearerToken: *bearerToken,
		SpaceID:     ctx.Query("spaceId"),
		ChannelID:   ctx.Params("channelId"),
		RunID:       ctx.Params("runId"),
	}
	if values.SpaceID == "" || values.ChannelID == "" || (!withBody && values.RunID == "") {
		return nil, badRequest("space, channel, and run IDs are required")
	}
	if withBody {
		if err := json.Unmarshal(ctx.Body(), &values.Body); err != nil {
			return nil, fiber.NewError(http.StatusUnprocessableEntity)
		}
	}
	return &gruenthttp.Request[input]{
		Span: span, FiberContext: ctx, Context: ctx.UserContext(), Input: values,
	}, nil
}

var authorizeRequest = func(request *gruenthttp.Request[input], action gruentpermissions.Action) error {
	return request.Authorize(gruenthttp.AuthorizeRequestParams{
		BearerToken: request.Input.BearerToken,
		JwtSecret:   config.VaultConf.JwtSecret,
		ScopeId:     request.Input.SpaceID,
		Namespace:   gruentpermissions.NamespaceChannels,
		Action:      action,
	})
}

func authorize(request *gruenthttp.Request[input], action gruentpermissions.Action) error {
	if err := authorizeRequest(request, action); err != nil {
		request.Span.AddEvent("channel test-run authorization failed")
		return err
	}
	return nil
}
