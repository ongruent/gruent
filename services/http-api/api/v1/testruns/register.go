package testruns

import (
	"github.com/gofiber/fiber/v2"

	"github.com/ongruent/gruent/services/http-api/api/middleware"
	testrunsCreate "github.com/ongruent/gruent/services/http-api/api/v1/testruns/create"
)

func Register(app fiber.Router) {
	policies := app.Group("testruns")

	policies.Use(middleware.ValidateBearerToken)
	policies.Use(middleware.UserRateLimiter)

	policies.Post("/", testrunsCreate.Handler)
	// policies.Get("/:certificateId", testrunsGet.Handler)
}
