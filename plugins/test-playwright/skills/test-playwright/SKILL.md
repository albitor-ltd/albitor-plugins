---
name: test-playwright
description: How to write and run journey specs on the test-playwright harness - where specs go, the helpers to import, identity, fixtures, the accessibility audit and the local run. Use when a build writes or changes anything under web/tests, authors a journey spec, or runs the journeys.
---

# The test-playwright harness

Journeys are Playwright specs under `web/tests`. The harness is its own npm package
(`web/tests/package.json`, with its own lockfile), so it never touches the app's `web/package.json`.

## Who may change what

| Path | Whose | |
| --- | --- | --- |
| `web/tests/journeys/<journey>.spec.ts` | Spec author | One spec per journey; first line `// @journey <id>` |
| `web/tests/fixtures/**` | Spec author | Records the specs need, created through the app's own API, and short real-speech media files |
| `web/tests/helpers/**`, `auth.setup.ts`, `playwright.config.ts`, `package*.json`, `smoke.spec.ts`, `a11y.spec.ts`, `roles.spec.ts`, `unit/**`, `.github/workflows/journeys.yml` | The plugin (seeded once) | Yours to change when the harness needs it; keep the audits and the sign-in checks |

## Writing a journey

```ts
// @journey browse-claims
import { journeyStep } from "../helpers/journey";
import { expect, test } from "../helpers/seed";

test("browse the claims", async ({ page, fixtureScope }) => {
  const claim = await fixtureScope.create<{ id: string }>("/api/claims", {
    title: fixtureScope.uniqueName("Annual review"),
  });
  await journeyStep(page, "open the claims queue", async () => {
    await page.goto("/claims");
    await expect(page.getByRole("list", { name: "Claims" })).toContainText(claim.id);
  }, { a11y: true });
});
```

- **Import `test` and `expect` from `helpers/journey` or `helpers/seed`**, never from
  `@playwright/test`. Every page in that context is watched from before its first navigation: a
  script the Content-Security-Policy blocks, an uncaught exception, a `<title>` that is not a short
  name (judged once the navigation has settled, so a sign-in hand-off is not read as a missing title), or developer source text on the screen (a visible line starting `//` or `/*`, or containing
  `<!--`, outside `<pre>`, `<code>`, a textarea, an input or an editable region) fails the step; user content that legitimately shows code in a plain
  element takes `data-allow-source-text` on its container to be skipped. Only a sign-in or signed-out spec imports `@playwright/test`, to control its own
  identity.
- **One `journeyStep` per screen**, in the order a person reaches them, named for what the person is
  doing. Assert what the person must see. Pass `{ a11y: true }` to audit the screen for WCAG 2.2 A
  and AA (see the `wcag-22-aa` skill).
- **Find elements by role and accessible name, or by label or visible text** (`getByRole`,
  `getByLabel`, `getByText`), the auth screens' included. Never by test id (`getByTestId`,
  `data-testid`), CSS class, layout or position: the platform's spec lint rejects a test id.
- **Reach each screen the way a person does.** A test may start on its own first screen by URL,
  including a record page after a fixture create. After that, reach each screen by clicking a
  visible link or button on the previous one. `page.goto` is otherwise only for a sign-in or return
  step, an emailed-link step, and a refusal check of a route the actor must not reach.
- **Do setup as the signed-in person the journey is about, or in a declared fixture helper.** A
  record a declared fixture creates is fine even when another user sees it. Never make an ad-hoc
  API call as another principal whose side effect (a lookup entry, a role, a record another user
  sees) a later step depends on: that is a journey step, done through the screens.
