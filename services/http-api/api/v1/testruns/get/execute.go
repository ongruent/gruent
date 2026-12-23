package testrunsGet

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v2"
	gruenthttp "github.com/ongruent/gruent/libs/http"
	gruenthttputil "github.com/ongruent/gruent/libs/http/util"
	"github.com/ongruent/gruent/libs/protocols/testrunner"
	"github.com/ongruent/gruent/services/http-api/config"
	e2eservice "github.com/ongruent/gruent/services/http-api/services/e2e"
	"go.opentelemetry.io/otel/attribute"
)

func execute(request *gruenthttp.Request[Input]) (*Output, error) {
	request.Span.AddEvent("execute")
	request.Span.SetAttributes(
		attribute.String("request.Input.SpaceId", request.Input.SpaceId),
		attribute.String("request.Input.RunId", request.Input.RunId),
	)

	client, err := e2eservice.New(config.VaultConf.E2EGrpcServiceUrl)
	if err != nil {
		return nil, err
	}
	defer client.Close()
	callContext, cancel := context.WithTimeout(request.Context, 5*time.Second)
	defer cancel()
	response, err := client.GetRun(callContext, &testrunner.GetRunRequest{RunId: request.Input.RunId})
	var run *testrunner.Run
	if response != nil {
		run = response.Run
	}
	encoded, err := gruenthttputil.HandleGRPCResponse(run, err)
	if err != nil {
		return nil, err
	}

	if run.Configuration == nil || run.RunId != request.Input.RunId ||
		run.Configuration.SpaceId != request.Input.SpaceId {
		return nil, fiber.NewError(fiber.StatusNotFound)
	}
	return &Output{Report: encoded}, nil
}
