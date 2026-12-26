package testrunsCreate

import (
	"github.com/gofiber/fiber/v2"
	gruenthttp "github.com/ongruent/gruent/libs/http"
	gruenthttputil "github.com/ongruent/gruent/libs/http/util"
	"go.opentelemetry.io/otel/trace"
)

func parse(ctx *fiber.Ctx) (*gruenthttp.Request[Input], error) {
	type RequestBody struct {
		PlanFingerprint      string         `json:"planFingerprint"`
		Payloads             []inputPayload `json:"payloads"`
		DurationSeconds      float64        `json:"durationSeconds"`
		MaxRequestsPerSecond float64        `json:"maxRequestsPerSecond"`
		LifecycleCurve       string         `json:"lifecycleCurve"`
		MaxTotalInputs       uint64         `json:"maxTotalInputs"`
	}

	span := trace.SpanFromContext(ctx.UserContext())
	span.AddEvent("parse")
	bearerToken, err := gruenthttputil.ParseBearerToken(ctx.Get("Authorization"))
	if err != nil {
		return nil, err
	}

	var body RequestBody
	if err := ctx.BodyParser(&body); err != nil {
		return nil, err
	}

	input := Input{
		BearerToken:          *bearerToken,
		OrgId:                ctx.Query("orgId"),
		SpaceId:              ctx.Query("spaceId"),
		ChannelId:            ctx.Params("channelId", ctx.Query("channelId")),
		PlanFingerprint:      body.PlanFingerprint,
		Payloads:             body.Payloads,
		DurationSeconds:      body.DurationSeconds,
		MaxRequestsPerSecond: body.MaxRequestsPerSecond,
		LifecycleCurve:       body.LifecycleCurve,
		MaxTotalInputs:       body.MaxTotalInputs,
	}
	return &gruenthttp.Request[Input]{
		Span: span, FiberContext: ctx, Context: ctx.UserContext(), Input: input,
	}, nil
}
