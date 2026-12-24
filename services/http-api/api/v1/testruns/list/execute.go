package testrunsList

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v2"
	gruenthttp "github.com/ongruent/gruent/libs/http"
	"github.com/ongruent/gruent/services/http-api/services/testreports"
)

var newReportStore = testreports.New

func reportError(code int, message string) error {
	response := gruenthttp.NewErrorResponse([]any{message})
	encoded, _ := response.MarshalJson()
	return fiber.NewError(code, string(encoded))
}

func execute(request *gruenthttp.Request[Input]) (*Output, error) {
	store, err := newReportStore()
	if err != nil {
		return nil, reportError(fiber.StatusServiceUnavailable, "Test report storage is unavailable")
	}
	return executeWithLister(request, store)
}

func executeWithLister(request *gruenthttp.Request[Input], lister testreports.Lister) (*Output, error) {
	ctx, cancel := context.WithTimeout(request.Context, 10*time.Second)
	defer cancel()
	reports, err := lister.List(ctx, testreports.Prefix(request.Input.OrgId, request.Input.SpaceId, request.Input.ChannelId))
	if err != nil {
		return nil, reportError(fiber.StatusBadGateway, "Could not list test reports")
	}
	output := Output(reports)
	return &output, nil
}
