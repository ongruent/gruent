package channelVersions

import (
	"github.com/gofiber/fiber/v2"

	"github.com/ongruent/gruent/services/http-api/api/v1/channels/versions/get"
	"github.com/ongruent/gruent/services/http-api/api/v1/channels/versions/list"
)

// Register mounts the versions of a channel under the channel's route.
func Register(app fiber.Router) {
	versions := app.Group("/versions")
	versions.Get("/", channelVersionsList.Handler)
	versions.Get("/:version", channelVersionsGet.Handler)
}
