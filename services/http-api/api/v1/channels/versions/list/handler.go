package channelVersionsList

import (
	"github.com/gofiber/fiber/v2"
	"github.com/ongruent/gruent/services/http-api/services/channelversions"
)

type Input struct {
	BearerToken    string `validate:"required"`
	SpaceId        string `validate:"required"`
	ChannelId      string `validate:"required"`
	Page           int    `validate:"gt=0"`
	ResultsPerPage int    `validate:"gt=0,lte=100"`
}

type Output struct {
	Versions       []channelversions.Version
	Page           int
	TotalPages     int
	TotalResults   int
	ResultsPerPage int
}

// @Summary List channel versions
// @Description List the saved versions of a channel, newest first. The first version is the current draft.
// @Tags channels
// @Accept  json
// @Produce  json
// @Param   spaceId	query	string	true	"Space ID"
// @Param   channelId	path	string	true	"Channel ID"
// @Param   page	query	int	false	"Page"
// @Param   resultsPerPage	query	int	false	"Results per page"
// @Success 200
// @Router /channels/{channelId}/versions [get]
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
