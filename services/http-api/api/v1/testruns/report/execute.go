package testrunsReport

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/gofiber/fiber/v2"
	gruenthttp "github.com/ongruent/gruent/libs/http"
	"github.com/ongruent/gruent/libs/protocols/testrunner"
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
	return executeWithReader(request, store)
}

func executeWithReader(request *gruenthttp.Request[Input], reader testreports.Getter) (*Output, error) {
	ctx, cancel := context.WithTimeout(request.Context, 10*time.Second)
	defer cancel()
	key := testreports.Key(request.Input.OrgId, request.Input.SpaceId, request.Input.ChannelId, request.Input.RunId)
	data, err := reader.Get(ctx, key)
	if errors.Is(err, testreports.ErrNotFound) {
		return nil, reportError(fiber.StatusNotFound, "Test report not found")
	}
	if err != nil {
		return nil, reportError(fiber.StatusBadGateway, "Could not retrieve the test report")
	}
	report, err := testrunner.UnmarshalReport(data)
	if err != nil {
		return nil, reportError(fiber.StatusBadGateway, "Stored test report is invalid")
	}
	configuration := report.GetRun().GetConfiguration()
	if report.GetRun().GetRunId() != request.Input.RunId ||
		configuration.GetOrgId() != request.Input.OrgId ||
		configuration.GetSpaceId() != request.Input.SpaceId ||
		configuration.GetChannelId() != request.Input.ChannelId {
		return nil, reportError(fiber.StatusNotFound, "Test report not found")
	}
	canonical, err := testrunner.MarshalReport(report)
	if err != nil {
		return nil, reportError(fiber.StatusBadGateway, "Stored test report is invalid")
	}
	return &Output{Report: json.RawMessage(canonical)}, nil
}
