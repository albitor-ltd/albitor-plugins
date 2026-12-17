---
name: govuk-design-system
description: Use when building, reviewing, or discussing a GOV.UK or UK public sector frontend — any HTML/Nunjucks/React/Svelte UI that should follow the GOV.UK Design System. Covers the 34 components, page and "ask users for information" patterns, the GOV.UK colour/typography/layout/spacing styles, and how to consume GOV.UK Frontend (Nunjucks macros or copied HTML) with progressive enhancement.
metadata:
  capability: design-system
---

# GOV.UK Design System

Help developers build interfaces that follow the GOV.UK Design System so they look and behave like a real GOV.UK service and pass a service assessment.

## First: is this service on GOV.UK? (decides what you may use)

A service is **"on GOV.UK" only if it is published on a `service.gov.uk` (or `gov.uk`) domain.** Everything else — internal government tools, council / NHS / arms-length-body sites, and commercial or public-sector builds on any other domain — is **not** on GOV.UK. This distinction governs the GOV.UK *brand*, and getting it wrong is a Crown-branding and font-licensing breach, not a style nit.

**If you do not know which case applies, ask the user before generating any header, footer, logo, or font setup.** Do not assume.

| | **On GOV.UK** (`*.service.gov.uk`) | **Not on GOV.UK** (any other domain) |
| --- | --- | --- |
| Crown logo / GOV.UK logotype | ✅ Use it | ❌ **Never** — and don't imply you're part of GOV.UK or use the "GOV.UK" name |
| GOV.UK header & footer components | ✅ Use the branded ones (keep OGL + Crown copyright) | ❌ Don't use them — build your **own** header/footer |
| GDS Transport typeface | ✅ Use it (serve from your own assets) | ❌ Licensed for GOV.UK only — fall back to **Arial / Helvetica** |
| Brand colour | ✅ Keep the GOV.UK brand colour | ✅ Use your **own** brand colour and logo |
| Components, patterns, grid/layout, spacing & type scale, functional colours (error red, focus yellow, link/button states) | ✅ Use them all | ✅ Use them all — the Design System is required *minus* the branding |

