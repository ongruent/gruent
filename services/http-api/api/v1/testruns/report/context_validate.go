package testrunsReport

import (
	gruenthttp "github.com/ongruent/gruent/libs/http"
	gruentpermissions "github.com/ongruent/gruent/libs/http/permissions"
	"github.com/ongruent/gruent/services/http-api/config"
)

func contextValidate(request *gruenthttp.Request[Input]) error {
	request.Span.AddEvent("contextValidate")
	return request.Authorize(gruenthttp.AuthorizeRequestParams{
		BearerToken: request.Input.BearerToken,
		JwtSecret:   config.VaultConf.JwtSecret,
		ScopeId:     request.Input.SpaceId,
		Namespace:   gruentpermissions.NamespaceChannelExecutions,
		Action:      gruentpermissions.ActionGet,
	})
}
