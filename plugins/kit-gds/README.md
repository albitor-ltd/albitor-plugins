# kit-gds

The `component-kit@1` and `component-kit@2` plugin for Svelte in the GOV.UK Design System style
(albitor-ltd/albitor#3563). It absorbs the `gds` pack: the GOV.UK skills travel with the kit, and
the kit makes the components follow them. It composes into a new app's `web/` beside `web-svelte`,
whose root layout renders the kit's `AppShell`.

## What it provides

- The app's mark (albitor-ltd/albitor#4945): `AppShell` and `SignInPage` take an optional `mark` (a
  URL; web-svelte's layout passes `/brand/mark.svg`, which the platform writes). It is drawn with an
  empty `alt` beside the name in the text-only header, and is not rendered when the file fails to
  load. The platform writes it only for the buyer's own uploaded logo, off GOV.UK, and rewrites
  `web/static/brand/` on every compose: a service on GOV.UK, or one with no upload, is given no brand
  files, and a compose removes any it had, so its header stays text only.
- The component-kit@2 standard shell exports from `index.ts`: `AppShell` (now with an optional
  `footer` snippet), `Footer` (new: links and text in a `contentinfo` landmark, GOV.UK footer
  colours; not GOV.UK's footer component, so no Crown copyright, OGL line or crest) and `SignInPage`
  (new: GOV.UK error summary linked to the email field, then the fields). The contract is in the
  repository README; `contract.test.ts` and `__fixtures__/ContractProbe.svelte` (seeded once) audit it.
- The shell pieces in [GOV.UK Frontend](https://frontend.design-system.service.gov.uk/) v6.4.0
  markup and classes: `AppShell` (skip link, a text-only header, service navigation with the
  current page marked, one `main`), `Button`, `Field` (label, hint and error tied to the control),
  `ErrorSummary` (GOV.UK error summary: focus on mount, each entry links to its field's id),
  `Table` and `Dialog`. GOV.UK has no modal, so `Dialog` is a GOV.UK-styled native `<dialog>`
  whose first focus is the Close button, never a destructive action you pass in.
- More GOV.UK pieces (albitor-ltd/albitor#5137), exported from `index.ts` beside the contract
  names, additively: `ServiceNavigation`, `SummaryList`, `SummaryCard`, `Tag`, `NotificationBanner`,
  `TaskList`, `BackLink` and `InsetText`, in Frontend 6.4.0 markup and classes. No colour variants,
  icons or art: `Tag` is the default style, so a status is always in words. Each has its own
  `<name>.test.ts` (axe plus behaviour: current page, hidden text on Change links, focus and role of
  the success banner, task statuses) and `__fixtures__/<Name>Fixture.svelte`; delete a piece, its
  fixture and its test together. `NotificationBanner` takes single-line content as `heading` (the
  `govuk-notification-banner__heading` class, per Frontend guidance); longer content is children.
  `govuk.scss` now compiles their styles, and the notification banner's title takes the header's
  text colour so it keeps AA on an app's own brand colour.
- `govuk.scss`: the Frontend styles those components wear, compiled from the pinned
  `govuk-frontend` package with `sass`. The service navigation is restated in that file rather than
  imported, because Frontend's stylesheet for it carries an Internet Explorer media-query hack that
  the app's CSS minifier refuses.
- A base layer in `govuk.scss`: bare `body`, `h1`-`h3`, `p` and `a` (link, hover, visited and
  focus states) render as GOV.UK with no `govuk-*` class, so unstyled pages such as auth-cognito's
  sign-in render correctly. It is wrapped in `:where()`, so it has no specificity and every class
  still wins.
- **No Crown, no GOV.UK logotype, no GDS Transport font** (the font falls back to arial). They are
  licensed for services on GOV.UK only; this kit is for the apps that are not. The header is text.
- Tests that ship with the app (seeded once): `kit.test.ts` renders the shell on the server and
  runs axe over it, and `button.test.ts`, `field.test.ts`, `table.test.ts` and `errorsummary.test.ts` do the same for their pieces, plus behaviour checks (current page, label wiring, text not markup, a
  text-only header); `dialog.test.ts` mounts the dialog in jsdom for axe, its open state and its initial focus; each piece has its own test and fixture (`field.test.ts`
  with `__fixtures__/FieldFixture.svelte`, and so on), so an app that never uses a piece deletes the
  piece, its fixture and its test together; `web/knip.json` ignores `__fixtures__/` folders so the
  end-of-build prune (web-svelte's `contributes.unusedCode`) never lists a fixture (it lists a piece the app does not use; delete that piece, its fixture and its test together). 
  `contrast.test.ts` reads GOV.UK Frontend's colours from the installed stylesheet and checks every
  pair the components use against WCAG 2.2 AA.
- The `govuk-design-system` and `govuk-accessibility` skills from `gds` (components, patterns,
  styles; WCAG 2.2 AA, the public sector regulations, testing, the accessibility statement, and the
  audit and statement procedures), each tagged `metadata.capability: design-system`.
- The page templates, worked examples in the `govuk-design-system` skill's
  `examples/web/src/lib/kit/pages/` (copied into the app on demand, not seeded): `ListPage`,
  `DetailPage`, `FormPage`, `DashboardPage`, `SettingsPage` (with `SettingsSection`) and
  `SignInPage`, and the task-list flow (`TaskListPage`, `QuestionPage`, `CheckAnswersPage` and
  `ConfirmationPage`, with `flow.test.ts` and `FlowFixture.svelte`), over `PageHeader` and `StateNotice`, in GOV.UK markup (back link, summary list,
  error summary, notification banner). Each has its own `<name>.test.ts` and
  `__fixtures__/<Name>Fixture.svelte` that render it in every state and run axe over it
  (`PagesShowcase.svelte` is the shared frame, `pages.test.ts` covers the sign-in page).
- `rubric.md` in the `govuk-design-system` skill: GOV.UK pattern checks (one thing per page, a Back
  link on question pages, check answers, a Tag for status) for a visual review. Patterns only.
- `preview-tokens.json`: GOV.UK Frontend 6.4.0's palette for the build preview.
- The `govuk-frontend` dependency is pinned at 6.6.0; the markup and palette above follow 6.4.0, which 6.5.x and 6.6.0 leave unchanged (6.5.x adds trial components, 6.6.0 the Character count `countType` option and fixes).

## Root element classes

The kit fills web-svelte's `web.root-classes` slot (albitor#3707) with GOV.UK Frontend's page
template classes: `govuk-template` on `<html>` and `govuk-template__body` on `<body>`. These need
web-svelte 0.4.0 or later, which hosts the slot in `app.html`.

Frontend's template also runs an inline script first in `<body>` that adds `js-enabled` and
`govuk-frontend-supported` (when `noModule` is supported) to the body. This is a client-rendered
SPA, so `AppShell` does it instead (in its script body, before children mount) and removes only what it added on destroy. No
inline script means no CSP `script-src` exception; the classes gate only JS-enhanced styling, so
a page without JS is the plain one. `rootclasses.test.ts` (seeded once) covers it. The classes are set while `AppShell` initialises, before any child mounts, so a component that calls `initAll()` in its own `onMount` already sees them.

## Brand colour

The one token the app's colour lives in, in `govuk.scss` (`$govuk-brand-colour`, marked at the top
of the file). The plugin declares it to the platform (`contributes.brandColour`: that file and the
token `$govuk-brand-colour:`), and the platform sets it, so nobody edits it by hand:

- **On GOV.UK** (a `service.gov.uk` or `gov.uk` domain): the platform leaves it at `#1d70b8`, the
  GOV.UK brand colour, and never sets it.
- **Off GOV.UK**: at every compose the platform sets the value to the app's chosen primary colour
  (the person's pick under any colour lock), on the line that starts with the token and nowhere
  else. If the app has picked no colour, the file keeps `#1d70b8`. The header band follows it
  (`--govuk-brand-colour`). The header text is picked in the same file, white or near-black, to
  keep 4.5:1 on whatever is set, and `contrast.test.ts` checks that pair from the compiled
  stylesheet.

Keep the token on its own line, written as `$govuk-brand-colour: #rrggbb;`: the platform finds it
by that start, and leaves a file it cannot find the line in as it is.

In Frontend 6 `$govuk-brand-colour` is a deprecated alias that cannot be configured, so the file
sets it where Frontend reads it, the `brand` entry of `$govuk-functional-colours`. There is no
separate brand-colour check: the platform's write is the mechanism, and `contrast.test.ts` is the
check on the result.

## Not themeable

`"themeable": false`: GOV.UK's look is not overridden by a visual-language plugin, so a
`visual-language@1` plugin composed with this kit is refused as `kit_not_themeable`. The platform
recognises the kit as GOV.UK by its name and keywords (`core.IsGOVUKDesignSystem`).

## Ownership

The components and `govuk.scss` are `example` files: seeded once, then the app's. The contrast and
axe tests, the fixtures in `__fixtures__/`, `web/knip.json` and `web/vitest.config.ts` are seeded once like the rest (the contrast test, `kit.test.ts`, `dialog.test.ts` and the token file stay in the manifest as `managed` only because the platform's kit certification still requires it). `contract.test.ts`, `signin.test.ts` and their probes (`__fixtures__/ContractProbe.svelte`, `__fixtures__/SignInHarness.svelte`) are seeded once and import the kit's `index.ts` (the `component-kit@2` exports), which is the app's: an app that removes an export fails them. The `gds` plugin is
unchanged and is retired separately.
