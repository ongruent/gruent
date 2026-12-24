package testrunsCreate

import (
	"context"
	"testing"

	gruenthttp "github.com/ongruent/gruent/libs/http"
	"go.opentelemetry.io/otel/trace"
)

func TestValidateUsesServiceDefaults(t *testing.T) {
	request := &gruenthttp.Request[Input]{
		Span: trace.SpanFromContext(context.Background()),
		Input: Input{
			BearerToken: "token", SpaceId: "space-1", ChannelId: "channel-1",
			Payloads:        []inputPayload{{ID: "payload-1", ContentType: "application/json", Body: "{}"}},
			DurationSeconds: 60, MaxRequestsPerSecond: 2, LifecycleCurve: "SQUARE",
		},
	}
	if err := validate(request); err != nil {
		t.Fatalf("optional plan fingerprint and total-input ceiling should use service defaults: %v", err)
	}
}
