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
	"google.golang.org/protobuf/encoding/protojson"
)

func execute(request *gruenthttp.Request[Input]) (*Output, error) {
	request.Span.AddEvent("execute")
	request.Span.SetAttributes(
		attribute.String("request.Input.SpaceId", request.Input.SpaceId),
		attribute.String("request.Input.ChannelId", request.Input.ChannelId),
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
	if err != nil {
		return nil, err
	}
	run, err := gruenthttputil.ParseTestRunnerResponse(response)
	if err != nil {
		return nil, fiber.NewError(fiber.StatusBadGateway)
	}

	if run.Configuration == nil || run.RunId != request.Input.RunId ||
		run.Configuration.SpaceId != request.Input.SpaceId ||
		run.Configuration.ChannelId != request.Input.ChannelId {
		return nil, fiber.NewError(fiber.StatusNotFound)
	}
	encoded, err := (protojson.MarshalOptions{UseProtoNames: false}).Marshal(run)
	if err != nil {
		return nil, fiber.NewError(fiber.StatusBadGateway)
	}

	return &Output{Report: encoded}, nil
}
