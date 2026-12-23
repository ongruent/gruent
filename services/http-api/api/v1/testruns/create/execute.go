package testrunsCreate

import (
	"context"
	"time"

	gruenthttp "github.com/ongruent/gruent/libs/http"
	"github.com/ongruent/gruent/services/http-api/config"
	e2eservice "github.com/ongruent/gruent/services/http-api/services/e2e"
	"go.opentelemetry.io/otel/attribute"
)

func execute(request *gruenthttp.Request[Input]) (*Output, error) {
	request.Span.AddEvent("execute")
	request.Span.SetAttributes(
		attribute.String("request.Input.SpaceId", request.Input.SpaceId),
		attribute.String("request.Input.ChannelId", request.Input.ChannelId),
	)

	// Create test run
	client, err := e2eservice.New(config.VaultConf.E2EGrpcServiceUrl)
	if err != nil {
		return nil, err
	}
	defer client.Close()
	callContext, cancel := context.WithTimeout(request.Context, 10*time.Second)
	defer cancel()
	response, err := client.StartRun(callContext, request)
	if err != nil {
		return nil, err
	}

	output := Output{
		Id: response.Run.RunId,
	}

	return &output, nil
}
