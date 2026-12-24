---
name: app-email
description: Use when an app composed with the deploy-hosted plugin sends email of its own - an order receipt, a reminder, a digest, a notice to a member - or the plan's Emails step declared app-sent templates (services.callable has an email entry). Send a declared template through the gateway with the email example (copied to api/internal/email), and give the app a Notifications page under Settings when any template is optional or consent mail. Never write an SMTP or SES client, a sender, a subject or a body in the app.
metadata:
  capability: deploy-target
---

# App-sent email (deploy-hosted)

A hosted app sends no mail itself. The owner confirmed each email's wording, reason and basis in
the platform's Emails step; the platform holds the text, renders it in a fixed shell with a footer
that says who sent it and why, and sends it from its own mail domain. The app names a template and
supplies its values. Copy the example only when `albitor.yaml` has an `email` entry under
`services.callable`; an app without one carries none of it.

## Starting points

From the app's repository root (module path `webapp/...`; change the import if the module is named
otherwise):

```sh
cp -r <skill dir>/examples/api/internal/email api/internal/email
cp -r <skill dir>/examples/api/internal/notifications api/internal/notifications   # optional or consent mail only
cp -r <skill dir>/examples/web/src/lib/notifications web/src/lib/notifications # same
cp -r "<skill dir>/examples/web/src/routes/(app)/settings" "web/src/routes/(app)/settings"
```

The email example needs the gateway client (`api/internal/gateway`, see the `gateway-services`
skill), and the Notifications API needs the `auth-hosted` identity package. Then edit the copies:
they are the app's code from then on, tests included.
`internal/notifications` is a feature package like any other (see the `api-go` skill): add a
`Register(r *http.ServeMux)` there that builds `Notifications` and calls its `Routes`, then append
`import "webapp/internal/notifications"` and `notifications.Register,` to
`api/internal/app/registry.go`. It imports `email`, `gateway` and `identity`, never a sibling feature.

### Moving an app off the older example

An app whose `api/internal/email` has `email.Link` and no `NewLinks` builds link hosts by hand, and
the gateway may refuse every mail that carries a link. A change build moves it:

1. Copy these files over the existing ones, one by one (`cp -r` of the directory would nest it as
   `email/email`): `links.go`, `email.go`, `email_local.go`, `links_test.go`, `email_test.go` and
   `email_local_test.go`. Compare first: keep any edits the app made to `email.go` (and to the other
   files), carrying them into the new copy.
2. Replace every hand-built link with `links.To(path)`, from one `email.NewLinks(os.Getenv)` in
   `main`. `email.Link` is gone, so the compiler finds each call.

## Send a declared template

The template ids are exactly the ones in the manifest, and nothing else is accepted:

```yaml
services:
  auth: { ... }               # the email service mails the app's own members, so sign-in is required
  callable:
    - service: email
      templates: [order-receipt, weekly-digest]
```

```go
mail, err := email.New(svc, []string{"order-receipt", "weekly-digest"}, logger) // once, in main
links := email.NewLinks(os.Getenv)                                               // once, in main
...
res, err := mail.Send(ctx, "order-receipt", order.Email, email.Vars{
	"order": email.Number("1042"),                                  // typed: number
	"name":  email.Text(order.CustomerName),                        // typed: one line, no link
	"track": links.To("/orders/1042"),                               // typed: a link on the app's own address
}, email.ForEvent("order-1042-receipt"))
```

- **Build every link with `links.To(path)`.** The address comes from the `STACK_APP_ORIGIN`
  setting, which is on every function, so a schedule or a queue consumer builds links the same way
  as a request handler. Never take it from `r.Host`, `X-Forwarded-Host` or any other request header:
  they can name an internal host, and the gateway refuses the send. With a customer's own domain the
  setting is still the platform's host, which is expected. A deployed function without the setting
  fails the send before the call, with an error naming it; a local run uses `https://app.invalid`.
- **The values are the template's placeholders, exactly.** The platform writes each confirmed,
  enabled template with its placeholder names and types (`text`, `number`, `link`) to
  `email-templates.json` at compose, and refreshes it on a change build whenever the owner's picks
  change: `{"templates":[{"id":"...","variables":[{"name":"...","type":"..."}]}]}`. Read it before
  writing a send and use those names and types as they are: never rename, shorten or invent one,
  because a missing, extra or wrongly typed value is `400 invalid_variable`. Never edit the file. At
  most 12 values, each at most 500 characters. A `text` value is one line with no URL; a `link` is
  `https` on the app's own host, with no port. The constructors check the value rules before the
  call, so a mistake fails in a test.
