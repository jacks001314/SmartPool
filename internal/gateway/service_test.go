package gateway

import (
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
