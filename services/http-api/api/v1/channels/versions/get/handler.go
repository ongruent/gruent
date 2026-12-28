package channelVersionsGet

import (
	"github.com/gofiber/fiber/v2"
	"github.com/ongruent/gruent/services/http-api/services/channelversions"
)

type Input struct {
	BearerToken string `validate:"required"`
	SpaceId     string `validate:"required"`
	ChannelId   string `validate:"required"`
	Version     int    `validate:"gt=0,lte=2147483647"`
}

type Output = channelversions.VersionWithConfig

// @Summary Get a channel version
// @Description Get a saved version of a channel with its full configuration. Save the configuration to restore the version.
// @Tags channels
// @Accept  json
// @Produce  json
// @Param   spaceId	query	string	true	"Space ID"
// @Param   channelId	path	string	true	"Channel ID"
// @Param   version	path	int	true	"Version number"
// @Success 200
// @Router /channels/{channelId}/versions/{version} [get]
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