- **Register the typed local stand-in.** Under `ALBITOR_LOCAL=1` the gateway client is a local
  stand-in, and an email send needs one. In `main`, next to `email.New`, call
  `email.RegisterLocal(gw, os.Getenv, "")` (it does nothing on a deployed client). It reads
  `email-templates.json` (found by walking up from the working directory, or `EMAIL_TEMPLATES_FILE`)
  on every send and answers as the gateway does: `404 unknown_template` for an id that is not
  confirmed, `400 invalid_variable` for a missing, extra or wrongly typed value, otherwise a `sent`
  disposition. A link off the app's own address is `400 invalid_variable` too. Never replace it with
  a stand-in that accepts any variables: a send with a wrong name would then pass every local walk
  and fail every send once deployed. A repository with no emails file fails each local send loudly
  rather than passing it.
- **Never write wording in the app.** There is no subject, body, sender, reply-to or link-host
  field, and the gateway refuses one (`400 bad_request`). To change what a mail says, the owner
  edits the template in the app's email settings.
- **`ForEvent` makes a handler safe to run twice.** The same event, template, address and values
  returns the first answer and sends nothing; the key is a hash of the event, template and address,
  so one event can mail several people or templates. Name the business event (`order-1042-receipt`),
  not a timestamp. Leave it off for a mail that may truly repeat; Send then uses a fresh key.
- **Never put an address in a log, a URL or an error shown to a person.**

### What each answer means

`Send` returns a `Result` or an error. None of these is retried:

| Answer | What it means | The app does |
| --- | --- | --- |
| `Disposition: sent` | A member got the mail | Nothing more to send |
| `Disposition: invited` | The person is not a member yet, so the platform's fixed invitation went instead. It carries the app's home address only: not your template, its values or its link, and it is not sent again after they join | Treat it as done. Whatever the mail was meant to give them must reach them without it (see Invitations) |
| `Disposition: suppressed` | **Not an error.** The person turned this optional mail off, never agreed to this consent mail, the owner has not confirmed the template yet, or it is members-only and they are not a member. An unconfirmed template is reported this way, with no separate signal | Log it at info (`Send` does) and carry on. Never send again, never "fix" it by switching a preference on for them |
| `404 unknown_template` | Declared, but the platform holds no copy yet | `email.Classify` says skip: log once, carry on |
| `403 not_declared` | The id is not in the manifest's `templates`: a build bug | Skip, and fix the manifest or the code. `Send` already refuses an id outside the list given to `email.New` |
| `409 never_email`, `409 invite_window`, `429 daily_cap`, `403 tenant_paused`, `402` | This mail is not going out now | Skip. Do not retry and do not queue it for later: a loop spends the app's limits and can mail someone twice |
| `409 idempotency_key_reused`, `409 idempotency_in_progress`, `409 idempotency_replay_unavailable` | The key was already used for a different request, the first send is still running, or its answer is no longer held | Skip and log. `ForEvent` hashes the event with the template and address, so a reused key means the same event was sent with different values: name the event for what it mails. Do not retry with another key, which could mail twice |
| `400`, `5xx`, a network failure | A request shape bug or an outage | A fault: log the error text and correlation id, and answer an opaque 500 only if the mail was the point of the request |

A mail is a side effect, not the request. Send it after the work it reports has succeeded, and a
failure to send must not undo it or turn a successful request into an error. Log the outcome and
return it where the caller may see it (below), so that no screen claims a mail this request did not
send:

| Outcome | When | The screen may say |
| --- | --- | --- |
| `sent` | `Disposition: sent` | An email was sent |
| `invited` | `Disposition: invited` | An invitation to join was sent, and nothing about the mail you asked for |
| `not_sent` | `Disposition: suppressed`, or a refusal: any `4xx` except an `idempotency_*` code, or an error with an `AWSCode` | What was saved, and that no email was sent |
| `unknown` | Any other error, an `idempotency_*` code, or a repeat request that made no send | What was saved, and nothing about email |

- This holds on every screen that says someone was emailed, told or notified, not only
  invitations. Never write such a sentence as fixed text.
- Return the outcome only when the mail goes to the person signed in, or the caller manages the
  people they mail (an inviter, an organiser). Anywhere else, such as a public form, it would show
  who has an account: give the same response and screen whatever the answer, and say nothing about
  email.
- A schedule or queue job records the same outcome, and a later screen reads that record.

## Invitations

