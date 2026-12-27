package testrunsList

import (
	"github.com/gofiber/fiber/v2"
	gruenthttp "github.com/ongruent/gruent/libs/http"
)

func respond(request *gruenthttp.Request[Input], output *Output) {
	request.Span.AddEvent("respond")
	request.FiberContext.Status(fiber.StatusOK).JSON(gruenthttp.NewListResponse(output, nil, nil, nil, nil))
}
