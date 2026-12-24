package testrunsGet

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	gruenthttp "github.com/ongruent/gruent/libs/http"
	"go.opentelemetry.io/otel/trace"
)

func TestRespondReturnsRunAsJSON(t *testing.T) {
	app := fiber.New()
	app.Get("/", func(ctx *fiber.Ctx) error {
		request := &gruenthttp.Request[Input]{
			Span: trace.SpanFromContext(context.Background()), FiberContext: ctx,
		}
		respond(request, &Output{Run: json.RawMessage(`{"runId":"run-1","status":"RUN_STATUS_RUNNING"}`)})
		return nil
	})

	response, err := app.Test(httptest.NewRequest("GET", "/", nil))
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	var run struct {
		RunID string `json:"runId"`
	}
	if err := json.Unmarshal(body.Data, &run); err != nil {
		t.Fatalf("run must be an object, not an encoded byte array: %v", err)
	}
	if run.RunID != "run-1" {
		t.Fatalf("unexpected run: %+v", run)
	}
}
