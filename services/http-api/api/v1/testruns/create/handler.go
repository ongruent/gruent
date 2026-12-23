package testrunsCreate

import (
	"github.com/gofiber/fiber/v2"
)

type Input struct {
	BearerToken          string         `validate:"required"`
	OrgId                string         `validate:"required"`
	SpaceId              string         `validate:"required"`
	ChannelId            string         `validate:"required"`
	PlanFingerprint      string         `validate:"required"`
	Payloads             []inputPayload `validate:"required"`
	DurationSeconds      float64        `validate:"required"`
	MaxRequestsPerSecond float64        `validate:"required"`
	LifecycleCurve       string         `validate:"required"`
	MaxTotalInputs       uint64         `validate:"required"`
}

type Output struct {
	Id string `json:"id"`
}

// Handler authorizes a channel and queues a duration-based test run.
// @Summary Start a channel test run
// @Description Queue a duration-based test against a channel. Planned inputs may not exceed the configured total-input ceiling.
// @Tags channels
// @Accept json
// @Produce json
// @Param spaceId query string true "Space ID"
// @Param channelId query string true "Channel ID"
// @Success 202
// @Router /test-runs [post]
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
