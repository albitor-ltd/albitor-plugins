# Hosted deploy target plugin (`deploy-hosted`)

The `deploy-target@1` plugin for an app on the hosted lane (albitor-ltd/albitor#3173, ADR-0090
section 6), split from the hosted starter tree. A schema-2 plugin: `.claude-plugin/plugin.json`
declares what it provides and contributes, and the platform composer renders it into a new app.

## What it ships

| Repository path in the app | Mode | What |
| --- | --- | --- |
| `.github/workflows/ci.yml` | starting point (manifest mode `managed` until the platform admits example) | Advisory manifest check, then build and test of the API and the web app; read-only |

The gateway client is a skill example, not a seed: `skills/deploy-hosted/examples/api/internal/gateway/`
(below), copied in only by an app that calls platform services or uses queues.

It contributes the `github-actions` entry of the held `dependabot.yml`.

## Behaviour worth knowing

- **No infrastructure in the repo.** What the app needs is declared in `albitor.yaml`; the platform
  compiles it (`core/manifest` `Compile`) and deploys. Nothing is rendered per app.
- **No deploy identity, no secret.** `ci.yml` has `contents: read`, no `id-token`, and reads no
  secret or variable. Triggers are `pull_request`, `push` to main and `workflow_dispatch`.
- **The platform seeds the accounts.** The demo and verifier accounts are created in the preview's
  user pool by the platform's pinned pipeline on each preview deploy (Albitor's ADR-0071, 2026-10-03
  entry), under a cell role, from passwords only Albitor writes. Nothing in this plugin or the
  repository does, and a live deploy seeds none.
- **Exactly one deploy target.** This plugin and `deploy-byoa-aws` both provide `deploy-target@1`;
  a profile names one of them.
- **The manifest check is advisory.** The deploy validates `albitor.yaml` with the full validator.
- **Pins are exact.** Every action is a full commit SHA, the Node version is a literal; the Go
  version comes from `api/go.mod`.

## The service gateway client (`gateway` example)

albitor-ltd/albitor#4005, ADR-0099 section 3.1. An app declares `services.callable` in
`albitor.yaml` (`renders` lists it, so the composer accepts the block) and calls AWS AI services
through the gateway, keyless and credit-metered, with the `gateway` example, copied to `api/internal/gateway`:

- `POST <ALBITOR_SERVICES_URL>/v1/<service>/<Operation>`, the AWS API's JSON body, SigV4 for service
  `lambda` with the function role's credentials from the environment. Standard library only, so it
  adds nothing to `api/go.mod`; it does not pull in `aws-sdk-go-v2` (the issue's "reuse its types"
  becomes: the app writes structs to AWS's documented field names).
- Typed errors: `402 credits_exhausted` and `cap_reached`, any `403`, and `429` match
  `errors.Is` against `ErrCreditsExhausted`, `ErrCapReached`, `ErrForbidden` and `ErrRateLimited`;
  `Unavailable(err)` groups the 402s and 403s as "feature unavailable". AWS's message never arrives.
- Only a `429` is retried (it is refused before the call runs), with full-jitter capped
  exponential backoff never sooner than `Retry-After`; a `Retry-After` over the 5 second cap is not waited for and the 429 returns at once. An idempotency key must match `^[A-Za-z0-9_-]{8,64}$`.
- `CreateUploadSlot` and `Upload` for the gateway's presigned POST slots; the slot is never logged
  or put in an error.
- `transcript.go`, `chunk.go`, `pdfpages.go`: Transcribe full text and sentence grouping, Translate
  chunking by UTF-8 bytes, and a PDF page count to measure before a Textract submit.
- No redirect is followed and the gateway URL must be https (loopback http for tests).
- `client_local.go`: under `ALBITOR_LOCAL=1`, `Open` returns a local client (refused on a deployed
  function) and each feature registers a stand-in per operation (`Client.StandIn`); upload slots
  are built in. A gateway-backed route therefore works in a local run, and an operation with no
  stand-in answers `501 no_local_stand_in`. A route that answers 503 "not configured" locally
  fails the platform's local verify (`local-run/routes-configured`, albitor-ltd/albitor#5486).

The `gateway-services` skill carries the build guidance: declare `services.callable`, put
gateway-backed features behind sign-in or per-end-user rate limits by default (ADR-0099 section 12,
Denial of wallet), and treat `402` as "feature unavailable".

## App-sent email (`email` example, `app-email` skill)

albitor-ltd/albitor#5030, part of #4977, ADR-0108. An app that declares `services.callable: - service:
email, templates: [ids]` sends the mail the owner confirmed in the Emails step through the gateway,
with the `email` example copied to `api/internal/email`:

- `Send(ctx, template, to, vars, ForEvent(...))` names a declared template and supplies exactly its
  values, typed (`Text`, `Number`, `Links.To`) and length-limited as the gateway holds them. There is no
  subject, body, sender or link-host field. A `suppressed` answer (opt-out, no consent, unconfirmed
  template, non-member) is a `Result`, not an error; refusals are classified (`Classify`) to skip or
  fault, and nothing is retried.
- A link is built from the app's own address setting, `STACK_APP_ORIGIN` (`NewLinks(os.Getenv)`,
  then `links.To("/path")`), never from a request header. Unset on a deployed function, the send
  fails before the call; under `ALBITOR_LOCAL=1` a reserved origin stands in, and the typed local
  stand-in refuses a link on any other host.
- `Preferences` and `SetPreferences` wrap `GetEmailPreferences` and `SetEmailPreferences`; an opt-in
  is sent as the person's own act (`ConsentSource: user_action`).
- `app/notifications.go` is the Notifications page's API over those, for the signed-in person's
  verified address only. The web side (`examples/web`) is `/settings/notifications` (a switch and a
  reason per optional or consent email, optional on and consent off to start), the Settings page that
  links to it and `OptInPrompt`, the first-sign-in opt-in for consent mail. The platform's build and
  handover check fails an app that declares optional or consent templates without that route
  reachable from Settings.

## Verification

`scripts/verify-deploy-hosted.sh` (the `deploy-hosted` recipe of `just ci`) lays api-go's tree out,
copies the `gateway` and `email` examples (and auth-hosted's identity package, which the
Notifications API reads) in as an app would, then builds, vets and tests them with `-race` and
fails if `go.mod` gains a dependency. The web example's tests (`client.test.ts`, `optin.test.ts`)
run with the app's own `npm test`; this gate does not typecheck or run the web examples (they have
no `package.json` here).

`tests/compose/deploy_hosted_test.go` (run by `scripts/compose-check.sh`) runs the real
deploy-target@1 conformance suite and workflow lint over the plugin, certifies it in a hosted
profile and composes it, pinning what is written and in which mode.

## Not in this plugin

The deploy caller (`.github/workflows/albitor-deploy.yml`), the deploy context
(`.albitor/deploy.env`) and `.albitor/locked.json` are written by the platform when the repository
is created, not by a plugin: the caller is a job-level `uses` of the platform's reusable pipeline
holding `id-token: write`, which the deploy-target workflow lint refuses.
