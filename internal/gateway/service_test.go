package gateway

import (
	"context"
	"testing"

	"github.com/syntropy/model-gateway/internal/providerengine"
	"github.com/syntropy/model-gateway/internal/store"
)

func TestSelectPooledConnectionUsesHighestPriorityGroup(t *testing.T) {
	connections := []store.ProviderConnection{
		{ID: "con_low", RoutingPriority: 50, RoutingWeight: 100},
		{ID: "con_primary_a", RoutingPriority: 100, RoutingWeight: 1},
		{ID: "con_primary_b", RoutingPriority: 100, RoutingWeight: 1},
	}
	for attempt := 0; attempt < 200; attempt++ {
		selected := selectPooledConnection(connections)
		if selected == nil {
			t.Fatal("expected a selected connection")
		}
		if selected.RoutingPriority != 100 {
			t.Fatalf("selected lower-priority connection on attempt %d: %+v", attempt, selected)
		}
		if selected.ID != "con_primary_a" && selected.ID != "con_primary_b" {
			t.Fatalf("selected connection outside priority group: %+v", selected)
		}
	}
}

func TestSelectPooledConnectionHandlesEmptyPoolAndMissingWeights(t *testing.T) {
	if selected := selectPooledConnection(nil); selected != nil {
		t.Fatalf("empty pool selected %+v", selected)
	}
	connections := []store.ProviderConnection{
		{ID: "con_zero_weight", RoutingPriority: 7, RoutingWeight: 0},
	}
	selected := selectPooledConnection(connections)
	if selected == nil || selected.ID != "con_zero_weight" {
		t.Fatalf("expected zero-weight connection to receive minimum weight, got %+v", selected)
	}
}

func TestMapEngineErrorPreservesProviderParam(t *testing.T) {
	mapped := mapEngineError(&providerengine.Error{
		Status: 400, Code: "context_length_exceeded", Message: "The context is too long.", Param: "input",
	})
	if mapped.Status != 400 || mapped.Code != "context_length_exceeded" || mapped.Param != "input" {
		t.Fatalf("unexpected gateway error: %#v", mapped)
	}
}

func TestRankPooledConnectionsOrdersPriorityGroupsAndRetainsEveryCandidate(t *testing.T) {
	connections := []store.ProviderConnection{
		{ID: "con_low", RoutingPriority: 10, RoutingWeight: 1},
		{ID: "con_primary_b", RoutingPriority: 100, RoutingWeight: 3},
		{ID: "con_middle", RoutingPriority: 50, RoutingWeight: 1},
		{ID: "con_primary_a", RoutingPriority: 100, RoutingWeight: 1},
	}
	ranked := rankPooledConnections(connections)
	if len(ranked) != len(connections) {
		t.Fatalf("ranked candidate count=%d, want %d", len(ranked), len(connections))
	}
	if ranked[0].RoutingPriority != 100 || ranked[1].RoutingPriority != 100 || ranked[2].RoutingPriority != 50 || ranked[3].RoutingPriority != 10 {
		t.Fatalf("unexpected priority order: %+v", ranked)
	}
	seen := make(map[string]bool)
	for _, connection := range ranked {
		seen[connection.ID] = true
	}
	for _, connection := range connections {
		if !seen[connection.ID] {
			t.Fatalf("candidate %s was dropped: %+v", connection.ID, ranked)
		}
	}
}

func TestShouldRetryWithNextConnection(t *testing.T) {
	ctx := context.Background()
	if !shouldRetryWithNextConnection(ctx, &providerengine.Error{Status: 502, Code: "provider_unavailable"}, 1, 2) {
		t.Fatal("provider outage should fail over")
	}
	if !shouldRetryWithNextConnection(ctx, &providerengine.Error{Status: 424, Code: "provider_auth_failed"}, 1, 2) {
		t.Fatal("provider authentication failure should fail over")
	}
	if shouldRetryWithNextConnection(ctx, &providerengine.Error{Status: 400, Code: "invalid_request"}, 1, 2) {
		t.Fatal("invalid client requests must not be replayed")
	}
	if shouldRetryWithNextConnection(ctx, &providerengine.Error{Status: 502, Code: "provider_unavailable"}, 2, 2) {
		t.Fatal("the final candidate must not trigger another retry")
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if shouldRetryWithNextConnection(canceled, &providerengine.Error{Status: 502, Code: "provider_unavailable"}, 1, 2) {
		t.Fatal("a canceled client request must not fail over")
	}
}