- **A spec asserts exactly one outcome. No either-branch assertions.** Never branch on what an
  external supplier or any other uncontrolled answer returns (`if (found) {...} else {...}`, a
  try/catch that passes either way, a locator waiting for one of two results): the test is green
  whichever happens and proves nothing. Fix the answer in the fixtures and assert the one outcome it
  must give. Specs call no supplier directly; the platform walks each supplier path once against
  the real supplier when the build ends. A supplier-backed journey takes its sample input from
  `supplierTestInputWithKind(serviceId, fallback)` (`helpers/supplier-input`; plain
  `supplierTestInput` is the same without the kind, for a value no step asserts a supplier answer on): on a deployed-preview walk
  the platform sets `ALBITOR_JOURNEY_SUPPLIER_INPUTS` (JSON, `{"<service_id>": {"input": "...",
  "source": "https://..."}}`, keyed by the plan's supplier service id) to the supplier's documented
  test input, and the helper returns it; where it is absent (the local run, or a supplier with no
  documented test input) the helper returns the `fallback`, the journey's fixture/reference data.
  Never invent an input for a live lookup: a made-up value gets "no record" from a real supplier
  and the real response path is never exercised.
  Each entry also has `kind`, `documented` (the supplier's docs name the input) or `guessed`;
  `supplierTestInputWithKind(serviceId, fallback)` returns `{input, kind}` (absent kind is
  `guessed`; the journey's own fallback is `documented`). A guessed input the live supplier answers
  with no record or an error says nothing about the app: right after that step call
  `skipIfGuessedInputUnanswered(test.skip, serviceId, input, {status, code})`,
  with `status` and `code` read from the same response (its HTTP status and the JSON body's `code`;
  capture it with `page.waitForResponse`), which skips the test with a reason naming the supplier
  and the code, so the walk records the journey as unverified (never a pass, never an app failure).
  The reason opens with the code: `guessed supplier input unanswered: supplier_no_record:
  <serviceId> found no record, so this path is unverified` or `guessed supplier input unanswered:
  supplier_unavailable: <serviceId> was unavailable, so this path is unverified`. Every step seeded by a supplier input goes
  through this pair: never take the value from plain `supplierTestInput` and hard-assert a 200 or a
  result on the answer, which fails the walk when a guessed input gets no record. `verified` (a
  value confirmed live) is held like `documented`. It skips ONLY on a supplier-side `code`: the
  app's own `supplier_no_record` (api-go: 404) or `supplier_unavailable` (api-go: the supplier
  timed out, refused or answered 5xx). Anything else fails the walk and becomes a finding: a plain
  500 (a decode failure, a bug in the app), a rejected credential (401/403), a bare 404 on the
  app's own route. The screen's own `noRecord`/`error` flags are ignored. A
  documented input that fails is a real failure: do not skip it. This is not an either-branch
  pass: a skip is never green, and it applies only to a guessed input, never to a controlled one.
- **Seed through the app's API with `fixtureScope`**, which deletes exactly what the test created
  and fails the test if something is left behind. Never write to a database, never put records in
  the app's code, and never add a test-only route to the app (see "Seeding a deployed preview").
- **A walk's data never reaches real users.** On a deployed app a journey test sends
  `X-Fixture-Scope: <the test's walkScope>` on the same-origin fetch and XHR calls of the walk's
  `context`, and on the `request` fixture (`fixtureScope` uses it). The app's data store tags what
  such a call writes, hides it from everyone but the walk and lets it expire in 24 hours, so a record
  the app can only retire (a room) leaves nothing behind. It is NOT sent on `page.request`, event
  streams, the hop after a redirect, page loads, downloads, images, or a context the spec creates
  itself: a call without it does not see the walk's records or edits. So read back an edit through
  the page or the `request` fixture, and create records through `fixtureScope` or `request`. Keep
  using `fixtureScope`'s cleanup too: it removes what it can at once.
- **Seed bulk data with `fixtureScope.createMany(collection, items, { concurrency })` or in small
  bounded batches, never an unbounded `Promise.all` over `create`.** A hosted app's API stage takes
  50 requests a second (burst 100) and the app's own traffic shares that budget; compute is shared
  per cell, and a burst still costs one invocation each. Over the stage limit the API answers 429
  (a platform throttle can answer 503), and the walk fails mid-seed. `createMany` keeps 4 in flight by default, and `create` retries a 429
  or 503 a few times with jittered backoff (honouring `Retry-After` up to the 5 s cap) before it
  throws. Seed the
  smallest set that proves the behaviour; that the app copes with a large list is the app's job
  (`limits.md`), not a reason to write thousands of fixtures. Fix a 503 here, in the spec, never by
  batching or throttling writes inside the app. On a deployed walk the journey `context` also holds the
  page's own API reads to 4 in flight and retries a 429 or 503 read with jittered backoff
  (`helpers/throttle.ts`), so a transient throttle does not fail a step. This stacks with the app
  client's own retry (bounded: at most 3 attempts each, so a read is tried at most 4 times by the
  harness, each of those up to 3 by the client). It must not hide a defect, so each screen's cost is
  reported (ledger line, `throttle-retries` annotation): a read still throttled after the retries
  fails the step, and a screen needing more than one retry or firing more than 8 reads gets a
  `request-budget` annotation. An `<img>`, `<video>` or `<audio>` request answered by `/api/` is
  counted as a read too (observed by a listener, never intercepted) and any such request raises the
  annotation: the file URLs belong in the screen's data, not behind an `/api/` route (the Memory
  fake's `/api/local-objects/` is not counted). Treat that as the app's to fix: load the page's data through one
  aggregating endpoint (web-app-architecture `screen-data` pattern), not the spec's. Do not sign up or
  seed an account per journey: the demo session is the suite's one account and `fixtureScope`
  cleans what a test makes. The worker count is the walk's (`--workers=1`); if
  you run the suite yourself against a deployed app, keep `--workers` at 1 or 2.

## The walk environment: write the spec for it

Specs are pinned before the first walk, so write them for where they will run, a deployed preview
walked as the demo identity. Five facts, each the cause of a spec revised or a build blocked:

- **Every read of server-synced data after a navigation or reload goes through `expect.poll` (or
  `expectChangeFromBaseline`). Never assert on such data straight after `goto`.** A page that
  syncs shows the empty local store first and the pulled data later, so a straight assertion
  passes or fails on timing. Wait until the app's own saved/synced indicator shows the data is
  saved and the page shows content the pull brings, then take the baseline.

  ```ts
  await page.getByRole("link", { name: "Claims" }).click();
  await expect.poll(async () => page.getByRole("row").count(), { timeout: 10_000 })
    .toBeGreaterThan(0);                       // the pull has landed
  const baseline = await page.getByRole("row").count();   // only now read the baseline
  ```
- **The demo account is shared and persistent**, across every spec and every walk of the preview.
  Its lists already hold other records. Never assert an absolute count, "the list is empty" or "the
  only item": read a baseline first and assert the change from it, and find the test's own record by
  its `fixtureScope.uniqueName` (a short display name such as "Annual review Amber Court 4821"; use
  `uniqueKey` for a never-drawn value that must be unique, and never put a UUID in a name the app
  shows). `expectChangeFromBaseline(read, act, delta)` in
  `helpers/baseline.ts` does the read, the action and the wait. It accepts a change of at least
  `delta` (other records can arrive on a shared account); pass `{ exact: true }` only when nothing
  else can write. Take the baseline after the sync pull, as above.
- **A test has 30 s in all** (`timeout: 30_000` in `playwright.config.ts`: the whole test, every
  `journeyStep` together, not each step; one `expect` waits at most 5 s). The whole spec file has 4
  minutes in a walk. Keep a test to a few steps, seed outside it (`fixtureScope`, or the
  once-per-preview seed below), and never plan on a step that takes tens of seconds.
- **Wait on a ready signal, never a sleep or a bigger timeout.** `await expect(locator).toBeVisible()`
  or `toHaveText`, `page.waitForResponse`, the app's saved/synced indicator, a row with the record's unique name. No
  `waitForTimeout`, no `setTimeout`, no raised `timeout` to cover a slow settle. A journey test that needs a
  timeout longer than the default is waiting on the wrong thing. (The once-per-preview seed setup
  project below is not a journey test and has its own long timeout.)
- **The hosted site's Content-Security-Policy admits images from `'self'` and `data:` only**
  (`connect-src 'self'` too). A `blob:` image or fetch is blocked, so a journey cannot rely on an
  object-URL preview; the app shows an uploaded image from its own served URL or a `data:` URL, and
  the spec asserts that.

When a spec fails for one of these reasons, fix the spec's waiting or its baseline; do not change
what the product does. If it needs a person's decision, the ask describes the product's behaviour
(what the person sees or can do), never an assertion in the test.

## Exercising requirements

When the task lists requirements, each needs a test that performs the behaviour and asserts the
outcome that follows. A test that an element is visible, present or enabled does not count.

- Bulk actions: select several rows, apply the action, assert the rows changed or went.
- Offline: `context.setOffline(true)`, act and reload, assert the app still works and the data
  persists.
- Mobile drawer: set a phone viewport, open the drawer, assert its contents and that it closes.
- Performance: time the operation and assert it is within the stated budget.
- Sort and filter: choose one and assert the resulting order or rows.

If a requirement cannot be exercised here (it needs a real network, a third-party service or
hardware), do not write a visibility check and call it covered. Record it as `unverified` with a
reason in the `<albitor-spec-coverage>` block. The block is JSON
(`{"requirements":[{"requirement":"<id>","status":"exercised"|"unverified",...}]}`) and ends the
final answer; every requirement id shown needs a row, and a row left out is recorded unverified, as
is a `spec` path the journey does not hold. For every requirement claimed as exercised, cite the
spec path, the test title, the action and the outcome.

- **A record a spec creates through the screens is named and removed like a seeded one.** When the
  journey is the person filling in a form (not an API call), name the record with
  `fixtureScope.uniqueName("...")` so no two walks make the same row, and remove it in the spec's
  last step, through the app's own delete control or its API with the demo session. Walks repeat on
  one preview (retries, rewalks, the final pass), so a fixed name left behind piles up as identical
  rows in the list screens and in the user guide's screenshots.

## Seeding a deployed preview

A walk of a deployed preview seeds through the app's **real API**, as the demo identity, and nothing
else. Three rules:

- **Never a test-only route.** Do not add a `/test/seed`, `/api/test-fixtures` or any endpoint that
  exists to make test data, gated by an env flag or not. It ships to the deployed app, where anyone
  holding the demo account can write records that skip the real pipeline. A seed path that is
  local-only (`ALBITOR_LOCAL=1`) answers 404 on a preview and every walk fails at its first step. If
  a screen needs data, the spec makes it the way a person does: through the routes the product
  serves.
- **Seed once per preview, not once per walk.** A record that goes through a slow pipeline or a
  supplier (an upload that is processed, a document that is read) is made in a setup step and reused.
  Add a `seed.setup.ts` and a `seed` project in `playwright.config.ts` (`testMatch: /seed\.setup\.ts/`, `dependencies: ["setup"]`, `use: { storageState: DEMO_STORAGE_STATE }`, a long `timeout`), and add `"seed"` to `chromium`'s `dependencies`, and make the
  record with `seedOncePerPreview` from `helpers/preview-seed.ts`. It is keyed by the preview's
  base URL, so a new preview seeds afresh and every later walk of the same preview reads the saved
  ids (`readPreviewSeed`). Set `PREVIEW_SEED_VERSION` (a deploy id or commit) when a preview URL is
  redeployed in place, so the old seed is not reused. Two setup runs at once on one preview both
  seed; run one walk per preview at a time. Pass `stillValid` to re-check a saved record against the live app.
  Seeding through a real pipeline can take minutes: poll the app's own status route in the setup
  step with its own long timeout, and give the seed setup project one.
- **Specs that only read use the seeded record; specs that write use `fixtureScope`.** The seeded
  record is shared, so a spec never edits or deletes it.

```ts
// seed.setup.ts
import { test as setup } from "@playwright/test";
import { seedOncePerPreview } from "./helpers/preview-seed";

setup("seed the preview", async ({ request, baseURL }) => {
	setup.setTimeout(300_000);
	await seedOncePerPreview(baseURL!, "sample", async () => {
		// Drive the app's own API, with the demo session `request` already carries.
		const created = await request.post("/api/items", { data: { name: "sample" } });
		// ...wait for the app's own "ready" state, then return the ids the specs need.
		return { id: (await created.json()).id as string };
	});
});
```

### Media fixtures: short, real speech

A journey that uploads audio or video needs a fixture a speech service can read. A generated tone,
silence or a file of zeros makes the supplier answer with an empty transcript, and the app then
fails with no error to explain it.

- Keep it short: **a few seconds** (3 to 8) of a person, or a speech synthesiser, saying a plain
  sentence in the language the journey uses. Short keeps the repository small, the upload fast and
  the supplier bill low.
- Produce it, do not download it (no licence to check). Speak or synthesise one sentence, then
  trim and convert to a small mono file, for example:
  `espeak-ng -v en-gb -w raw.wav "The quarterly report is ready for review."` (or `say -o raw.aiff
  "..."` on macOS), then `ffmpeg -i raw.wav -ac 1 -ar 16000 -t 8 web/tests/fixtures/media/sample.wav`
  (use `-c:a aac sample.m4a` or `-c:v libx264` with a still image for another format). Play it back
  before committing it.
- Commit it under `web/tests/fixtures/media/` and assert on words the sentence contains. Do not
  assert exact transcription of proper nouns or rare words: a speech service may spell them
  differently.

## Identity

- One sign-in for the whole suite: `auth.setup.ts` signs in once as the demo account and saves the
  session every spec inherits. Do not sign in again, and do not sign up.
- To be a role (a group of `services.auth.groups`), use the auth plugin's `auth@2` provider, never a
  hand-made user: `import { auth } from "./auth/provider"`, then `auth.roles()`,
  `await auth.seed(role, { request })` and `await auth.signInAs(role, { context, request, baseURL })`.
  Each role's account holds that group and no other. Locally it is an `api-go` local-issuer identity
  (`role-<group>`); deployed it is the deploy's seeded `<group>@albitor-role.invalid` signed in through
  the plugin's own sign-in. Use a signed-out context for it (`test.use({ storageState:
  EMPTY_STORAGE_STATE })`; a `browser.newContext()` inherits the project's signed-in state, so pass
  `storageState: EMPTY_STORAGE_STATE` there too), not the journey fixture's `alice`. A hosted
  sign-in that finds a session cookie already held counts a changed value as the new session, but a
  signed-out context is still the rule. `roles.spec.ts` already proves every
  declared role signs in and holds only its own group.
- In a local run the journey fixture signs the browser in as the fixed `alice` identity from the local
  issuer, and `appAuthHeaders` carries the same bearer on direct `request` calls.
  The bearer goes only on the app's own fetch and XHR calls to its own origin, never to another host;
  The browser follows a redirect itself and that hop carries no bearer, so an app call that redirects
  (to another host or to another API path) arrives anonymous and fails closed. A streaming call
  (`Accept: text/event-stream`) is not intercepted, because intercepting buffers it, and so goes
  without the bearer: give it its own `Authorization` header (`appAuthHeaders`), which is always left alone.
- The demo password is typed through the page, not Playwright's `fill()`, and the field is emptied if
  the sign-in fails or times out (each step has its own short timeout), so no failure snapshot, report or trace holds it. Do not log it or fill it from a spec.
- Only the one sign-up spec signs up, with the platform's mailbox helper (`helpers/mailbox.ts`:
  `walkMailboxAvailable`, `walkAccount`, `awaitVerification`). It starts signed out
  (`test.use({ storageState: EMPTY_STORAGE_STATE })`), signs up with `walkAccount()`'s address and
  password exactly, and never deletes the account. After `awaitVerification()`: a `code` is typed
  into the confirm screen, `open` is visited with `page.goto`, and `followed` or `confirmed` means
  there is nothing to type, so go straight to sign in.
- **On a hosted sign-in page, sign up and in with `helpers/hosted-account.ts`, never click-then-fill.**
  The provider changes its address before it swaps the sign-in form for the sign-up form, and the
  app's `/sign-in` redirects only after it has loaded, so a fill lands in the old form and
  `isVisible()` straight after `goto` is false. `signUpOnHostedPage` waits for the sign-up form and
  returns at the code screen; `confirmOnHostedPage` types a `code` or opens `open`, and types
  nothing for `confirmed` or `followed`; `signInOnHostedPage` fills the form only if one appears.

  ```ts
  const account = walkAccount();
  await page.goto("/sign-in");
  await signUpOnHostedPage(page, account);
  await confirmOnHostedPage(page, await awaitVerification());
  await page.goto("/sign-in");
  await signInOnHostedPage(page, account, baseURL);
  await expect(page.getByRole("heading", { level: 1, name: "Home" })).toBeVisible();
  ```
- **A wrong password is refused: use `expectWrongPasswordRefused` from the same file.** Do not write
  selectors for the provider's page: its error has no alert role. From a signed-out context, it
  works on the hosted page and on the app's own form, asserts the refusal and that nobody is signed
  in, and returns what the page says. One try per address: the provider locks an account after several.
  A hosted page exists only on a deployed app, so there skip it on a local run
  (`environmentOnlySkip`). `knownAddress` is that of an account the app already has.

  ```ts
  await page.goto("/sign-in");
  const known = await expectWrongPasswordRefused(page, knownAddress, baseURL);
  await page.goto("/sign-in");
  const unknown = await expectWrongPasswordRefused(page, "nobody@example.invalid", baseURL);
  expect(unknown).toBe(known);
  ```
- `auth.setup.ts` signs in by role and label (the kit's `SignInPage`): a field labelled "Email...", a field
  labelled "Password" and a button named "Sign in". A hosted sign-in (redirect to another host, Cognito managed login, branded from the app's look; the classic UI works too) is signed in there instead. An app
  with no sign-in (no password, no `services.auth`) runs signed out; one with a way in but no recognisable
  screen fails the setup. Specs that need a
  session call `requireSession(test, why)` (`helpers/storage-state.ts`) in a `beforeEach`: it skips,
  except in a browse app (`services.auth.posture: public`), where an account or role journey with no
  session fails. A public journey guards on nothing and opts out with
  `test.use({ storageState: EMPTY_STORAGE_STATE })`. Never guard an account spec in a browse app on
  `hasDemoSession()`: the skip reads green and the journey never ran (ADR-0112 section 5).

## Environment-only skips

A skip caused purely by where the test runs (no local user pool, no demo password, no local issuer,
no identity provider on a local boot) goes through `environmentOnlySkip(test, condition, reason)`
(`helpers/environment-skip.ts`). It pushes the `environment-only-skip` annotation beside the skip.
The platform's local verify then reads the journey as "could not run here", raises no finding and
does not retry, and credits it when the deployed preview walk passes it. **Only for skips caused by
the environment, never for a failing or missing feature, a screen that does not render or an API
that does not answer:** an unmarked `test.skip` is the spec's or the app's to mend, and the marker
would hide a real defect behind a green preview walk.

## Cross-account specs ("refuses another account's ...")

A spec proving one account cannot read or change another's records needs a second person. Use
`secondIdentityHeaders(request)` from `helpers/local-auth.ts`, never a spec written on the local
issuer alone: that skips on every deployed run and the journey is handed over unverified.

- **Local:** bob's bearer from the local issuer (`appAuthHeaders` is alice's).
- **Deployed:** the platform's seeded verifier-b, which holds the lowest declared role that does
  not manage people (never the admin group; no group when the app declares no lower role). Its
  sign-in saves a browser session; the helper reads the ID token out of that session cookie and
  sends it as `Authorization: Bearer`, which wins over the primary's cookie on the same `request`.
- **Neither:** the test skips with `no second signed-in identity: this run has neither the local
  issuer (bob) nor a verifier-b session`. A walk reads that as unverified, not as a pass.

```ts
// @journey keep-claims-private
import { secondIdentityHeaders } from "../helpers/local-auth";
import { expect, test } from "../helpers/seed";

