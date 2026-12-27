package testrunsReport

import (
	"encoding/json"

	"github.com/gofiber/fiber/v2"
)

type Input struct {
	BearerToken string `validate:"required"`
	OrgId       string `validate:"required"`
	SpaceId     string `validate:"required"`
	ChannelId   string `validate:"required"`
	RunId       string `validate:"required"`
}

type Output struct {
	Report json.RawMessage `json:"report"`
}

// Handler returns a stored test report only for its authorized channel.
// @Summary Get a channel test report
// @Description Retrieve and validate a completed channel test report from artifact storage.
// @Tags channels
// @Accept json
// @Produce json
// @Param orgId query string true "Organization ID"
// @Param spaceId query string true "Space ID"
// @Param channelId query string true "Channel ID"
// @Param runId path string true "Test run ID"
// @Success 200
// @Router /testruns/{runId}/report [get]
// @Security ApiKeyAuth
func Handler(ctx *fiber.Ctx) error {
	request, err := parse(ctx)
	if err != nil {
		return err
	}
	if err = validate(request); err != nil {
		return err
	}
	if err = contextValidate(request); err != nil {
		return err
	}
	output, err := execute(request)
	if err != nil {
		return err
	}
	respond(request, output)
	return nil
}
