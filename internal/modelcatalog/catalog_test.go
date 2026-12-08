package modelcatalog

import (
	"context"
	"testing"
	"time"

	"github.com/syntropy/model-gateway/internal/store"
	storememory "github.com/syntropy/model-gateway/internal/store/memory"
)

func TestAvailableRoutesDoesNotRediscoverDisabledRoute(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := storememory.New()
	now := time.Now().UTC()
	connection := store.ProviderConnection{
		ID: "conn_platform", Provider: "openai", Scope: store.ConnectionScopePlatform,
		Enabled: true, Status: store.ConnectionActive, CreatedAt: now, UpdatedAt: now,
	}
	if err := db.CreateConnection(ctx, &connection); err != nil {
		t.Fatal(err)
	}
	if err := db.ReplaceConnectionModels(ctx, connection.ID, []string{"anna/disabled", "anna/enabled"}, now); err != nil {
		t.Fatal(err)
	}
	db.SeedModelRoutes(
		store.ModelRoute{
			PublicModelID: "openai/anna/disabled", Provider: "openai", UpstreamModelID: "anna/disabled",
			DisplayName: "Disabled", Enabled: false, CreatedAt: now, UpdatedAt: now,
		},
		store.ModelRoute{
			PublicModelID: "openai/anna/enabled", Provider: "openai", UpstreamModelID: "anna/enabled",
			DisplayName: "Enabled", Enabled: true, CreatedAt: now, UpdatedAt: now,
		},
	)

	routes, err := AvailableRoutes(ctx, db, "", store.CredentialSourcePlatform)
	if err != nil {
		t.Fatal(err)
	}
	found := make(map[string]bool, len(routes))
	for _, route := range routes {
		found[route.PublicModelID] = true
	}
	if found["openai/anna/disabled"] {
		t.Fatalf("disabled route was rediscovered: %+v", routes)
	}
	if !found["openai/anna/enabled"] {
		t.Fatalf("enabled route is missing: %+v", routes)
	}
}
