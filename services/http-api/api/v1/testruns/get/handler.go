package testrunsGet

import (
	"encoding/json"

	"github.com/gofiber/fiber/v2"
)

type Input struct {
	BearerToken string `validate:"required"`
	SpaceId     string `validate:"required"`
	ChannelId   string `validate:"required"`
	RunId       string `validate:"required"`
}

type Output struct {
	Run json.RawMessage
}

// Handler returns a test run only when it belongs to the authorized channel.
// @Summary Get a channel test run
// @Description Get the current status and configuration of a channel test run.
// @Tags channels
// @Accept json
// @Produce json
// @Param spaceId query string true "Space ID"
// @Param channelId query string true "Channel ID"
// @Param runId path string true "Test run ID"
// @Success 200
// @Router /test-runs/{runId} [get]
// @Security ApiKeyAuth
func Handler(ctx *fiber.Ctx) error {
	request, err := parse(ctx)
	if err != nil {
		return err
	}

	err = validate(request)
	if err != nil {
		return err
	}

	err = contextValidate(request)
	if err != nil {
		return err
	}

	output, err := execute(request)
	if err != nil {
		return err
	}

	respond(request, output)

	return nil
}
