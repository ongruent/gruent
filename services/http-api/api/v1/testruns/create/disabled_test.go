package testrunsCreate

import (
	"context"
	"testing"

	"github.com/gofiber/fiber/v2"
	gruenthttp "github.com/ongruent/gruent/libs/http"
	"github.com/ongruent/gruent/services/http-api/config"
	"go.opentelemetry.io/otel/trace"
)

func TestExecuteReportsDisabledTestService(t *testing.T) {
	stubScope(t, "space-1")
	oldConfig := config.VaultConf
	config.VaultConf = &config.VaultConfig{E2EMaxTotalInputs: 10000}
	t.Cleanup(func() { config.VaultConf = oldConfig })
	request := &gruenthttp.Request[Input]{
		Context: context.Background(), Span: trace.SpanFromContext(context.Background()),
		Input: Input{
			SpaceId: "space-1", ChannelId: "channel-1",
			Payloads:        []inputPayload{{ID: "payload-1", ContentType: "application/json"}},
			DurationSeconds: 1, MaxRequestsPerSecond: 1, LifecycleCurve: "SQUARE",
		},
	}
	_, err := execute(request)
	fiberError, ok := err.(*fiber.Error)
	if !ok || fiberError.Code != fiber.StatusServiceUnavailable {
		t.Fatalf("error = %v; want 503", err)
	}
}
