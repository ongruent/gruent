package channelVersionsList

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
	versions, total, err := service.List(request.Context, input.SpaceId, input.ChannelId, input.ResultsPerPage, (input.Page-1)*input.ResultsPerPage)
	if err != nil {
		request.Span.RecordError(err)
		return nil, channelversions.ResponseError(err)
	}
	return &Output{
		Versions:       versions,
		Page:           input.Page,
		TotalPages:     (total + input.ResultsPerPage - 1) / input.ResultsPerPage,
		TotalResults:   total,
		ResultsPerPage: input.ResultsPerPage,
	}, nil
}
