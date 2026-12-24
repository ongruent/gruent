package testrunsCreate

import (
	"context"
	"errors"
	"time"

	"github.com/gofiber/fiber/v2"
	gruenthttp "github.com/ongruent/gruent/libs/http"
	gruenthttputil "github.com/ongruent/gruent/libs/http/util"
	"github.com/ongruent/gruent/libs/id"
	"github.com/ongruent/gruent/libs/protocols/testrunner"
	"github.com/ongruent/gruent/services/http-api/config"
	e2eservice "github.com/ongruent/gruent/services/http-api/services/e2e"
	"go.opentelemetry.io/otel/attribute"
	"google.golang.org/protobuf/types/known/durationpb"
)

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

func execute(request *gruenthttp.Request[Input]) (*Output, error) {
	request.Span.AddEvent("execute")
	organizationID, err := resolveOrganization(request.Context, request.Input.SpaceId, request.Input.ChannelId)
	if err != nil {
		return nil, err
	}
	request.Span.SetAttributes(
		attribute.String("request.OrgId", organizationID),
		attribute.String("request.Input.SpaceId", request.Input.SpaceId),
		attribute.String("request.Input.ChannelId", request.Input.ChannelId),
	)

	runID, err := id.Generator.NewTestRunId()
	if err != nil {
		return nil, err
	}
	curve, ok := lifecycleCurves[request.Input.LifecycleCurve]
	if !ok {
		return nil, fiber.NewError(fiber.StatusBadRequest, "invalid lifecycle curve")
	}
	payloads := make([]*testrunner.InputPayload, 0, len(request.Input.Payloads))
	for _, payload := range request.Input.Payloads {
		payloads = append(payloads, &testrunner.InputPayload{
			Id: payload.ID, ContentType: payload.ContentType, Body: []byte(payload.Body),
		})
	}
	runRequest := &testrunner.StartRunRequest{
		RunId: *runID, OrgId: organizationID, SpaceId: request.Input.SpaceId,
		ChannelId: request.Input.ChannelId, PlanFingerprint: request.Input.PlanFingerprint,
		Payloads:             payloads,
		Duration:             durationpb.New(time.Duration(request.Input.DurationSeconds * float64(time.Second))),
		MaxRequestsPerSecond: request.Input.MaxRequestsPerSecond,
		LifecycleCurve:       curve, MaxTotalInputs: request.Input.MaxTotalInputs,
	}
	if config.VaultConf.E2EMaxTotalInputs <= 0 {
		return nil, fiber.NewError(fiber.StatusInternalServerError)
	}
	if err := runRequest.Validate(uint64(config.VaultConf.E2EMaxTotalInputs)); err != nil {
		return nil, fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	client, err := e2eservice.New(config.VaultConf.E2EGrpcServiceUrl)
	if err != nil {
		if errors.Is(err, e2eservice.ErrDisabled) {
			return nil, fiber.NewError(fiber.StatusServiceUnavailable, "channel testing is unavailable: test service is not configured")
		}
		return nil, err
	}
	defer client.Close()
	callContext, cancel := context.WithTimeout(request.Context, 10*time.Second)
	defer cancel()
	response, err := client.StartRun(callContext, runRequest)
	var run *testrunner.Run
	if response != nil {
		run = response.Run
	}
	if _, err := gruenthttputil.HandleGRPCResponse(run, err); err != nil {
		return nil, err
	}

	return &Output{Id: run.RunId}, nil
}
