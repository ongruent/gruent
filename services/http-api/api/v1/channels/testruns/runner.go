package testruns

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"
	gruenthttp "github.com/ongruent/gruent/libs/http"
	"github.com/ongruent/gruent/libs/id"
	"github.com/ongruent/gruent/libs/protocols/testrunner"
	"github.com/ongruent/gruent/services/http-api/config"
	e2eservice "github.com/ongruent/gruent/services/http-api/services/e2e"
	sqlcservice "github.com/ongruent/gruent/services/http-api/services/sqlc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/durationpb"
)

type startRunBody struct {
	PlanFingerprint      string         `json:"planFingerprint"`
	Payloads             []inputPayload `json:"payloads"`
	DurationSeconds      float64        `json:"durationSeconds"`
	MaxRequestsPerSecond float64        `json:"maxRequestsPerSecond"`
	LifecycleCurve       string         `json:"lifecycleCurve"`
	MaxTotalInputs       uint64         `json:"maxTotalInputs"`
}

type inputPayload struct {
	ID          string `json:"id"`
	ContentType string `json:"contentType"`
	Body        string `json:"body"`
}

var lifecycleCurves = map[string]testrunner.LifecycleCurve{
	"SQUARE":                   testrunner.LifecycleCurve_LIFECYCLE_CURVE_SQUARE,
	"LINEAR":                   testrunner.LifecycleCurve_LIFECYCLE_CURVE_LINEAR,
	"EASE_IN":                  testrunner.LifecycleCurve_LIFECYCLE_CURVE_EASE_IN,
	"EASE_OUT":                 testrunner.LifecycleCurve_LIFECYCLE_CURVE_EASE_OUT,
	"LIFECYCLE_CURVE_SQUARE":   testrunner.LifecycleCurve_LIFECYCLE_CURVE_SQUARE,
	"LIFECYCLE_CURVE_LINEAR":   testrunner.LifecycleCurve_LIFECYCLE_CURVE_LINEAR,
	"LIFECYCLE_CURVE_EASE_IN":  testrunner.LifecycleCurve_LIFECYCLE_CURVE_EASE_IN,
	"LIFECYCLE_CURVE_EASE_OUT": testrunner.LifecycleCurve_LIFECYCLE_CURVE_EASE_OUT,
}

var lookupChannelOrganization = func(ctx context.Context, channelID, spaceID string) (string, error) {
	var organizationID string
	err := sqlcservice.Pool.QueryRow(ctx, `SELECT s.organization_id FROM app.channels c JOIN app.spaces s ON s.id = c.space_id WHERE c.id = $1 AND c.space_id = $2`, channelID, spaceID).Scan(&organizationID)
	return organizationID, err
}

var startRun = defaultStartRun

func defaultStartRun(ctx context.Context, request *testrunner.StartRunRequest) (*testrunner.Run, error) {
	client, err := e2eservice.New(config.VaultConf.E2EGrpcServiceUrl)
	if err != nil {
		return nil, err
	}
	defer client.Close()
	callContext, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	response, err := client.StartRun(callContext, request)
	if err != nil {
		return nil, err
	}
	return response.Run, nil
}

var getRun = defaultGetRun

func defaultGetRun(ctx context.Context, runID string) (*testrunner.Run, error) {
	client, err := e2eservice.New(config.VaultConf.E2EGrpcServiceUrl)
	if err != nil {
		return nil, err
	}
	defer client.Close()
	callContext, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	response, err := client.GetRun(callContext, &testrunner.GetRunRequest{RunId: runID})
	if err != nil {
		return nil, err
	}
	return response.Run, nil
}

