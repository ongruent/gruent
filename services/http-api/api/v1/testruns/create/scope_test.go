package testrunsCreate

import (
	"context"
	"testing"

	"github.com/gofiber/fiber/v2"
	sqldb "github.com/ongruent/gruent/db/sqlc"
)

func stubScope(t *testing.T, spaceID string) {
	t.Helper()
	oldChannel, oldSpace := queryChannel, querySpace
	queryChannel = func(_ context.Context, _ string) (sqldb.AppChannel, error) {
		return sqldb.AppChannel{SpaceID: spaceID}, nil
	}
	querySpace = func(_ context.Context, _ string) (sqldb.AppSpace, error) {
		return sqldb.AppSpace{OrganizationID: "org-1"}, nil
	}
	t.Cleanup(func() { queryChannel, querySpace = oldChannel, oldSpace })
}

func TestResolveOrganizationRejectsCrossSpaceChannel(t *testing.T) {
	stubScope(t, "space-2")
	_, err := resolveOrganization(context.Background(), "space-1", "channel-1")
	fiberError, ok := err.(*fiber.Error)
	if !ok || fiberError.Code != fiber.StatusNotFound {
		t.Fatalf("error = %v; want 404", err)
	}
}

func TestResolveOrganizationUsesCanonicalSpace(t *testing.T) {
	stubScope(t, "space-1")
	organizationID, err := resolveOrganization(context.Background(), "space-1", "channel-1")
	if err != nil {
		t.Fatal(err)
	}
	if organizationID != "org-1" {
		t.Fatalf("organization ID = %q; want org-1", organizationID)
	}
}
