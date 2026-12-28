package channelVersionsList

import (
	gruenthttp "github.com/ongruent/gruent/libs/http"
	gruentpermissions "github.com/ongruent/gruent/libs/http/permissions"
	"github.com/ongruent/gruent/services/http-api/config"
)

func contextValidate(request *gruenthttp.Request[Input]) error {
	request.Span.AddEvent("contextValidate")
	// Authorize returns a *fiber.Error, which must not be returned as an error while it is nil
	if err := request.Authorize(gruenthttp.AuthorizeRequestParams{
		BearerToken: request.Input.BearerToken,
		JwtSecret:   config.VaultConf.JwtSecret,
		ScopeId:     request.Input.SpaceId,
		Namespace:   gruentpermissions.NamespaceChannels,
		Action:      gruentpermissions.ActionGet,
	}); err != nil {
		return err
	}
	return nil
}
