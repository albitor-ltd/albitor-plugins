package shell

import (
	"net/http"
	"testing"
)

// An invite-only app has no self-service password reset: an administrator resets a password from
// People. Whatever the app's sign-in routes are, forgot and reset must answer 404 there, even when
// the pool would accept them. This is seeded, so an app that edits its routes cannot drop it; it
// holds with or without the plugin's sign-in example (with none, nothing serves the paths and the
// catch-all answers the 404).
func TestInviteOnlyAppAnswersForgotAndResetWith404(t *testing.T) {
	f, srv := newFakeCognito(t)
	for _, op := range []string{"ForgotPassword", "ConfirmForgotPassword"} {
		f.answer(op, func(map[string]any) (int, any) { return http.StatusOK, map[string]any{} })
	}
	h := composeIdentity(signIn{auth: &cognitoAuth{
		clientID: testClientID, endpoint: srv.URL + "/", client: srv.Client(),
		signUp:   "invite_only",
		verifier: newCognitoVerifier(f.issuer, testClientID, f.issuer+"/.well-known/jwks.json", srv.Client()),
	}})
	for _, path := range []string{"/api/auth/forgot", "/api/auth/reset"} {
		rec := authDo(t, h, http.MethodPost, path,
			`{"email":"a@example.invalid","code":"123456","password":"Long-enough-1"}`, nil)
		if rec.Code != http.StatusNotFound {
			t.Errorf("invite-only POST %s = %d, want 404 (no self-service reset; an administrator resets it): %s",
				path, rec.Code, rec.Body.String())
		}
	}
}
