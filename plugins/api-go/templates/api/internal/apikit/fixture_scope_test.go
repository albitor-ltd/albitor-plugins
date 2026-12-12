package apikit

import (
	"context"
	"net/http"
	"testing"
)

const testScope = "0f8fad5b-d9cb-469f-a165-70867728950e"

func TestTrustFixtureScope(t *testing.T) {
	for name, tc := range map[string]struct{ header, want string }{
		"a uuid is carried":  {testScope, testScope},
		"no header":          {"", ""},
		"not a uuid":         {"room-walk", ""},
		"upper case":         {"0F8FAD5B-D9CB-469F-A165-70867728950E", ""},
		"trailing junk":      {testScope + "x", ""},
		"a header injection": {testScope + "\r\nX: y", ""},
	} {
		t.Run(name, func(t *testing.T) {
			r, _ := http.NewRequest(http.MethodGet, "/api/x", nil)
			if tc.header != "" {
				r.Header.Set(FixtureScopeHeader, tc.header)
			}
			if got := FixtureScope(TrustFixtureScope(context.Background(), r)); got != tc.want {
				t.Fatalf("scope = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestFixtureScopeAbsentFromPlainContext(t *testing.T) {
	if got := FixtureScope(context.Background()); got != "" {
		t.Fatalf("scope = %q, want empty", got)
	}
}
