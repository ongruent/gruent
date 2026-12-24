package channelsTestRuns

import (
	"github.com/gofiber/fiber/v2"

	testrunsCreate "github.com/ongruent/gruent/services/http-api/api/v1/testruns/create"
	testrunsGet "github.com/ongruent/gruent/services/http-api/api/v1/testruns/get"
)

// Register mounts test runs under their channel, preserving the channel identity when delegating
// to the test-run handlers.
func Register(app fiber.Router) {
	testRuns := app.Group("/test-runs")
	testRuns.Post("/", testrunsCreate.Handler)
	testRuns.Get("/:runId", testrunsGet.Handler)
}