test("refuses another account's claim", async ({ request, fixtureScope, appAuthHeaders }) => {
  const other = await secondIdentityHeaders(request); // skips when there is no second identity
  const claim = await fixtureScope.create<{ id: string }>("/api/claims", {
    title: fixtureScope.uniqueName("Annual review"),
  });
  // The creator still reads it; the second account is refused (404 or 403, whichever the API gives).
  expect((await request.get(`/api/claims/${claim.id}`, { headers: appAuthHeaders })).status()).toBe(200);
  expect((await request.get(`/api/claims/${claim.id}`, { headers: other })).status()).toBe(404);
});
```

Because verifier-b is not an admin, it is also the identity for "another role is refused"
assertions: a screen or endpoint only the admin role may use answers it 403 on a deployed walk.
Write refusal tests with `secondIdentityHeaders`, not with the primary (which is the admin); when
the app declares only the admin role, verifier-b holds no role and is refused the same way. Assert
the one status the API gives; do not accept either of two. For a browser check as the second
person, load `VERIFIER_B_STORAGE_STATE` into a second context (`hasVerifierBSession()` guards it).

## Running

```sh
cd web && npm install && cd tests && npm ci && npx playwright install chromium
cd web/tests && npm test                 # boots the API and the web build, runs the journeys
cd web/tests && npm run unit             # the helpers' own unit tests
npx playwright test --list -c web/tests/playwright.config.ts web/tests/journeys/x.spec.ts   # from the repository root
```

`npm test` boots the stack under the local run contract (`api/`: `ALBITOR_LOCAL=1
ALBITOR_LOCAL_AUTH=1 go run .`; `web/`: `npm run local`) unless it is pointed elsewhere:

| Variable | Effect |
| --- | --- |
| `ALBITOR_LOCAL_BASE_URL` | The app is already booted here; boot nothing |
| `ALBITOR_JOURNEY_BASE_URL` | Browse this deployed app; boot nothing |
| `PLAYWRIGHT_API_ORIGIN` | Serve this web build against that deployed API |
| `LOCAL_WEB_PORT`, `LOCAL_API_PORT` | Ports (default 3000 and 8080) |

A spec that fails because the screen does not exist yet fails for the right reason: a missing route
or element, never a broken spec.
