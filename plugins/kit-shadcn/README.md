# kit-shadcn

The `component-kit@1` and `component-kit@2` plugin for Svelte
([ADR-0090](https://github.com/albitor-ltd/albitor) sections 2 and 13, albitor-ltd/albitor#3166): a
rewrite of the React-oriented `shadcn` plugin as a Svelte-first kit. It composes into a new app's
`web/` beside `web-svelte`, whose root layout renders the kit's `AppShell`.

## What it provides

- The app's mark (albitor-ltd/albitor#4945): `AppShell` and `SignInPage` take an optional `mark` (a
  URL; web-svelte's layout passes `/brand/mark.svg`, which the platform writes). It is drawn with an
  empty `alt` beside the name and is not rendered when the file fails to load.
- The component-kit@2 standard shell exports from `index.ts`: `AppShell` (now with an optional
  `footer` snippet), `Footer` (new: links and text in a `contentinfo` landmark) and `SignInPage`
  (its own file, `SignInPage.svelte`). The contract is in the repository README; `contract.test.ts` and
  `__fixtures__/ContractProbe.svelte` (seeded once) audit it.
- The styled shell pieces in the shadcn style: `AppShell` (skip link, labelled nav, current page,
  one `main`), `Button`, `Field` (label, hint and error tied to the control), `Table`, `Dialog`
  (on [Bits UI](https://bits-ui.com)), `Toaster` and `toast`, `EmptyState`.
- The vocabulary (albitor-ltd/albitor#5137, F2), seeded beside them and exported from `index.ts`
  (additive): `Card`, `Pill` (a glyph and a word per tone), `Tabs`, `Avatar` and `Progress` (bar
  and ring) on Bits UI, `Skeleton`, `FilterChip`, `StatTile` (icon, a change in words, a meter or a
  sparkline), `Chart` (bar and sparkline as SVG in the tokens, with a visually hidden table of the
  same values) and `Icon`, which draws a [Lucide](https://lucide.dev) icon (`@lucide/svelte`, ISC;
  imported per icon, `aria-hidden` unless labelled). Each reads only the tokens, so a look
  restyles all of them, and each has a fixture and test (`card.test.ts`, `pill.test.ts` and so on:
  axe, plus the behaviour that makes it accessible).
- `AccountArea` (albitor-ltd/albitor#5290): the designed content for `AppShell`'s `account` snippet,
  the one place for a theme switch and a save status (a live region that says its state
  in words), on desktop and phone. An app with an auth plugin keeps the plugin's `AccountBar` for
  Sign out and the account link; only where the auth supplies none does `AccountArea` carry them
  (`onsignout`, `accountHref`, `accountLabel`). Each control draws only when its prop is given; targets are
  44px and labels collapse to icons below 48rem. `accountarea.test.ts` runs axe over it.
- `NavShell`, which `AppShell` renders: one destinations list (the merged `nav`) becomes a row in
  the header or, with `layout="side"`, a column from 48rem; with no destinations (`nav={[]}`) the
  shell renders no nav landmark, Menu button or sidebar. On a phone `phoneNav` (the look's
  stance) picks the Menu button (`drawer`, the default) or a bottom tab bar (`tabs`): 2 to 5
  destinations are tabs, 6 or more are 4 tabs and a More button that opens the rest, one
  destination keeps the Menu button. `icons` maps an href to a Lucide icon. `aria-current` is
  never on More, targets are 44px and the bar pads for the home indicator. Structure and style are
  separate axes: the same `nav` works under every look, and `navshell.test.ts` checks the
  structure rules.
- One token file, `tokens.css`: colour roles, radius, type, spacing, border width, shadow, heading type,
  focus width and motion, in light and dark. It imports `web/src/lib/look/look.css`, which the platform
  writes from the app's look (`--look-*` custom properties), and each token reads its property with
  the kit's own value as the fallback. The kit seeds `look.css` empty (a missing import fails the
  Vite build, and an app with no look has no file), and the platform overwrites it on every build;
  `look.test.ts` checks the mapping and `contrast.test.ts` the kit's defaults. The `albitor-kit`
  cascade layer is the theming contract: every token is declared inside
  `@layer albitor-kit { :root { ... } }`, so an unlayered declaration of the same custom property
  (an app, or a visual-language plugin) wins. The kit states `"themeable": true` in `plugin.json`,
  which is what lets a visual language compose over it. The platform reads `preview-tokens.json`
  for the build preview.
- Colour contrast that passes out of the box: `contrast.test.ts` computes WCAG 2.2 AA ratios for
  every foreground and background pair the components use, in both schemes, from the shipped
  tokens (axe cannot judge contrast without layout).
- Tests that ship with the app (seeded once): `kit.test.ts` renders the shell on the server and
  runs axe over it, and `field.test.ts`, `table.test.ts` and `emptystate.test.ts` do the same for their pieces, plus behaviour checks (current page, label wiring, live regions, text not
  markup); `dialog.test.ts` mounts the dialog in jsdom for axe, focus and Escape. Each piece has its own test and fixture (`field.test.ts`
  with `__fixtures__/FieldFixture.svelte`, and so on), so an app that never uses a piece deletes the
  piece, its fixture and its test together. `web/knip.json` ignores `__fixtures__/` folders so the
  end-of-build prune (web-svelte's `contributes.unusedCode`) never lists a fixture (it lists a piece the app does not use; delete that piece, its fixture and its test together).
- The page templates, worked examples in the skill's `examples/web/src/lib/kit/pages/` (copied into the app on demand, not seeded): `ListPage`, `DetailPage`, `FormPage`,
  `DashboardPage`, `SettingsPage` (with `SettingsSection`) and `SignInPage`, over `PageHeader` and
  `StateNotice`; and the non-dashboard set (albitor-ltd/albitor-plugins#283): `HomePage`,
  `CataloguePage`, `ItemPage` (with an enquiry or booking form), `ArticlePage`, `CollectionPage`,
  `HubPage` with `BackToHub`, and `StepPage` with `ConfirmationPage`, over `ActionLink` and
  `ErrorSummary`. The skill maps each structure `archetype` to the template its first screen starts
  from. Each is a whole page body built from the kit pieces (`StatTile`, `Card`, `Pill`,
  `FilterChip`, skeletons), with loading, failed and empty states (the dashboard and the list have
  a first-run state with an icon), one `<h1>`, and form errors in a focused summary. Each has its own
  `<name>.test.ts` and `__fixtures__/<Name>Fixture.svelte` that render it in every state and run axe
  over it (`PagesShowcase.svelte` is the shared frame, `pages.test.ts` covers the sign-in page)
  (WCAG 2.2 AA), plus behaviour checks. They are the "start from a template" half of the kit
  skill, so a build does not rebuild the same list, form or settings page.
- The `kit-shadcn` skill: rules, components, patterns, tokens and design-system notes (the Bits
  UI primitive for each shadcn component, variants, focus, contrast traps), Svelte-first. It
  declares `metadata.capability: design-system` and the plugin carries the `design-system`
  keyword, so the platform lists the kit as a design system and can select its skill on that
  axis. It also carries `references/accessibility-statement.md` (statement and VPAT/ACR template,
  EAA/ADA/508 guidance); the wider WCAG 2.2 audit content belongs to `test-playwright`.

## Ownership

The components are `example` files: seeded once, then the app's, which is shadcn's model. The
tokens, the contrast test and `web/vitest.config.ts` are seeded once like the rest (the contrast test, `kit.test.ts`, `dialog.test.ts` and the token file stay in the manifest as `managed` only because the platform's kit certification still requires it). `contract.test.ts`, `signin.test.ts` and their probes (`__fixtures__/ContractProbe.svelte`, `__fixtures__/SignInHarness.svelte`) are seeded once and import the kit's `index.ts` (the `component-kit@2` exports), which is the app's: an app that removes an export fails them. The vitest config extends
web-svelte's `vite.config.ts` so Bits UI's `.svelte` files compile and `mount` resolves to the
client build.

## What it needs

- `web-framework@1` (`web-svelte`). Every file is conditional on it (`when`), and the layout it
  renders imports `web/src/lib/kit/AppShell.svelte` taking `nav`, `path`, `title` (the app's
  name) and `children`.

## Known gaps

- **Dependencies.** The composer records `bits-ui` and `@lucide/svelte` (and `axe-core`, `jsdom`, `@types/jsdom`,
  `@internationalized/date` for the tests) but does not write them into the app-owned
  `web/package.json`. `scripts/compose-check.sh` installs the declared set before it builds; an
  app composed by the platform needs them added until the composer does it.
- **No Tailwind.** shadcn-svelte's own components use Tailwind and `tailwind-variants`; web-svelte's
  `vite.config.ts` has no Tailwind plugin, so this kit styles with scoped CSS over the
  tokens and uses Bits UI for behaviour. Adding Tailwind is a web-svelte change.
- **Colour contrast in a real browser** is audited from the tokens, not from rendered pixels.
  The product e2e suite (`test-playwright`) is where a rendered audit belongs.

## Layout

```text
.claude-plugin/plugin.json   schema-2 manifest
preview-tokens.json          the preview palette (platform reads it; equals tokens.css light)
templates/web/**             the files composed into the app, at their repository paths
skills/kit-shadcn/           the skill and its references
```

The legacy `shadcn` plugin (schema 1, React) stays in the catalogue until it is retired separately.
