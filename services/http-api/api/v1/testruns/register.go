package testruns

import (
	"github.com/gofiber/fiber/v2"

	"github.com/ongruent/gruent/services/http-api/api/middleware"
	testrunsCreate "github.com/ongruent/gruent/services/http-api/api/v1/testruns/create"
	testrunsGet "github.com/ongruent/gruent/services/http-api/api/v1/testruns/get"
	testrunsList "github.com/ongruent/gruent/services/http-api/api/v1/testruns/list"
	testrunsReport "github.com/ongruent/gruent/services/http-api/api/v1/testruns/report"
)

func Register(app fiber.Router) {
	testruns := app.Group("testruns")

	testruns.Use(middleware.ValidateBearerToken)
	testruns.Use(middleware.UserRateLimiter)

	testruns.Post("/", testrunsCreate.Handler)
	testruns.Get("/reports", testrunsList.Handler)
	testruns.Get("/:runId", testrunsGet.Handler)
	testruns.Get("/:runId/report", testrunsReport.Handler)
}
