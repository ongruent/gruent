package channelVersionsList

import (
	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	gruenthttp "github.com/ongruent/gruent/libs/http"
)

func validate(request *gruenthttp.Request[Input]) error {
	request.Span.AddEvent("validate")
	if err := validator.New().Struct(request.Input); err != nil {
		validationError := gruenthttp.NewGruentValidationError(err.(validator.ValidationErrors))
		response := validationError.MarshalResponse()
		responseJSON, marshalErr := response.MarshalJson()
		if marshalErr != nil {
			return fiber.NewError(fiber.StatusBadRequest, marshalErr.Error())
		}
		return fiber.NewError(fiber.StatusBadRequest, string(responseJSON))
	}
	return nil
}
