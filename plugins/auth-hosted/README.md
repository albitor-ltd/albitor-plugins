# Hosted sign-in auth plugin (`auth-hosted`)

The `auth@1` plugin for the hosted lane. A schema-2 plugin: `.claude-plugin/plugin.json` declares what
it provides, requires and contributes, and the platform composer renders it into a new app.

`auth-cognito` does not work on the hosted lane. The hosted-app auth module's Cognito client is public
(no secret) and allows only the OAuth authorization code flow and refresh, not `USER_PASSWORD_AUTH`,
and the module hands the function `AUTH_ISSUER`, `AUTH_CLIENT_ID`, `AUTH_JWKS_URL` and friends, not a
pool id and a region. So `auth-cognito` answers 503 there. `auth-hosted` is the provider for that
client; `auth-cognito` stays the plugin for an app's own account (BYOA), unchanged.

People sign in on Cognito managed login, branded from the app's look, on the app's own Cognito prefix
domain. A branding change can take 1-3 minutes to show. **The app has no password
field, no sign-up screen and no reset screen**: Cognito's pages do sign-up, email confirmation,
password reset, an invited person's new password and any MFA.

**Sign-up mode.** The plugin does not set `sign_up`: the plan's access pick owns it (`open` by default,
`invite_only` optional), and the hosted pool follows the manifest. The invite-only, no-email People screen belongs to `auth-cognito` on the BYOA lane and is not
part of this plugin. Nothing here changes with that screen.

**Sign-up domains.** `services.auth.signup_domains` in `albitor.yaml` is the supported way to limit
sign-up to named email domains (off by default). The compiler renders it as the `SIGNUP_DOMAINS`
config entry below, so the app never declares that key itself. See "Who may hold a session". The list
holds every token on both lanes (`auth-cognito` does the same), so it also refuses existing users and
invitees on unlisted domains: choose it before launch, or include every current user's domain.

## What it ships

The identity core is seeded once into the app (the app owns it from then on). The hosted sign-in
routes and the screens are worked examples under `skills/auth-hosted/examples/`, laid out by
repository path, which the skill tells a coder to copy and alter.

