# Albitor plugins

The first-party plugin monorepo and marketplace catalogue for
[Albitor Ltd](https://github.com/albitor-ltd)'s
[Claude Code](https://code.claude.com/docs/en/plugins) plugins (albitor-ltd/albitor#3158,
ADR-0090 section 12).

## Install

```bash
claude plugin marketplace add albitor-ltd/albitor-plugins
claude plugin install gds@albitor-plugins
```

## Layout

```text
.claude-plugin/marketplace.json   generated catalogue - never hand-edit
plugins/<name>/                   one directory per first-party plugin
  .claude-plugin/plugin.json      the plugin manifest (name must equal <name>)
catalogue/metadata.json           catalogue-facing description, category, keywords, licence
catalogue/legacy-pins.json        old per-plugin repo and ref; history, used only by --mode legacy
scripts/build-catalogue.sh        generates marketplace.json from the tree
scripts/validate-plugins.sh       manifest validation (run by `just ci`)
scripts/check-runner-playwright.sh test-playwright's Playwright pin equals runner-image.json, the version the runner image bakes a browser for (run by `just ci`)
scripts/validate-preview-tokens.sh  every plugins/*/preview-tokens.json against the platform's contract
scripts/test-preview-tokens.sh    accept/refuse cases for that validator (tests/preview-tokens/)
scripts/validate-fonts.sh         the font self-hosting gate over every typeface plugin (ADR-0107 section 4; run by `just ci`)
scripts/test-fonts.sh             accept/refuse cases for that gate (tests/fonts/)
scripts/check-release-paths.sh    every file under `plugins/*/templates/` is a path the hosted release can hold (`[A-Za-z0-9._~@+=,/-]`, at most 512 characters (505 on the checked path), no empty, `.` or `..` segment; #4870; run by `just ci`, refusal tests in `scripts/test-check-release-paths.sh`)
scripts/subset-previews.sh        cuts the Look-step Latin preview subsets of the typeface plugins' fonts into an albitor checkout's `web/static/fonts/looks/` (ADR-0107 section 3; pinned fontTools in `font-previews.pin`; `just font-previews <albitor checkout>`)
scripts/check-font-previews.sh    the drift test: those checked-in previews reproduce byte for byte from the plugins, hashes and versions match, no preview keeps a Reserved Font Name (`just font-previews-check <albitor checkout>`; not in `just ci`, like compose-check)
scripts/test-font-previews.sh     proves that test fails on a tampered plugin file, a missing or stale preview and a kept RFN (`just font-previews-test`)
scripts/check-seeded-lint.sh      every composed starter tree passes the build floor's own lint gate (the runner's `lint.sh`), `go vet` and `npm run check`, so a seeded template cannot stall a fresh trunk (`just seeded-lint <albitor checkout>`; also run by `just compose`)
scripts/compose-check.sh          real parser and composer over schema-2 plugins, then the web build and, with --journeys, the Playwright journeys
tests/compose/                    the Go test that script runs, with stub plugins
```

| Plugin | What it does |
| --- | --- |
| `gds` | GOV.UK Design System and WCAG 2.2 AA accessibility |
| `shadcn` | shadcn/ui on Radix UI and Tailwind CSS |
| `mui` | Material Design (SMUI on SvelteKit, `@mui/material` on React) |
| `carbon` | IBM Carbon Design System for enterprise interfaces |
| `auth` | Cognito-backed sign-up and login |
| `docs` | Diataxis, C4 and arc42 documentation skills |
| `web-svelte` | The `web-framework@1` socket: SvelteKit static SPA, shell, slot host, and both client data layers (online-only TanStack Query, or offline-first `@albitor/sync` outbox and sync), the platform's `data_layer` token selecting one (schema-2 manifest; monorepo-only, not in the legacy catalogue) |
| `api-go` | The `api-runtime@1` plugin: Go server skeleton, middleware and route slots, paging, local issuer |
| `test-playwright` | The `test-harness@1` plugin: Playwright journey harness, sign-in setup, fixtures, axe WCAG 2.2 A/AA audit, a read-only CI workflow |
| `data-dynamodb` | The `data-store@1` plugin: `Store` over one DynamoDB table, in-memory fake, conformance suite, `services.tables` fragment |
| `object-s3` | The `object-store@1` plugin: private file storage on the app's S3 bucket (`services.objects`), a skill with examples for presigned direct upload and download, owner-scoped keys, size and type limits, deleting with the record, and retention; nothing is seeded |
| `kit-shadcn` | The `component-kit@1` and `component-kit@2` plugin for Svelte: shadcn-style shell pieces on Bits UI, one token set, contrast and axe audits that ship with the app |
| `kit-carbon` | The `component-kit@1` and `component-kit@2` plugin for Svelte in the IBM Carbon style: Carbon's UI shell and components, its white and Gray 100 themes, contrast and axe audits that ship with the app; not themeable by a visual-language plugin |
| `kit-gds` | The `component-kit@1` and `component-kit@2` plugin for Svelte in GOV.UK Design System style: GOV.UK Frontend v6 markup, a text-only header (no Crown or logotype), the GOV.UK design-system and accessibility skills, contrast and axe audits that ship with the app; not themeable |
| `deploy-byoa-aws` | The `deploy-target@1` plugin for a customer's own AWS account: Terraform rendered from `albitor.yaml` (site, API, tables, alarms, DNS) as Terraform modules seeded in the app, the CI and deploy workflows (OIDC), the stale state-lock guard |
| `deploy-hosted` | The `deploy-target@1` plugin for the hosted lane: no infrastructure in the repo, the platform compiles `albitor.yaml` and deploys; and the CI workflow (manifest check, API and web build and test); the thin Go client for the service gateway (`services.callable`, queues) and the app-sent email sender with its Notifications page are skill examples to copy in |
| `auth-cognito` | The `auth@1` plugin for the default profile: Cognito sign-up and sign-in, the API's identity seam, a session module and route guard, sign-up, sign-in and reset screens on any `component-kit@2` kit, `services.auth` |
| `auth-hosted` | The `auth@1` plugin for the hosted lane: sign-in through the app's Cognito hosted page (authorization code with PKCE), the API's identity seam and callback, a session module and route guard, sign-out, account deletion and sign-up domain refusal screens with no password field, `services.auth` |
| `auth-none` | The `auth@1` plugin for an app with no sign-in: a stub identity seam with one fixed owner, no screens |
| `look-business` | The `visual-language@1` look for enterprise and line-of-business apps: dense, navy neutrals, 2px corners, no elevation, tabular figures; ships `preview-tokens.json` |
| `look-startup` | The `visual-language@1` look for SaaS and developer tools: near-neutral surfaces, one teal accent, 10px corners, hairline plus soft layered shadow; ships `preview-tokens.json` |
| `look-consumer` | The `visual-language@1` look for mobile-first personal and lifestyle apps: warm white and berry, rounded type, 24px corners, 48px targets; ships `preview-tokens.json` |
| `font-clear` | The `typeface@1` plugin for the Clear font look (ADR-0107): Source Sans 3 for every role, the full unmodified upstream variable woff2 and its `OFL.txt` seeded into `web/static/fonts/` with a same-origin `fonts.css`; ships `preview-tokens.json` (label, character, size, order and the four `font_*` stacks) and is the worked example for the other looks |
| `font-high-legibility` | The `typeface@1` plugin for the High legibility font look (ADR-0107): Atkinson Hyperlegible Next, self-hosted as woff2 with its licence text seeded into `web/static/fonts/` with a same-origin `fonts.css`; ships `preview-tokens.json` (order 2, 47 KB) |
| `font-technical` | The `typeface@1` plugin for the Technical font look (ADR-0107): IBM Plex Sans and IBM Plex Mono, self-hosted as woff2 with its licence text seeded into `web/static/fonts/` with a same-origin `fonts.css`; ships `preview-tokens.json` (order 6, 230 KB) |
| `font-friendly` | The `typeface@1` plugin for the Friendly font look (ADR-0107): Nunito and Nunito Sans, self-hosted as woff2 with its licence text seeded into `web/static/fonts/` with a same-origin `fonts.css`; ships `preview-tokens.json` (order 3, 310 KB) |
| `font-futuristic` | The `typeface@1` plugin for the Futuristic font look (ADR-0107): Space Grotesk and Inter, self-hosted as woff2 with its licence text seeded into `web/static/fonts/` with a same-origin `fonts.css`; ships `preview-tokens.json` (order 7, 275 KB) |
| `font-geometric` | The `typeface@1` plugin for the Geometric font look (ADR-0107): Plus Jakarta Sans, self-hosted as woff2 with its licence text seeded into `web/static/fonts/` with a same-origin `fonts.css`; ships `preview-tokens.json` (order 4, 61 KB) |
| `font-editorial` | The `typeface@1` plugin for the Editorial font look (ADR-0107): Source Serif 4 and Source Sans 3, self-hosted as woff2 with its licence text seeded into `web/static/fonts/` with a same-origin `fonts.css`; ships `preview-tokens.json` (order 5, 327 KB) |
| `font-console` | The `typeface@1` plugin for the Console font look (ADR-0107): JetBrains Mono and Inter, self-hosted as woff2 with its licence text seeded into `web/static/fonts/` with a same-origin `fonts.css`; ships `preview-tokens.json` (order 8, 601 KB) |
| `web-app-architecture` | Architecture patterns for the `web_app` archetype, delivered to the planner and the app-foundation node only (`archetype: web_app`, `deliver_to`): an index with use when, avoid when and how to decide, and one file per pattern (file storage, slow supplier work, platform limits, seeding for deployed walks) |

`auth-cognito` and `auth-none` are the split of `auth`; `auth` stays as released (`auth/v0.7.0`). `auth-hosted` is a separate `auth@1` provider for the hosted lane (the pool comes from the hosted-app auth module and signs in on Cognito's hosted page); `auth-cognito` stays the plugin for an app's own account (BYOA), which signs in with a password through its own screens.

`client-online` and `client-offline` (the retired `client-data@1` socket) folded into `web-svelte`
0.2.0 (albitor-ltd/albitor ADR-0090 amendment of 2026-10-15); their `v0.1.0` tags stay for history.

The old `visual-*` packs are not migrated; they are retired (albitor-ltd/albitor#3176, #3530).
`mui` and `gds` are parked for the beta; `docs` stays a skill pack (ADR-0090 section 13).

## Tags and releasing a plugin

Each plugin is released independently with a tag `<name>/vX.Y.Z`, where `X.Y.Z` is the `version` in
`plugins/<name>/.claude-plugin/plugin.json` (for example `auth/v0.7.0`).

1. Change the plugin and bump `version` in its `plugin.json` in the same PR. The catalogue is not
   touched in this PR: `--check` treats a catalogued plugin whose version is ahead of its
   catalogued ref, with the new tag not yet cut, as a **pending release**. It keeps the committed
   entry (whose own tag and sha must still resolve), prints a note naming the pending tag and passes.
2. Merge to `main` once `just ci` passes, plus `just compose <albitor checkout>` for template, manifest or composer-contract changes.
   `just compose` also runs the platform floor's secrets scan (the albitor runner's `tree-gate`
   mode) over every composed skeleton, so a plugin whose seeded files fail the floor cannot be
   released. The scan takes no filename exemptions: fix the seeded file (for example, seed
   placeholders the scan accepts, or ship the file as an example the build writes).
   It also runs `scripts/check-seeded-lint.sh` (`just seeded-lint <albitor checkout>` alone): the
   albitor runner's own `lint.sh` (golangci-lint per Go module, `npm run lint` per package), then
   `go vet` and `npm run check`, over every composed tree. A seeded function only an example calls
   is `unused` on a fresh trunk: define it in the example.
3. Tag the merge commit: `git tag auth/v0.7.0 && git push origin auth/v0.7.0`.
4. In a follow-up PR, regenerate the catalogue (`scripts/build-catalogue.sh`, after `git fetch --tags`) so it
   pins the new tag and its commit. Generation never pins a tag that does not exist, so it fails
   until step 3 is done.

## The catalogue

`.claude-plugin/marketplace.json` is generated by `scripts/build-catalogue.sh` and `just ci` fails on drift. Two modes:

- `monorepo` (default, and what is committed): one subdirectory source per plugin, pinned to its
  release tag and to the commit that tag resolves to:

  ```json
  { "source": "git-subdir", "url": "albitor-ltd/albitor-plugins",
    "path": "plugins/auth", "ref": "auth/v0.7.0", "sha": "<40-character commit>" }
  ```

  A `git-subdir` source takes `url`, `path`, `ref` and an optional full 40-character `sha`, and
  checks out only the subdirectory (Claude Code plugin marketplace reference). The generator reads
  `sha` from the local tag, so a tag that moves makes `--check` fail and a missing tag fails
  generation. A plugin not yet in the committed catalogue and with no tag is left out (with a note)
  until its first tag, so a new plugin's pull request can pass `--check`; one already catalogued
  whose catalogued tag is missing is an error, and so is one whose version is behind or equal to
  the catalogue with no tag. A pending release (see above) is accepted by `--check` only, and only
  when both versions are strict `X.Y.Z` and the plugin's is newer; anything else is an error. Albitor's pin audit joins entries on
  repository and subdirectory.
- `legacy`: `github` sources pointing at the old `albitor-plugin-<name>` repositories and tags
  (`catalogue/legacy-pins.json`). Kept only so the old shape
  can still be generated; nothing is committed in it.

### Switch-over

Done: every first-party plugin is tagged `<name>/vX.Y.Z` from this repository, and the committed
catalogue is in `monorepo` mode. Remaining, outside this repository: archive the old
`albitor-plugin-*` repositories with a pointer README once no tenant source points at them (keep
their tags ingestible until then).

## The `component-kit@2` contract

A kit that follows the `component-kit@2` contract (ADR-0095 section 6) exports three standard shell components from
`web/src/lib/kit/index.ts`, with the same names and props in every kit. A plugin that renders
screens (an auth plugin, a page template) imports them from `../lib/kit` and never branches on which
kit is installed. The contract names no Style; each kit draws the pieces in its own idiom.

```ts
import { AppShell, Footer, SignInPage } from '../lib/kit';
import type { FooterLink } from '../lib/kit';
```

| Export | Props | Landmarks and behaviour |
| --- | --- | --- |
| `AppShell` | `nav: NavGroup[]`, `path: string`, `title?: string` (the app's name), `mark?: string` (URL of the app's logo, drawn beside the name with an empty `alt`, not rendered when the file fails to load), `footer?: Snippet`, `account?: Snippet`, `children: Snippet` | Skip link first and pointed at the one `<main>`; one `<nav aria-label="Main">` holding every destination in one list; `aria-current="page"` on the current link and `"true"` inside its section; renders `footer` after `<main>`, outside it. `account` is the signed-in visitor's controls (Sign out, settings), rendered in the header (kit-gds: the service navigation's end slot, outside the list) and visible on a phone. Below 48rem (kit-carbon: below its 66rem side-nav breakpoint) the nav collapses behind one Menu button with `aria-expanded` and `aria-controls`; it never wraps into rows of tabs. web-svelte's root layout renders it. |
| `Footer` | `links?: FooterLink[]` (`{ href, label }`), `children?: Snippet` (free text) | One `<footer>` (the contentinfo landmark), never inside `<main>`; links in `<nav aria-label="Footer">`; labels and text rendered as text; renders nothing when given neither. Pass it through `AppShell`'s `footer`. |
| `SignInPage` | `title?: string`, `mark?: string` (the same URL, drawn above the heading with an empty `alt`), `error?: string`, `busy?: boolean`, `resetHref?: string`, `signUpHref?: string`, `email?: string` (the email field's initial value), `onsubmit(email, password)` | Presentation only: the auth plugin decides what signing in means. One `<h1>`; labelled email (`autocomplete="username"`) and password (`autocomplete="current-password"`) fields; a failure is one focused alert carrying the `error` sentence (which never says which field was wrong); the button is disabled while `busy`. |

```svelte
{#snippet footer()}<Footer links={[{ href: '/privacy', label: 'Privacy' }]}>Example Ltd</Footer>{/snippet}
<AppShell {nav} {path} {title} {footer}>
  <SignInPage {error} {busy} resetHref="/reset" onsubmit={(email, password) => signIn(email, password)} />
</AppShell>
```

Each kit ships `contract.test.ts` and `__fixtures__/ContractProbe.svelte` (seeded once): the exports exist, the
landmarks above hold, the sign-in page and the footer pass axe. A kit's other pieces (`Button`,
`Field`, `Table`, ...) stay kit-specific in props that match across kits where they can, but only
these three are the contract. **Upgrading an existing app.** The
tests import the kit's `index.ts`, which is the app's after the first compose, so the new tests fail
until the app adopts the exports: take the kit's new `Footer.svelte` and its changed `SignInPage.svelte` (kit-shadcn and
kit-carbon: `pages/SignInPage.svelte`, whose error-focus effect changed, so `signin.test.ts` fails
against the old one; kit-gds: a new file) from `templates/web/src/lib/kit/`. They are `example`
files, and what compose does with them on an upgrade is under review in albitor-ltd/albitor#3722, so
check your `web/src/lib/kit/` files after upgrading rather than relying on either behaviour. Also
add `Footer`, `FooterLink` and `SignInPage` to `index.ts`, and add the optional `footer` snippet to `AppShell.svelte`, rendered after `<main>`. **Declaration.** The platform registry accepts major 2 (albitor-ltd/albitor#3746), so each kit declares both
majors, `provides: ["component-kit@1", "component-kit@2"]`: a consumer's `requires` resolves against an exact major, and
web-svelte still requires `component-kit@1`. A consumer of the standard shell (`auth-cognito`) requires `component-kit@2`.

## Preview tokens

A design-system or visual-language pack may ship `preview-tokens.json` at its root: the small
token set the platform paints a browser preview with. The platform reads it strictly
(`governance.PreviewTokens` in albitor-ltd/albitor: unknown keys, an unread `version` or any value
outside the allow-list make it ignore the whole file), `just ci` runs `scripts/validate-preview-tokens.sh`
over every pack and fails on the same grounds. Required: `version` (1), `font_family`,
`heading_weight` (100-900, hundreds), `type_scale` (`small`, `body`, `heading`, `title`), `radius`,
`density` (`compact|comfortable|spacious`), `elevation` (`none|subtle|raised|layered`) and
`colours` (`text`, `text_secondary`, `border`, `surface`, `background`, `accent`, `on_accent`, hex).
Optional: `heading_font_family`, `border_width`, `min_target`, `focus_ring`, `heading_tracking`
(`0` or `-0.02em`), `tabular_figures`, `dark_target` (0 or 4.5-7) and the colours `control_border`,
`danger`, `success`, `warning`, `warning_alt`. An optional `roles` block names colours kept apart
from the action colour (all hex, all optional): `header` (`background` and `foreground`, which travel
together), `header_withdrawn` (the same, used only where the platform withdraws the buyer's brand
colour; a brand colour the buyer set paints the header instead, else `header`), `link`, `focus` and
`focus_ink` (text on a focus fill: with it the focus indicator is a `focus` fill with `focus_ink`
text and underline, without it a `focus` ring). Lengths are `0` or up to four decimals of `px`/`rem`;
the file is at most 4 KiB. A `typeface@1` plugin's file holds instead exactly `version`, `label` and `character` (plain words, up to 64 characters), integer `size_kb` (1-5000, the total woff2 size shipped) and `order` (0-99, the ADR-0107 list position), and the four role stacks `font_heading`, `font_body`, `font_data` and `font_label` (same family-list rules as `font_family`), and no look field; no other plugin may state them. Run `scripts/validate-preview-tokens.sh` before opening a pull request.

## Gate

There is no hosted CI (see #98), so `just ci` is the merge gate; run it before merging. Release
tags are not CI-certified on push, so run `just ci` on the commit before tagging. It does not run
`compose`, which needs a checkout of albitor-ltd/albitor and Node. Before merging a change to plugin
templates, manifests or the composer contract, also run `just compose <albitor checkout>` (`scripts/compose-check.sh --build`).

## CI

`just ci` runs: manifest validation (JSON parses, `name` equals the directory, semver
`version`, catalogue metadata present), preview-token validation (`scripts/validate-preview-tokens.sh`
and its refusal tests), the font self-hosting gate (`scripts/validate-fonts.sh` and its refusal tests: OFL-1.1 licence and canonical `OFL.txt`, a real woff2 with the recorded sha256, same-origin `@font-face` only, a recorded `rfn` that matches the quoted Reserved Font Name(s) in the copyright line, comma-separated when there are several), catalogue reproducibility (`--check`), the template release-path rule (`scripts/check-release-paths.sh`), shellcheck and JSON lint, and the
plugin verifies (api-go, data-dynamodb, auth, deploy-byoa-aws, deploy-hosted, object-s3).

Compose and certification run only via `just compose <albitor checkout>`: the real manifest parser
and composer from albitor-ltd/albitor over the schema-2 plugins, then `npm install`, check, test and
build of the composed `web/`. Add `--journeys` (`scripts/compose-check.sh --build --journeys
<albitor checkout>`) to run the `test-playwright` journeys in Chromium. It also runs
`tests/compose/kit_look_test.go`, the kit x look matrix (a themeable kit composes with every look,
one that is not is refused), and `tests/compose/certify_test.go`: the platform's certification
harness over every socket plugin and every certified profile (default, byoa-aws), with the deploy
target required to declare `renders`, the composed `albitor.yaml` checked against it, and
`terraform init -backend=false` plus `terraform validate` over each composed Terraform root, with no
cloud credential (albitor-ltd/albitor#3333). `tests/compose/policy_packs_test.go` composes the
default selection with each built-in policy pack mandated (Internal Tool clean; GDS refuses only a
visual-language provider; albitor-ltd/albitor#4156). Run it on the commit before tagging a release
(`<plugin>/v<semver>`).

## Third parties

Nothing here constrains anyone else. A plugin source may be a repository root, a subdirectory of a
repository, a git URL or an npm package, so third parties publish one repository per plugin or their
own monorepo. The platform runs the same conformance and certification harness at ingest that this
repository's gate.

## Air-gapped / offline use

Internet-connected installs use the command above. Air-gapped or regulated deployments are handled
per engagement: clone this repository, assemble a local marketplace (relative-path sources) or load
via `claude --plugin-dir plugins/<name>`, and sign as required.

## Licence

The catalogue (`marketplace.json`, scripts and docs) is MIT, see [`LICENCE`](LICENCE). Each plugin
carries its own licence in `plugins/<name>/LICENCE`; bundled standards content (for example
GOV.UK and WCAG material in `gds`) is redistributed under the Open Government Licence v3.0 and the
W3C Document Licence, see that plugin's `NOTICE`.