func start(request *gruenthttp.Request[input]) (json.RawMessage, error) {
	organizationID, err := organizationForChannel(request)
	if err != nil {
		return nil, err
	}
	runID, err := id.Generator.NewTestRunId()
	if err != nil {
		return nil, err
	}
	curve, ok := lifecycleCurves[request.Input.Body.LifecycleCurve]
	if !ok {
		return nil, badRequest("lifecycleCurve must be SQUARE, LINEAR, EASE_IN, or EASE_OUT")
	}
	payloads := make([]*testrunner.InputPayload, 0, len(request.Input.Body.Payloads))
	for _, payload := range request.Input.Body.Payloads {
		payloads = append(payloads, &testrunner.InputPayload{
			Id: payload.ID, ContentType: payload.ContentType, Body: []byte(payload.Body),
		})
	}
	runRequest := &testrunner.StartRunRequest{
		RunId: *runID, OrgId: organizationID, SpaceId: request.Input.SpaceID,
		ChannelId: request.Input.ChannelID, PlanFingerprint: request.Input.Body.PlanFingerprint,
		Payloads:             payloads,
		Duration:             durationpb.New(time.Duration(request.Input.Body.DurationSeconds * float64(time.Second))),
		MaxRequestsPerSecond: request.Input.Body.MaxRequestsPerSecond,
		LifecycleCurve:       curve, MaxTotalInputs: request.Input.Body.MaxTotalInputs,
	}
	if config.VaultConf.E2EMaxTotalInputs <= 0 {
		return nil, fiber.NewError(fiber.StatusInternalServerError)
	}
	if err := runRequest.Validate(uint64(config.VaultConf.E2EMaxTotalInputs)); err != nil {
		return nil, badRequest(err.Error())
	}
	run, err := startRun(request.Context, runRequest)
	if err != nil {
		return nil, runnerError(request, "start", err)
	}
	return marshalRun(run)
}

func get(request *gruenthttp.Request[input]) (json.RawMessage, error) {
	organizationID, err := organizationForChannel(request)
	if err != nil {
		return nil, err
	}
	run, err := getRun(request.Context, request.Input.RunID)
	if err != nil {
		return nil, runnerError(request, "get", err)
	}
	if run == nil || run.Configuration == nil || run.RunId != request.Input.RunID ||
		run.Configuration.OrgId != organizationID || run.Configuration.SpaceId != request.Input.SpaceID ||
		run.Configuration.ChannelId != request.Input.ChannelID {
		return nil, fiber.NewError(fiber.StatusNotFound)
	}
	return marshalRun(run)
}

func organizationForChannel(request *gruenthttp.Request[input]) (string, error) {
	organizationID, err := lookupChannelOrganization(request.Context, request.Input.ChannelID, request.Input.SpaceID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", fiber.NewError(fiber.StatusNotFound)
	}
	if err != nil {
		request.Span.AddEvent(fmt.Sprintf("channel scope lookup failed: %v", err))
		return "", err
	}
	return organizationID, nil
}

func marshalRun(run *testrunner.Run) (json.RawMessage, error) {
	if run == nil {
		return nil, fiber.NewError(fiber.StatusBadGateway)
	}
	encoded, err := (protojson.MarshalOptions{UseProtoNames: false}).Marshal(run)
	if err != nil {
		return nil, fiber.NewError(fiber.StatusBadGateway)
	}
	return json.RawMessage(encoded), nil
}

func badRequest(message string) error {
	response := gruenthttp.NewErrorResponse([]any{message})
	encoded, _ := response.MarshalJson()
	return fiber.NewError(fiber.StatusBadRequest, string(encoded))
}

func runnerError(request *gruenthttp.Request[input], operation string, err error) error {
	request.Span.AddEvent(fmt.Sprintf("could not %s channel test run: %v", operation, err))
	if errors.Is(err, e2eservice.ErrDisabled) {
		return fiber.NewError(fiber.StatusServiceUnavailable)
	}
	switch status.Code(err) {
	case codes.InvalidArgument, codes.OutOfRange:
		return badRequest(status.Convert(err).Message())
	case codes.NotFound:
		return fiber.NewError(fiber.StatusNotFound)
	case codes.AlreadyExists, codes.FailedPrecondition:
		return fiber.NewError(fiber.StatusConflict)
	case codes.Unimplemented:
		return fiber.NewError(fiber.StatusNotImplemented)
	case codes.DeadlineExceeded:
		return fiber.NewError(fiber.StatusGatewayTimeout)
	case codes.Unavailable:
		return fiber.NewError(fiber.StatusServiceUnavailable)
	default:
		return fiber.NewError(fiber.StatusBadGateway)
	}
}
