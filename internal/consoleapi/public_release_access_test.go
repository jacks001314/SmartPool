package consoleapi_test

import (
	"net/http"
	"testing"
)

func TestPublicReleaseRequiresSession(t *testing.T) {
	env := newTestEnvBase(t, nil)
	status, body, _ := env.requestJSON(t, http.MethodGet, env.console.URL+"/api/v1/public/release", nil, nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("status=%d body=%v, want 401", status, body)
	}
}