| Repository path in the app | Seeded | What |
| --- | --- | --- |
| `api/internal/identity/` | yes | `Identity`, `Owner(r)` (an owner and an error), `FromContext`: the one identity API handlers use (the same as `auth-cognito`'s) |
| `api/internal/shell/identity_verify.go` | yes | `IdentityVerify` (`api.middleware`, default-deny: only `/api/health`, the exact sign-in routes in `publicRoutes` and, in posture public, the routes in `AUTH_PUBLIC_ROUTES` pass with no session, plus `POST /events` on a function the platform runs for a schedule or queue, where `AWS_LWA_PASS_THROUGH_PATH` is `/events`), `IdentityRoutes` (`api.routes`): `GET /api/me` |
| `api/internal/shell/identity_token.go` | yes | RS256 check against the pool's JWKS, standard library only |
| `api/internal/shell/identity_hosted.go` | yes | The environment, the ID-token gate, refresh, the sign-up domain rule, the cookies |
| `api/internal/shell/identity_public.go` | yes | The browse posture: the public-route list, its matcher and the public-write body cap. A listed route takes identity as optional: a valid token is used, none is anonymous, a bad one is 401 |
| `api/internal/shell/identity_test.go`, `identity_public_test.go` | yes | The gate, token and domain-rule hardening tests, and the public-route tests |
| `web/src/lib/auth/session.ts`, `guard.ts` and tests | yes | `getSession()` and the `requireSession` route guard |
| `web/src/lib/shell/scope.d/auth-hosted.ts` | yes | Exports the name `web.route-guard` resolves to |
| `web/tests/auth/provider.ts` | yes | The `auth@2` provider |
| `api/internal/shell/identity_flows.go` | example | `/api/auth/*`: login, callback, sign-out (the JSON call the Sign out button fetches, or a same-site form post answered 303 to Cognito's sign-out page for a client with no script; a local run answers any client 200) and account deletion, and `OnAccountDeleted` |
| `api/openapi.yaml` | example | api-go's contract plus the `GET /api/me` entry (200 identity, 401 signed out) |
| `web/src/lib/auth/client.ts` | example | `loginUrl`, `signOut`, `signOutAndLeave`, `deleteAccount` |
| `web/src/routes/(auth)/` | example | Sign-in (redirect), account, delete-account confirmation and refusal screens, written against the `component-kit@2` exports (`Button`) |
| `web/tests/journeys/sign-in.spec.ts` | example | The sign-in journey: the hand-over, a failed sign-in that does not loop, the refusal page, the account page (reached by its link) and the Sign out button |
| `web/src/routes/+layout.ts`, `web/src/lib/shell/AccountBar.svelte` | example | Hides the nav from a signed-out visitor (it fails closed when the session read errors); the account link and the Sign out POST form button (replaces the web-svelte shell's empty AccountBar) |

It requires `api-runtime@1`, `web-framework@1`, `component-kit@2` and `deploy-target@1` (the deploy
target realises the pool from `services.auth`). It contributes `services.auth` (`provider: cognito`,
`posture: private`; `sign_up` comes from the plan) and no Terraform. The module stays stdlib-only, because
`api/go.mod` is `api-go`'s.

Switching auth after the first compose keeps the files you were seeded with (they are app-owned):
remove the `/api/me` entry from `api/openapi.yaml` yourself if the app no longer serves it.

## The environment

All of these come from the auth module's `environment` output; **if any is missing or malformed, every
`/api` route but `/api/health` answers 503** (fail closed; a partial set is never a fallback).

| Variable | Used for |
| --- | --- |
| `AUTH_ISSUER` | the `iss` every token must carry; its host is where `DeleteUser` is called |
| `AUTH_CLIENT_ID` | the `aud` of an ID token (`client_id` of an access token); the public client |
| `AUTH_JWKS_URL` | the pool's signing keys |
| `AUTH_POSTURE` | `private` or `public`. `public` opens only the routes in `AUTH_PUBLIC_ROUTES`; everything else stays default-deny. A deployed function never acts for the anonymous owner |
| `AUTH_PUBLIC_ROUTES` | with `public`: `services.auth.public_routes` as written, joined by commas. Web entries start with `/` and are the web guard's; API entries are `METHOD /api/path` (`{param}` is one segment, a trailing `/*` is one or more). Required and non-empty with `public`, refused with `private`; a malformed entry closes the API |
| `AUTH_PUBLIC_BODY_MAX` | with `public`: the byte cap on a public non-`GET` body (413 over it); 16384 when unset |
| `AUTH_LOGIN_URL` | the authorize request, less `state` and the PKCE parameters, which the API appends. Its `scope` and `redirect_uri` are used as written: the scope is the deploy's to grant. The token and revoke endpoints are the scheme and host of this URL plus `/oauth2/token` and `/oauth2/revoke` |
| `AUTH_LOGOUT_URL` | Cognito's sign-out page, which returns to the site |
| `SIGNUP_DOMAINS` | optional: email domains allowed to sign in (below). A malformed entry also closes the API |

A local run (`ALBITOR_LOCAL=1`) uses `api-go`'s local issuer instead, as `auth-cognito` does, and never
beside the variables above or on a deployed function. There the hosted routes say they are not available.

## The flow

1. `GET /api/auth/login?next=` makes a random state and a PKCE verifier, keeps the state, the verifier
   (with its issue time) and `next` in three short-lived `__Host-` cookies (HttpOnly, Secure, SameSite=Lax,
   Path=/, 10 minutes), and redirects to `AUTH_LOGIN_URL` plus `state`, `code_challenge` and
   `code_challenge_method=S256`. `next` is kept only if it is a path on this site: a scheme, host, `//`,
   a backslash, a control character, `/api/...` or one of the sign-in screens becomes `/`.
2. `GET /api/auth/callback` checks the state against the cookie in constant time, refuses a missing or
   over-old verifier, exchanges the code at `/oauth2/token` (form post: `client_id`, `code_verifier`,
   `redirect_uri`; no secret), verifies the ID token (signature, `iss`, `aud`, `token_use`, expiry),
   requires `email_verified`, applies the domain rule, then sets the session.
3. Any failure redirects to `/sign-in?error=<code>`; the sign-in page shows it and does not redirect
   again. A domain refusal redirects to `/not-allowed` (no address in the URL) and sets no session. A
   cookie value over 4000 bytes is refused (`toolarge`) rather than dropped by the browser, which would
   loop. As a last guard against a loop the cause of which is not known (a browser that blocks the
   cookies), the sign-in page does not hand the browser to Cognito again when an automatic redirect
   brings it back within 30 seconds in the same tab; it says "We could not keep you signed in". Such
   a redirect is one carrying `next` (the route guard always sets it) that is not a clicked link, and
   seeing a session forgets the earlier hand-over, so typing or visiting `/sign-in` again, clicking
   Sign in again and signing out soon after signing in are never held back. Still held back, signed
   out in one tab within 30 seconds: loading the same private address (or `/sign-in?next=`) a second
   time, and opening a private page again after backing out of Cognito's page.
4. An expired session is refreshed from the refresh cookie at the token endpoint (`refresh_token` grant).
   A refused refresh token ends the session; an unreachable endpoint is a 503 and keeps it.
5. `POST /api/auth/sign-out` revokes the refresh token (`/oauth2/revoke`, best effort), clears the
   cookies and answers `{"logout_url": ...}`. The Sign out button is a POST form, never a link (a
   link can be followed from another site). With script it is intercepted: the button signs out by
   `fetch` and then sets `location` to that `logout_url`, so Cognito's own cookie is cleared too;
   without it the next "Sign in" would skip the password. It is not a plain form post answered by a
   303 to Cognito: the hosted site's CSP has `form-action 'self'`, which the browser applies to the
   redirect's target, so that sign-out is blocked. The API still takes a form post (a client with no
   script) only when the browser says it is same-origin (`Sec-Fetch-Site`, or `Origin` equal to the
   host) and answers `303` to the `logout_url`. In a local run, which has no Cognito, a sign-out
   from any client (JSON or form) is answered locally: cookies cleared, `200 {}` for JSON, `303` to
   `/sign-in` for a form. The button first runs the hooks registered with `onBeforeSignOut`
   (web-svelte's `lib/shell/signout.ts`), which is where a data layer wipes its local copy. Sign-out
   revokes the refresh token, but an ID token already issued stays valid until it expires (at most
   an hour).
6. `POST /api/auth/delete` is the person deleting their own account (below).

Both POSTs need `Content-Type: application/json` (415 otherwise), so another site's HTML form cannot
sign anyone out or delete anything. That is the same defence `auth-cognito` uses, with the Strict cookies.

### The cookies

Every cookie is a `__Host-` cookie: Secure, `Path=/`, no `Domain`. Every app is a subdomain of one
shared domain, so a sibling app could otherwise plant a cookie of the same name for this one; a browser
refuses to accept a `__Host-` cookie from anywhere but this host. The refresh cookie is therefore sent
with every request to the site, not only the API's. A refresh that returns a new refresh token
replaces the cookie.

### Why the callback does not redirect (the Strict cookie)

The session cookies are `SameSite=Strict`. The callback is reached by a cross-site top-level navigation
(from Cognito). A browser **stores** a Strict cookie set on that response, but does **not send** it on
any request whose navigation chain began on another site, and the 302 the callback would make to `next`
is such a request: the first page load would arrive with no session and the guard would send the person
back to sign in. Measured in Chromium: after a cross-site navigation, a 302 to `/me` arrives with no
cookie, and a 200 page with `<meta http-equiv="refresh" content="0;url=/me">` arrives with it.

So the callback answers a **200 HTML page** that navigates itself with a meta refresh (and a link, for
a browser that will not). A navigation started by a page of this site is same-site. The page needs no
script, so a strict Content-Security-Policy does not block it. The cookies stay Strict; nothing falls
back to Lax. (The transient login cookies are Lax on purpose: they must be sent on the return
navigation. They hold no session.)

### Who may hold a session (`email_verified` and `SIGNUP_DOMAINS`)

The client is public, so anyone can run the authorization code flow themselves and present the tokens
to the API. The rule is therefore not only at the callback: one function, `acceptIDToken`, is applied
to **every** ID token the API takes: at the callback, on every refresh, and on **every request**, whether
the token arrives as a bearer header or a session cookie. It must be an ID token (the gate accepts ID
tokens only, never an access token, which carries no email), the address must be present and verified,
and `SIGNUP_DOMAINS` must allow it. The one exception is the platform-seeded accounts on
`albitor-verify.invalid` and `albitor-demo.invalid`, which always pass (the address must still be
verified) so that journeys and the demo sign-in work whatever the app sets. The address is trimmed
and lower-cased once, there.

`SIGNUP_DOMAINS` is a comma- or space-separated list of `example.org` (exactly that domain) or
`*.example.org` (any subdomain, not the bare domain). Unset or empty means any verified address. A
malformed entry closes the API. Cognito's sign-up page cannot apply it, which is why it is here. A
person can change their own email to another verified address, so it is the token's address, every
time (a string comparison, no call). At the callback a refusal goes to `/not-allowed` and sets no
session; elsewhere it answers `401 email_not_allowed` and clears the session cookies, and the route
guard sends the person to `/not-allowed`. Cognito still holds the account of a refused person;
removing it is the operator's.

Why the exemption is safe: nobody outside the platform can hold a verified address on those domains
in the hosted pool (terraform-aws-hosted-app `modules/auth`, read 2026-10-26). Self sign-up (`open`)
needs a confirmation code mailed to the address, and `.invalid` (RFC 2606) never receives mail. A
person moving their own email to one needs the same code, because
`attributes_require_verification_before_update = ["email"]`. The app client cannot write
`email_verified` (`write_attributes` omits it) and the only identity provider is `COGNITO`, so no
federated mapping can assert an address. The pool has no Lambda trigger (no pre-sign-up auto-verify,
which the deploy floor refuses), and invite-only pools are admin-created. The seeded accounts are
created by the platform with the address already verified. If the pool ever gains a federated
provider or a trigger, revisit this.

### Account deletion

Cognito's `DeleteUser` takes the person's **access** token and needs the `aws.cognito.signin.user.admin`
scope on it. The API holds no access token (the session is the ID token), so it first trades the refresh
cookie for a fresh one (which also means a stale session cannot delete an account), checks the scope,
and calls `DeleteUser`. A token without the scope is refused up front with `403 scope_missing` and a
clear message; Cognito's own refusal of the scope reads the same. **The deploy must grant the scope**
(it is the module's `AUTH_LOGIN_URL` scope; this plugin never adds one). On success the cookies are
cleared and the logout URL is returned.

To remove an app's own data for the person, set `shell.OnAccountDeleted` from the app's code (an `init`
in a file of its own, never an edit to the seeded file). It runs once after the account is deleted with
the session's identity. The person cannot retry (the account is gone), so a failure is logged, not
returned: make it idempotent and keep an erasure job as the backstop.

## Requirements on the deploy target

- **Hosted login must be on** (the module's site is set), so `AUTH_LOGIN_URL` and `AUTH_LOGOUT_URL`
  exist, with the callback `<site>/api/auth/callback` and logout `<site>/` registered on the client.
- **The route `/api` must reach the API** (CloudFront does), so `/api/auth/callback` is the API's.
- **Account deletion needs the `aws.cognito.signin.user.admin` scope** on the client and in
  `AUTH_LOGIN_URL`.

## Unconfirmed people

Someone who signed up on managed login but never entered the emailed code is unconfirmed, and the
app has no screen of its own to help them:

- Managed login offers "Resend code" only on the confirm screen straight after sign-up.
- Signing in while unconfirmed shows "User is not confirmed", and forgot-password fails.
- Recovery is to sign up again with the same address. A `terraform-aws-hosted-app` release that
  carries PR #40 has a PreSignUp trigger that replaces the unconfirmed user and sends a fresh code.
- The verification email states the code lifetime (24 hours; 1 hour for a password reset).
- The app must not add its own sign-up or confirm screens.

## Known gaps

- Two tabs that start a sign-in at once share one set of transient cookies: the later tab's state
  replaces the earlier's, so the earlier tab's callback fails (`/sign-in?error=failed`) and the person
  continues from there. Nothing is signed in wrongly.

- No "You have signed out" or "Your account has been deleted" banner on the home page: Cognito returns to
  a fixed `<site>/`, and the home page is the app's. An app with every page private sends a signed-out
  visitor straight back to Cognito's sign-in; give the app a public landing page if that is not wanted.
- The refusal page's "contact" line is generic; reword it for the service.
- Logic ships as files seeded once into the app, not a versioned module. An app owns its copy from
  the first compose; a fix in a later release reaches new apps only.

## Verification

`scripts/verify-auth.sh auth-hosted` (run by CI) lays this plugin over `api-go`'s tree, renders the router
with this plugin's slots, and runs `gofmt`, `go build`, `go vet` and `go test`: the flow against a fake
Cognito (JWKS, token, revoke and `DeleteUser`) and the local issuer. `tests/compose` runs the real
manifest parser, the `auth@1` conformance suite and the composer over this plugin in the default
profile, on every `component-kit@2` kit. `scripts/compose-check.sh --build` builds the composed web tree.
The journey needs a hosted pool, so it runs in a deployed run, where `test-playwright`'s `auth.setup.ts`
signs in on Cognito's page once.
