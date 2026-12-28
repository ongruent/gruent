package channelsUpdateConfig

import (
	"encoding/json"
	"fmt"

	gruenthttp "github.com/ongruent/gruent/libs/http"
	"github.com/ongruent/gruent/services/http-api/services/channelversions"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
)

func execute(request *gruenthttp.Request[Input]) (*Output, error) {
	request.Span.AddEvent("execute")
	request.Span.SetAttributes(
		attribute.String("request.Input.ChannelId", request.Input.ChannelId),
		attribute.String("request.Input.SpaceId", request.Input.SpaceId),
	)

	jsonConfig, _ := json.Marshal(request.Input.Config)

	versions, err := channelversions.New()
	if err != nil {
		request.Span.RecordError(err)
		return nil, channelversions.ResponseError(err)
	}

	dbCtx, dbSpan := otel.Tracer("sqlc").Start(request.Context, "Update channel")
	defer dbSpan.End()
	channel, err := versions.Save(
		dbCtx,
		request.Input.SpaceId,
		request.Input.ChannelId,
		jsonConfig,
		request.GetActorId(),
	)
	if err != nil {
		dbSpan.SetAttributes(
			attribute.String("error.type", "database"),
			attribute.String("error.message", fmt.Sprintf("error saving channel version: %s", err)),
		)
		return nil, channelversions.ResponseError(err)
	}

	output := Output{
		Channel: &channel,
	}

	return &output, nil
}
