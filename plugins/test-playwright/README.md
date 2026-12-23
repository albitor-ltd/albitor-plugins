# test-playwright

The `test-harness@1` plugin
([ADR-0090](https://github.com/albitor-ltd/albitor) sections 2 and 13, albitor-ltd/albitor#3175).
The Playwright journey harness, composed into a new app's `web/tests/` by the platform's composer.
It comes from the starter's `web/tests` harness and the harness fixes made while building plantrain.

## What it provides

- **A journey harness** (`helpers/journey.ts`): `test` and `expect` over a browser context whose
  every page is watched from before its first navigation, and `journeyStep`, which judges each
  screen (an enforced Content-Security-Policy refusal, an uncaught exception, a `<title>` that is
  not a short name), photographs it and appends a ledger line when an automated walk asks for it.
  On a deployed walk the context also keeps the page's own API reads inside the app's throttle
  (`helpers/throttle.ts`): at most four in flight, and a 429 or 503 retried with jittered backoff
  before the page sees it. Writes are never retried. The retries are not silent: each screen's API
  reads, throttle retries, reads still throttled and peak queue go in the ledger line and the
  `throttle-retries` annotation; a read still throttled fails the step, and a screen that needed
  more than one retry or fired more than 8 reads raises a `request-budget` annotation.
- **Sign-in per auth socket** (`auth.setup.ts`, `helpers/local-auth.ts`, `helpers/storage-state.ts`,
  `helpers/credentials.ts`): one sign-in for the whole suite, the local test identities (`alice`,
  `bob`, `admin`) the api-runtime plugin's local issuer mints, and the platform walk's credentials
  file. `helpers/auth-v2.ts`, `helpers/roles.ts` and `helpers/browser-signin.ts` are the `auth@2`
  interface (`roles()`, `seed(role)`, `signInAs(role)`) an auth plugin's `web/tests/auth/provider.ts`
  instantiates, and `roles.spec.ts` its per-role check: every declared role signs in as an account
  holding that group alone. Role passwords reach the run only through the journey credentials file
  (`ALBITOR_JOURNEY_CREDENTIALS`), never the environment. Its shape:
  `{"username","password","sign_in_route","roles":{"<role>":{"username","password"}}}`;
  `roles.<role>.password` is required, `roles.<role>.username` defaults to
  `<role>@albitor-role.invalid`. `roles.spec.ts` fails when `albitor.yaml` declares roles but
  `web/tests/auth/provider.ts` is missing.
- **The sign-up mailbox** (`helpers/mailbox.ts`): how the one sign-up spec reads its confirmation
  email.
- **Hosted sign-up and sign-in** (`helpers/hosted-account.ts`): for a journey spec on the provider's
  hosted page. They wait for the form that is really showing before filling it, and
  `expectWrongPasswordRefused` checks a wrong password is refused, there or on the app's own form.
- **Fixtures and seed helpers** (`helpers/seed.ts`, `helpers/fixture-scope.ts`): records created
  through the app's own API and deleted again, exactly those and no others. `createMany` seeds with
  4 in flight and `create` retries a 429 or 503 with bounded jittered backoff. `uniqueName` makes a
  short, realistic display name ("Annual review Amber Court 4821", never a UUID: seeded names render in
  the app's screens and screenshots); `uniqueKey` is the long, certain form for a value that is never
  drawn (a slug, an email local part). Cleanup is by id, so names never decide isolation.
- **Preview seeding** (`helpers/preview-seed.ts`): seed a deployed preview once through the app's real
  API, keyed by the preview URL, and reuse it across walks. Never a test-only route in the app.
- **An axe audit** (`helpers/a11y.ts`, `a11y.spec.ts`): WCAG 2.2 A and AA, with reasoned waivers.
- **A smoke test** (`smoke.spec.ts`): the shell loads and the API keeps the edge error contract.
- **A read-only CI workflow** (`.github/workflows/journeys.yml`): `contents: read`, every action
  pinned to a commit, no secret, runs the unit tests and the journeys.
- Skills `test-playwright` (writing journeys) and `wcag-22-aa` (the WCAG 2.2 A and AA reference,
  absorbed from the four design-system plugins, which each carried a copy).

## Layout

```text
.claude-plugin/plugin.json   schema-2 manifest
templates/web/tests/**       composed into the app at the same paths
templates/.github/workflows/ the CI workflow: starting point (manifest mode `managed` until the platform admits example)
skills/                      test-playwright, wcag-22-aa
```

The harness is its own npm package (`web/tests/package.json` with a lockfile). The composer does not
merge dependencies into `web/package.json` yet (ADR-0090 amendment of 2026-10-14, item 7), and the
web-framework plugin owns that file, so the harness resolves `@playwright/test` and
`@axe-core/playwright` from `web/tests/node_modules`. The Playwright config lives in
`web/tests/playwright.config.ts`, not `web/`. The web server it boots installs `web/`'s
dependencies first when `web/node_modules` is absent, so the suite runs on a fresh checkout.

## Who may change what

Everything the plugin ships is seeded once and is the app's from then on, so a spec author may
change the harness when the app needs it. Journey specs (`web/tests/journeys/`) and fixtures
(`web/tests/fixtures/`) belong to the spec author; the plugin writes nothing there.

## The workflow is the one sanctioned `.github/` file

A plugin that provides `test-harness` (or `deploy-target`) may write `.github/workflows/*.yml` in
`managed` mode (the platform's manifest parser admits a workflow in no other). The conformance suite lints it at ingest under `DefaultWorkflowPolicy`: a top-level
`permissions` block with no write, no privileged trigger, every `uses:` pinned to a full SHA, only
`secrets.GITHUB_TOKEN`, no step that prints or uploads the environment. `tests/compose` runs that
lint over `journeys.yml` and proves each unsafe edit of it fails.

## Contracts it leaves to other plugins

- The auth plugin's sign-in screen is the component-kit@2 `SignInPage`, found by role and label, not
  test ids: a field labelled "Email...", a field labelled "Password" and a button named "Sign in". It
  may set `SIGN_IN_SCREEN=1` for the run so the setup is strict about it (a front end that
  renders `SignInPage` outside the kit's own files, or names `sign-in-email`, makes it strict already).
  A hosted sign-in (the auth-hosted plugin: `/sign-in` redirects to Cognito managed login, branded from the
  app's look, on the app's Cognito prefix domain, another host) is recognised by the page landing on a host other than the app's with a visible
  `input[name=username]` (an in-app email field always wins, whatever the host). The setup fills the
  visible `input[name=username]` and `input[name=password]`, clicks `button[type=submit]` (managed login v2) or `input[name=signInSubmitButton]` (the classic UI, still
  supported), and
  waits for a page on the app's host that is not `/api/auth/*` and not the sign-in route (so a callback that
  answers 200 and redirects client-side is waited out). It then requires a NEW cookie for the app's host in the
  saved state (one not present just before the submit: the login route's transient state cookies and
  cookies on Cognito's own host do not count). Cognito's visible error message fails the setup
  at once. For a hosted sign-in the new cookie must also look like a session: by default a `__Host-` cookie
  that is not auth-hosted's transient `auth_state` / `auth_verifier` / `auth_next`, so a locale or consent
  cookie set by the landing page cannot pass for one. `SESSION_COOKIE_PATTERN` (a regular expression
  on the cookie name) overrides that for an app whose session cookie is named otherwise. The demo and verifier accounts are seeded with permanent passwords
  (`deploy-byoa-aws/templates/scripts/seed-platform-accounts.sh`), so there is no change-password step.
  Only an app with no sign-in runs signed out: no demo password, no `services.auth` in `albitor.yaml`, no
  flag, no screen in the source. With a password in hand, a missing sign-in is always a failure; with none,
  it is a failure on a deployed run (`ALBITOR_JOURNEY_BASE_URL` / `PLAYWRIGHT_API_ORIGIN`) when any of the
  other signals says the app has one, and a signed-out run locally.
  Signed in also means the page must leave the sign-in route: the setup records the URL the sign-in
  page loaded at and waits for its pathname (pathname plus hash under hash routing) to change, so a
  same-route challenge page, such as a new-password step, fails the setup rather than passing as a
  session. Redirect somewhere else on success (the app's landing page, `/`), even if it is a
  separate full-page load.
- The api-runtime plugin's local issuer lives at `/api/_local/auth` (`api-go` provides it).
- The web-framework plugin has an `npm run local` that serves the build on `PORT` with `/api`
  forwarded to `APP_API_ORIGIN` and `/healthz` answering (`web-svelte` does).

## Run it

From a composed tree, see the `test-playwright` skill. To check this plugin alone,
`scripts/compose-check.sh --build --journeys <albitor checkout>` at the repository root composes the
default shell, runs the harness's unit tests and runs the journeys in Chromium.
