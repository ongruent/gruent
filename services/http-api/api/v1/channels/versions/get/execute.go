package channelVersionsGet

import (
	gruenthttp "github.com/ongruent/gruent/libs/http"
	"github.com/ongruent/gruent/services/http-api/services/channelversions"
)

func execute(request *gruenthttp.Request[Input]) (*Output, error) {
	request.Span.AddEvent("execute")
	service, err := channelversions.New()
	if err != nil {
		request.Span.RecordError(err)
		return nil, channelversions.ResponseError(err)
	}
	input := request.Input
	version, err := service.Get(request.Context, input.SpaceId, input.ChannelId, input.Version)
	if err != nil {
		request.Span.RecordError(err)
		return nil, channelversions.ResponseError(err)
	}
	return version, nil
}
