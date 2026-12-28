package channelVersionsGet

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
	// Anything other than a number becomes 0, which validation rejects
	version, _ := ctx.ParamsInt("version")
	return &gruenthttp.Request[Input]{
		Span: span, FiberContext: ctx, Context: ctx.UserContext(),
		Input: Input{
			BearerToken: *bearerToken, SpaceId: ctx.Query("spaceId"), ChannelId: ctx.Params("channelId"),
			Version: version,
		},
	}, nil
}