A person with no account gets at most the fixed invitation: "join here", with the app's home
address. It goes only for a confirmed template whose recipients include invited non-members;
otherwise the answer is `suppressed` and they get nothing. They never see the app's link, so an
invitation that grants anything (a role, a group, a share) **must not depend on the emailed link**.

- **Store it before sending**, keyed by the invited address, trimmed and lower-cased. Check the
  inviter's authority here, at invite time.
- **Bring it to the person.** When someone signed in has a pending invitation for their verified
  address, apply it, or show it with an accept button on the first screen after sign-in, whichever
  the brief implies. Apply it when it only gives a role or membership. Look whenever the app loads
  the signed-in person, so people already signed in are covered.
- **Take the address from the sign-in, never from the request**: `identity.FromContext(r.Context())`
  (the `auth-hosted` identity package) gives `id.Email` and `id.EmailVerified`. Require
  `EmailVerified`, and trim and lower-case `id.Email` before matching; it is as the token has it.
- **Apply once**, safely if two requests race. A withdrawn, expired or already used invitation
  grants nothing.
- The emailed link is only a shortcut for people who already have an account. Accepting through it
  needs the same verified-address match: holding the link grants nothing.
- **Tell the inviter what happened**, in the app's words:
  - `invited`: "We've sent them an invitation to join. They get the role when they sign in with
    that address."
  - `suppressed` or a refusal: the invitation is saved, but no email was sent. Do not offer an
    immediate resend: a second invitation to the same address within the window is refused.
  - With `services.auth.sign_up: invite_only`, or an address outside `signup_domains`, the fixed
    mail cannot lead to an account. Keep the invitation and say that the app's owner must add that
    address (or allow its domain) before the person can sign in, instead of the `invited` words.

## Optional and consent mail: the Notifications page

Each template carries a basis the owner chose:

- **Transactional, not optional**: the person cannot turn it off (a receipt for something they
  bought). It is not listed on the Notifications page.
- **Optional**: on by default; one click in the footer, or a switch on the page, turns it off.
- **Consent**: off until the person agrees. The gateway refuses to send it without an opt-in on
  record (`suppressed`), so an app that never offers the choice sends nothing.

If any template is optional or consent, the app **must** have a Notifications page at
`/settings/notifications`, linked from Settings and from the nav. The example is that page: a switch
per email, the reason beside it, optional mail on and consent mail off to start, and a save that
sends only what the person changed. It calls the app's `GET`/`PUT /api/notifications`, which call
the gateway's `GetEmailPreferences` and `SetEmailPreferences` for the signed-in person's verified
address.

- **Write a `Label` for every template** (`name` and `reason`, in `api/internal/notifications` where
  `Notifications` is constructed). The reason is the platform's reason sentence for that email, which
  the gateway does not return; copy it from the plan's email list. A template with no label still
  shows, with a generic reason, and is logged, so a missing label is visible and never a hidden
  switch.
- **An opt-in is the person's act.** `SetPreferences` tells the gateway the person did it
  (`ConsentSource: user_action`), which it requires to switch consent mail on. Call it only from a
  request the person made, never from a default, an import or a seed script.
- **Sign-up opt-in.** The hosted sign-in page is the platform's and cannot carry a box of the app's,
  so for an app with consent mail put `OptInPrompt` on the home page: it asks once after first
  sign-in, unticked, and closing it records nothing. An app that builds its own sign-up form may
  also offer an unticked box there and call `PUT /api/notifications` after the account exists.
- Keep the route, the link to it from `settings/+page.svelte` (or its `nav.ts`) and the
  `data-testid` values. The build's handover check fails an app that declares optional or consent
  templates with no `web/src/routes/**/settings/notifications/+page.svelte` reachable from Settings.
- **Never name the platform** in the page, a label or a reason. People using the app know the
  organisation that runs it, not the platform that built it.

## Tests

The app's tests do not call the gateway. `email.Sender` takes a `Caller` (the gateway client's
`Call`), so fake it as the example's tests do, and cover the paths the app owns: a send that is
`suppressed` still lets the request succeed, and where the caller may see the outcome the response
says `not_sent` (a public form answers exactly as it does for a sent one; a job records `not_sent`),
a refusal is logged and not retried, and a mail is sent once when the handler runs twice
(`ForEvent`). The Notifications API depends on a small `PreferenceStore` interface for the same
reason.

For an invitation that grants something, invite an address with no account, then make that person's
first signed-in request with no invitation link or id (`identity.With` sets who they are) and assert
they have the grant. Assert that a different address (even with the link), and a withdrawn
invitation, get nothing.
