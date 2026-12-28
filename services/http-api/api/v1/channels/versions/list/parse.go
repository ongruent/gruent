package channelVersionsList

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
			BearerToken: *bearerToken, SpaceId: ctx.Query("spaceId"), ChannelId: ctx.Params("channelId"),
			Page: ctx.QueryInt("page", 1), ResultsPerPage: ctx.QueryInt("resultsPerPage", 10),
		},
	}, nil
}
