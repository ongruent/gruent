package testrunsReport

import (
	"github.com/gofiber/fiber/v2"
	gruenthttp "github.com/ongruent/gruent/libs/http"
	gruenthttputil "github.com/ongruent/gruent/libs/http/util"
	"go.opentelemetry.io/otel/trace"
)

func parse(ctx *fiber.Ctx) (*gruenthttp.Request[Input], error) {
	span := trace.SpanFromContext(ctx.UserContext())
	span.AddEvent("parse")
	bearerToken, err := gruenthttputil.ParseBearerToken(ctx.Get("Authorization"))
	if err != nil {
		return nil, err
	}
	return &gruenthttp.Request[Input]{
		Span: span, FiberContext: ctx, Context: ctx.UserContext(),
		Input: Input{
			BearerToken: *bearerToken,
			OrgId:       ctx.Query("orgId"), SpaceId: ctx.Query("spaceId"),
			ChannelId: ctx.Query("channelId"), RunId: ctx.Params("runId"),
		},
	}, nil
}
