package consoleapi

import "testing"

func TestSafeReturnToAllowsConsolePagesOnly(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{name: "download", raw: "/download", want: "/download"},
		{name: "desktop authorize", raw: "/authorize?client_id=syntropy-desktop", want: "/authorize?client_id=syntropy-desktop"},
		{name: "absolute URL", raw: "https://example.com/download"},
		{name: "protocol relative", raw: "//example.com/download"},
		{name: "other console page", raw: "/app/overview"},
		{name: "fragment", raw: "/download#section"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := safeReturnTo(test.raw); got != test.want {
				t.Fatalf("safeReturnTo(%q) = %q, want %q", test.raw, got, test.want)
			}
		})
	}
}
