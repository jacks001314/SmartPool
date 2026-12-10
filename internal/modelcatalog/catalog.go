package modelcatalog

import (
	"context"
	"sort"
	"time"

	"github.com/syntropy/model-gateway/internal/store"
)

// AvailableRoutes returns enabled model routes that at least one active
// connection can serve. Discovered upstream models without a curated route are
// exposed as provider/model routes with unknown metadata and zero pricing.
func AvailableRoutes(ctx context.Context, st store.Store, tenantID, credentialSource string) ([]store.ModelRoute, error) {
	allRoutes, err := st.ListModelRoutes(ctx, true)
	if err != nil {
		return nil, err
	}
	var connections []store.ProviderConnection
	var discoveredByConnection map[string][]string
	if credentialSource == store.CredentialSourcePlatform {
		connections, err = st.ListPlatformConnections(ctx)
		if err != nil {
			return nil, err
		}
		discoveredByConnection, err = st.ListPlatformConnectionModels(ctx)
	} else {
		connections, err = st.ListConnections(ctx, tenantID)
		if err != nil {
			return nil, err
		}
		discoveredByConnection, err = st.ListConnectionModels(ctx, tenantID)
	}
	if err != nil {
		return nil, err
	}

	active := make([]store.ProviderConnection, 0, len(connections))
	for _, connection := range connections {
		if connection.Enabled && connection.Status == store.ConnectionActive {
			active = append(active, connection)
		}
	}

	globalRoutes := make(map[string]store.ModelRoute, len(allRoutes))
	for _, route := range allRoutes {
		globalRoutes[route.PublicModelID] = route
	}

	result := make([]store.ModelRoute, 0, len(allRoutes))
	seen := make(map[string]struct{}, len(allRoutes))
	for _, route := range allRoutes {
		if !route.Enabled {
			continue
		}
		if ConnectionsSupportRoute(route, active, discoveredByConnection) {
			result = append(result, route)
			seen[route.PublicModelID] = struct{}{}
		}
	}

	now := time.Now().UTC()
	for _, connection := range active {
		for _, upstreamModelID := range discoveredByConnection[connection.ID] {
			publicModelID := connection.Provider + "/" + upstreamModelID
			if _, curated := globalRoutes[publicModelID]; curated {
				continue
			}
			if _, exists := seen[publicModelID]; exists {
				continue
			}
			result = append(result, store.ModelRoute{
				PublicModelID: publicModelID, Provider: connection.Provider, UpstreamModelID: upstreamModelID,
				DisplayName: upstreamModelID, Enabled: true, Capabilities: []string{}, CreatedAt: now, UpdatedAt: now,
			})
			seen[publicModelID] = struct{}{}
		}
	}

	sort.Slice(result, func(i, j int) bool { return result[i].PublicModelID < result[j].PublicModelID })
	return result, nil
}

// ConnectionsSupportRoute reports whether any of the supplied connections
// advertises the route's provider and upstream model.
func ConnectionsSupportRoute(route store.ModelRoute, connections []store.ProviderConnection, discoveredByConnection map[string][]string) bool {
	for _, connection := range connections {
		if connection.Provider == route.Provider && supports(discoveredByConnection[connection.ID], route.UpstreamModelID) {
			return true
		}
	}
	return false
}

func supports(discovered []string, upstreamModelID string) bool {
	if len(discovered) == 0 {
		return true
	}
	for _, modelID := range discovered {
		if modelID == upstreamModelID {
			return true
		}
	}
	return false
}
