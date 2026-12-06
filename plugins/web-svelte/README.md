# web-svelte

The `web-framework@1` plugin for SvelteKit
([ADR-0090](https://github.com/albitor-ltd/albitor) section 2 and 5, albitor-ltd/albitor#3165). A
dedicated shell, composed into a new app's `web/` by the platform's composer.

## What it provides

- A SvelteKit static SPA build (`adapter-static`, fallback `index.html`, `ssr = false`).
- The slot host: a root layout that nests `web.providers`, runs `web.route-guard` before
  every navigation and hands the merged `web.nav` and the app's name to the kit's `AppShell`.
- Error, 404 and offline pages (seeded, app-owned) and a service worker that opens the built app
  offline.
- A small API client (`src/lib/shell/api.ts`): app-relative paths to `/api`, JSON, bearer token source,
  `ApiError` and `NetworkError`.
- The web side of the local run contract: `npm run local` builds and serves `build/` with `/api`
  forwarded and `/healthz`; `npm run dev` forwards `/api` too.
- The online data layer as the seeded entry point, and the offline-first layer as a worked example
  (below), with the `data-online` and `data-offline` skills.
- The `svelte-shell` skill: how to add a route, a page and a nav entry.

## The data layer: online seeded, offline as an example

The seeded data layer is online-only: TanStack Query over the app's own API (`src/lib/data/`).
`web/src/lib/data-layer/index.ts` exports its `DataProvider` and `DATA_LAYER`, and the shell's
`scope.d/data-layer.ts` (the `web.providers` fragment) re-exports that provider. Nothing is stored on
the device.

An app that must work offline copies the offline-first layer in from the `data-offline` skill's
worked example, `skills/data-offline/examples/web/src/lib/` (`sync/**` and `data-layer/offline.ts`),
to the same paths in the app, then points `data-layer/index.ts` at `./offline`. The seeded files never
import the example, so an online app carries none of it.

- **Online** (`src/lib/data/`, seeded): TanStack Query for Svelte
  (`@tanstack/svelte-query` 6.4.6) with one query client per page load; a shared retry policy
  (server errors, timeouts and an unreachable API retry twice with backoff; client
  errors never; the API client itself retries throttled reads (429, 503) with jitter and
  `Retry-After` and holds at most four requests in flight per tab, and a failure it retried is not
  retried again; an offline browser pauses rather than fails; mutations never retry); `apiQuery`
  through the shell's API client; `DataState.svelte` and `viewState` for loading, offline, error,
  empty and ready, with `errorMessage` never repeating a response body.
- **Offline-first** (the example, `lib/sync/`): a local store per signed-in person (IndexedDB, in
  memory without it), an outbox of creates, updates and deletes replayed when there is a network,
  device-chosen ids, one guarded run at a time (and a Web Lock across tabs), tombstones for
  deletions, failed changes after 5 backed-off tries visible to the person, sign-out that never
  discards unsynced work, automatic sync and a status line. `collections.ts` is the app's list of
  collections.

The offline layer needs a call to `setSyncUser(userId)` (`lib/sync/session.ts`) when a session
starts, changes or ends, before the bearer token source changes; and from the **API**, the routes in
`lib/sync/transport.ts` (create with a client id, partial update, delete with a tombstone, a
`?since=` pull returning `{items, deleted, cursor}`). No auth plugin makes that call, so the app
wires it where it reads the session (the data-offline skill says where). Its tests keep out an edit
made while its create is in flight being lost; a different person after a lapsed session seeing or
uploading the last person's data; deletions never reaching other devices; sign-out silently
discarding unsynced work; concurrent flushes bypassing the guard. The service worker that opens the
shell offline is seeded in every app.

`DataProvider` is the outermost provider: slot fragments merge in socket order and this plugin's
socket comes first. No other plugin fills `web.providers` today; a provider whose context the data
layer must read could not wrap it.

Known gaps of the offline layer, on purpose or yet: no caps on record, payload, outbox or
pull-page size, and an unpaginated pull; no `BroadcastChannel`; create and update use two storage
transactions; discarding during a push can write the entry back as failed; with no usable IndexedDB
data is in memory and lost on reload; a permanently failed change holds its collection's pull
cursor back; a server that hangs for ever pauses the queue without counting attempts.

## Conventions the composer renders

| Slot | Convention |
|---|---|
| routes | App-owned SvelteKit files under `web/src/routes/`. No slot, no shell file to edit |
| `web.nav` | A route adds a sibling `nav.ts` exporting `nav = { label, order, group }`; the seeded `nav.generated.ts` collects them with `import.meta.glob('/src/routes/**/nav.ts')` and merges plugin entries. A plugin entry has no target: its link is the label slug (`Sign in` is `/sign-in`) |
| panes, tabs, widgets (any feature-extended list) | No slot. A feature adds a small module with a fixed name (`pane.ts` exporting `pane`) in its own directory; the app's registry file collects them with `import.meta.glob` through the seeded `collectRegistry` (`src/lib/shell/registry.ts`). A feature never edits a shared list; where one is unavoidable it is one entry per line, append-only (svelte-shell skill) |
| `web.root-classes` | The seeded `src/app.html` is an `html` slot template: `<html class="{{albitor.slot.web.root-classes.html}}">` and `<body class="{{albitor.slot.web.root-classes.body}}">`. A kit or style contributes `{target: "html"\|"body", class}` entries; the composer sorts and dedupes them. No entries renders `class=""`. `app.html` is no longer app-owned: edit root classes through the slot, not the file. Migration: an app that edited `app.html` (favicon, meta, attributes) loses those edits on upgrade; move head content to `<svelte:head>` in a layout |
| `web.providers`, `web.route-guard` | A plugin ships a module in `web/src/lib/shell/scope.d/` exporting the identifier it declared; the seeded `providers.generated.ts` resolves it |

## Dependency pins

`contributes.dependencies.npm` and the seeded `web/package.json` are exact pins, at least 14 days
old. `@sveltejs/kit` 3.4.0 (2026-11-18) and `@sveltejs/adapter-static` 4.0.1 (2026-10-29) clear
their published advisories (kit 3.1.1 was the first that did). Transitives in the seeded lockfile
are not subject to the rule (current practice). `npm audit` reports nothing on the seeded lockfile
(2026-11-29: the `picomatch` advisory it carried through vite, vitest and svelte-check is fixed).

## The lockfile is the app's

The plugin seeds `web/package-lock.json` only as a starting point. The composer omits it whenever
the npm merge changes `web/package.json`, so the app owns the lockfile from then on. The shipped
build command is therefore `cd web && npm install && npm run build`, not `npm ci`: there is no
plugin-supplied lockfile for `npm ci` to be reproducible against. Commit the lockfile `npm install`
writes.

## What it needs from other plugins

- `component-kit@1`: a `web/src/lib/kit/AppShell.svelte` taking `nav: NavGroup[]`,
  `path: string`, `title: string` and `children: Snippet` (see the skill).
- `deploy-target@1`: only because this plugin contributes the npm entry for `repo.dependabot`.
- From the platform: the `app_name` token. A composer that does not own it refuses the composition
  (`unknown_token`), so this version needs an albitor composer with it (albitor-ltd/albitor#3428). The root layout passes `app_name` to `AppShell` as
  its `title`, so the header names the app, and `mark` as `/brand/mark.svg`: the platform
  writes `web/static/brand/` on every compose (the app's logo, favicon, touch icon and manifest) beside `look.json`
  (albitor-ltd/albitor#4945), `src/app.html` links them, and the kit hides the image when the file
  is missing. Nothing in the files or paths names the platform.

## Layout

```text
.claude-plugin/plugin.json   schema-2 manifest
templates/web/**             the files composed into the app, at their repository paths; the
                             three generated slot files (src/lib/shell/nav.generated.ts,
                             providers.generated.ts and src/app.html) are slot-template entries
                             in plugin.json
skills/svelte-shell/         the shell skill
skills/data-online/          the online data layer skill
skills/data-offline/         the offline data layer skill; examples/ is the layer to copy in
```

Slot templates are declared in the manifest (`mode: "slot-template"`, `syntax: "ts"`, or `"html"` for `app.html`; ADR-0090
amendment of 2026-10-14, item 1); the old `slot-templates.json` sidecar is gone, because the
platform never read it (dev build 63716a5c refused to compose with `no_slot_template`). A route guard is a convenience, not access control: the API must check
the caller. The guard runs in `+layout.ts` `load` before providers mount, so there is no
session-state ordering guarantee, and tokens must not be persisted in `localStorage`. A plugin
`web.nav` entry must ship the route its label slugs to.

Compose, build and test it with `scripts/compose-check.sh` (see the repository README).
