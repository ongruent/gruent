package testrunsCreate

import (
	"context"
	"errors"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"
	sqldb "github.com/ongruent/gruent/db/sqlc"
	"github.com/ongruent/gruent/services/http-api/services/sqlc"
)

var queryChannel = func(ctx context.Context, id string) (sqldb.AppChannel, error) {
	return sqlc.Queries.GetChannel(ctx, id)
}

var querySpace = func(ctx context.Context, id string) (sqldb.AppSpace, error) {
	return sqlc.Queries.GetSpace(ctx, id)
}

// resolveOrganization binds a run to the canonical space and organization for its channel.
func resolveOrganization(ctx context.Context, spaceID, channelID string) (string, error) {
	channel, err := queryChannel(ctx, channelID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", fiber.NewError(fiber.StatusNotFound, "channel not found")
		}
		return "", err
	}
	if channel.SpaceID != spaceID {
		return "", fiber.NewError(fiber.StatusNotFound, "channel not found")
	}
	space, err := querySpace(ctx, spaceID)
	if err != nil {
		return "", err
	}
	return space.OrganizationID, nil
}
