package apikit

import (
	"context"
	"net/http"
	"regexp"
)

// FixtureScopeHeader names the walk a request belongs to. The platform's preview and verify walks
// send it on every call they make (a fresh UUID per test); a person's browser never does.
//
// It is a request header the caller sets, so it is NOT trusted here: the identity middleware calls
// TrustFixtureScope only for a request signed in as a platform-seeded account (the verifier or the
// demo account), and only then does the scope reach the context. Anyone else's header is ignored.
const FixtureScopeHeader = "X-Fixture-Scope"

// A scope is a UUID. Anything else is refused rather than stored: the value is written into a
// record, so it is held to the one shape the harness mints.
var fixtureScopeRE = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

type fixtureScopeContextKey struct{}

// FixtureScope returns the walk scope the request was trusted to carry, or "" for an ordinary
// request. The data store reads it: a record created under a scope is hidden from every other
// caller and expires on its own.
func FixtureScope(ctx context.Context) string {
	s, _ := ctx.Value(fixtureScopeContextKey{}).(string)
	return s
}

// WithFixtureScope returns ctx carrying scope. It is for the data layer's tests and for
// TrustFixtureScope; a handler never calls it.
func WithFixtureScope(ctx context.Context, scope string) context.Context {
	return context.WithValue(ctx, fixtureScopeContextKey{}, scope)
}

// TrustFixtureScope returns ctx carrying the request's scope header when it is well formed. Call
// it only after the caller has been verified as a platform-seeded account; for any other caller
// leave ctx alone.
func TrustFixtureScope(ctx context.Context, r *http.Request) context.Context {
	scope := r.Header.Get(FixtureScopeHeader)
	if !fixtureScopeRE.MatchString(scope) {
		return ctx
	}
	return WithFixtureScope(ctx, scope)
}