The rule "if not on GOV.UK you must still use the GOV.UK Design System, with the exception of branding (logos and fonts)" is mandated, not advisory. Sources: [Making your service look like GOV.UK](https://www.gov.uk/service-manual/design/making-your-service-look-like-govuk), [Use GOV.UK domains and the GOV.UK design system](https://www.gov.uk/guidance/use-govuk-domains-and-the-govuk-design-system), [GOV.UK Brand Guidelines](https://brand.design-system.service.gov.uk/).

## Core principles (apply these first)

1. **Use a component if one exists.** The Design System has a vetted, accessible component for almost every common need. Reach for it before inventing markup. The full catalogue is in `references/components.md`.
2. **Do not restyle components.** Keep the `govuk-*` classes and their meaning. Don't recolour buttons, change input borders, or repurpose the red error styling. Consistency across government is the point. (The one permitted change *off* GOV.UK is the brand colour — see the table above and "Brand colour" below.)
3. **Build with progressive enhancement.** The non-JavaScript HTML must work on its own; JS only enhances it. Server-side validation is mandatory even when client-side validation exists.
4. **Compose with patterns, not just components.** A "question page", "check your answers" page, or "ask for an address" flow is a *pattern* — a tested arrangement of components and content. See `references/patterns.md`.
5. **Accessibility is not optional.** Every choice here exists partly for accessibility. Pair this with the `govuk-accessibility` skill when auditing.

## Bundled references — read the relevant one before answering in detail

| File | When to read it |
| --- | --- |
| `references/components.md` | Choosing/implementing any UI element. Lists all 34 components, their Nunjucks macro (`govuk*`), whether they need JS, when (not) to use them, and accessibility gotchas. |
| `references/patterns.md` | Designing a page or a flow, or asking users for information (names, addresses, dates, NINo, passwords, etc.). |
| `references/styles.md` | Colour, typography, the grid/layout, spacing scale, the page template, links and focus states. |
| `references/frontend-conventions.md` | Installing/using GOV.UK Frontend, Nunjucks vs plain HTML, `initAll`, the page template, and consuming the markup from a React/Svelte/other stack. |

These are distilled from the live GOV.UK Design System and GOV.UK Frontend (Crown Copyright, Open Government Licence v3.0). They are a fast index — for exact, current detail always confirm against <https://design-system.service.gov.uk/> and <https://frontend.design-system.service.gov.uk/>, especially colours (the 2025 GOV.UK brand refresh changed several functional colour values).

## Working rules

- **Don't hardcode hex colours.** Use the `govuk-colour()` Sass function or the functional colour helpers so the build stays correct across brand updates. See `references/styles.md`. The single exception is the brand colour, set once as a token (below), never as a hex in a component.
- **Brand colour (in this kit's `govuk.scss`, `$govuk-brand-colour`).** The platform sets it: off GOV.UK to the app's own brand colour at every compose, on GOV.UK it stays the default `#1d70b8`. Do not edit that line to another colour, keep it written as `$govuk-brand-colour: #rrggbb;` on its own line, and do not paint the brand colour onto components anywhere else. The header follows it and the header text keeps AA contrast on it (`contrast.test.ts` checks the pair).
- **The app's mark (off GOV.UK).** The kit's header is text only, with no Crown and no logotype. The platform writes the buyer's own uploaded logo as `web/static/brand/mark.svg` (with the favicon, touch icon and manifest beside it) and rewrites those files on every compose, so never edit them; the root layout passes the mark to `AppShell` as `mark`, and `SignInPage` takes the same optional `mark`. It has an empty `alt` because the service name is beside it, and is not rendered when the file is missing. A service **on GOV.UK**, or one with no uploaded logo, is given no brand files, and the next compose removes any it had (for example after the service moves onto GOV.UK), so its header stays text only (`kit.test.ts` pins that). Do not redraw, recolour or replace the mark.
- **Prefer macros where the stack allows.** In Nunjucks/Node, use the official `govuk-frontend` macros — they keep markup correct as the library updates. In React/Svelte/etc., copy the component's HTML, keep every class, and port the JS behaviour (focus management, toggles) faithfully; note this is a maintenance cost you take on.
- **Forms:** every input needs an associated `<label>` (or `<legend>` in a `<fieldset>` for grouped controls). Never use placeholder text as a label. On error, render the error summary (the kit's `ErrorSummary`) at the top (focused on load), link each entry to its field, and add the inline error message + error modifier classes.
- **Page furniture:** `govuk-width-container` and a phase banner (Alpha/Beta) apply to any service. The **branded GOV.UK header and footer** (crown, OGL/licence links) are for services **on GOV.UK only** — off GOV.UK, build your own header/footer (see the table above).
- **A feature never edits a shared kit component or the kit barrel.** Features built in parallel collide on them at every merge. Wrap or extend a piece in the feature's own directory; a change every feature needs belongs to the shared skeleton node, once. Lists features add to (panes, tabs, routes) are glob-assembled, not hand-edited (`svelte-shell`, "Add to a registry").
- When the user is starting a service, suggest the official **GOV.UK Prototype Kit** for prototyping but remind them production code should use `govuk-frontend` directly.

## Page templates

The kit ships page templates as worked examples in `examples/web/src/lib/kit/pages/` beside this
skill, laid out by repository path. Copy the ones the app needs to `web/src/lib/kit/pages/`, each with its test (`listpage.test.ts` for
`ListPage`) and its fixture from `__fixtures__/` (`ListPageFixture.svelte`; they run axe over the
template in every state), plus `pages.test.ts` and the folder's shared `PagesShowcase.svelte` (the
frame), `SignInPageFixture.svelte` and `helpers.ts`. A template the app does not use needs none of its
test or fixture, and no route or component imports a fixture. Then edit them: they are the app's code once copied. They are built from the kit's own pieces and GOV.UK
markup (back link, summary list, error summary, notification banner), so do not rebuild one by hand.

| The page is | Start from | It gives you |
|---|---|---|
| A collection of records | `ListPage` | Header with actions, a filter group, `Table` with its empty state and a next step, loading and failed states |
| One record | `DetailPage` | Back link, actions, facts as a summary list, related sections, loading and failed states |
| Create or edit one record | `FormPage` | Labelled fields, the focused error summary, a named submit, cancel, a busy guard |
| An overview | `DashboardPage` | Labelled headline figures, sections below, loading and failed states |
| Preferences, in groups | `SettingsPage` with `SettingsSection` | Named groups, one save, the same error summary |
| A long transaction | `TaskListPage`, `QuestionPage`, `CheckAnswersPage`, `ConfirmationPage` | The task-list flow below: task list, one question per page, check answers, confirmation |
| Sign in | `SignInPage` | Already in the repository: the GOV.UK error summary, then the fields |

`PageHeader` (the one `<h1>`, a lead description, a back link, actions) and `StateNotice` (a polite
loading status; a failure as a notification banner with the alert role and a retry) sit under every
template; use them directly for a page that fits none of the above.

## Components the kit seeds

Reach for these before writing GOV.UK markup by hand. They are in `web/src/lib/kit/` and exported from
its `index.ts` (`import { TaskList, Tag } from '$lib/kit'`), each in Frontend 6.4.0 markup and
classes, each with its own test and fixture. They have no colour variants, icons or art: GOV.UK
stays plain on purpose.

| Component | Use it for |
|---|---|
| `ServiceNavigation` | A band of service name and links of your own (AppShell already renders one from the app's nav) |
| `SummaryList` | Facts as key and value; each row may have a Change link that names what it changes |
| `SummaryCard` | A titled summary list for one of several like things (each applicant) |
| `Tag` | The status of a thing, in words ("In progress"); default style only |
| `NotificationBanner` | `important` (a region) or `success` (an alert that takes focus); one line as `heading`, longer as children; never for form errors |
| `TaskList` | A long transaction's tasks, each with a status (Completed, In progress, Not started, Cannot start yet) |
| `BackLink` | The first thing on every question page of a flow, to the real previous page |
| `InsetText` | Text set apart, once or twice a page at most |

Not seeded: the Panel (a green block), the Warning text (an icon) and the phase banner. Do not add
colour or an icon to a tag or banner to make it stand out.

## The task-list flow

`examples/web/src/lib/kit/pages/` also holds a page-to-page flow, laid out like the page templates:
`TaskListPage` (the start and return point; offers check answers only when every task is complete)
-> `QuestionPage` (one thing per page: the question is the h1, a Back link above it, one primary
button, the error summary on a failed submit) -> `CheckAnswersPage` (a summary list with a Change link
per answer, then one named button) -> `ConfirmationPage` (the reference and what happens next, no Back
link). Copy the four pages, `flow.test.ts` and `__fixtures__/FlowFixture.svelte` (plus the folder's
shared `PagesShowcase.svelte` and `helpers.ts`), then edit them: add one `QuestionPage` route per
question, and a task's `href` is its first question. They are pages, not a router: the routes, the
state that carries answers between them, and the server-side validation are the app's.

## Reviewing a page

`rubric.md` beside this file is a short list of GOV.UK pattern checks (patterns only, not
decoration) for a visual review of a built page: one thing per page, a Back link on question pages,
check answers before sending, status as a Tag, and so on. Use it when reviewing screenshots or a
rendered page, with `references/patterns.md` for the reasons.

## Related

- `govuk-accessibility` skill — WCAG 2.2 AA and the legal regulations these components help you meet.
