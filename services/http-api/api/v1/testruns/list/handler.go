package testrunsList

import (
	"github.com/gofiber/fiber/v2"
	"github.com/ongruent/gruent/services/http-api/services/testreports"
)

type Input struct {
	BearerToken string `validate:"required"`
	OrgId       string `validate:"required"`
	SpaceId     string `validate:"required"`
	ChannelId   string `validate:"required"`
}

type Output []testreports.Report

// Handler lists stored reports for an authorized channel.
// @Summary List channel test reports
// @Description List test reports retained in artifact storage, newest first.
// @Tags channels
// @Accept json
// @Produce json
// @Param orgId query string true "Organization ID"
// @Param spaceId query string true "Space ID"
// @Param channelId query string true "Channel ID"
// @Success 200
// @Router /testruns/reports [get]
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
