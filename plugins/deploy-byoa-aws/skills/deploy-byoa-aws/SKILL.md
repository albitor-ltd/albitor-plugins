---
name: deploy-byoa-aws
description: Use when an app composed with the deploy-byoa-aws plugin (deploy-target@1) needs a new table, a site or API setting, a custom domain or an alarm address, or when its deploy workflow fails. The Terraform and the workflows are seeded once and the app owns them; the build keeps albitor.yaml and infrastructure/aws/terraform.tfvars as the first place to change what the stack builds.
metadata:
  capability: deploy-target
---

# AWS deploy target (deploy-byoa-aws)

The stack under `infrastructure/aws/` reads `albitor.yaml` itself at plan time and builds what it
declares. There is nothing to regenerate: change the manifest and the next deploy changes the
infrastructure.

## Starting points

The workflows `ci.yml`, `deploy.yml` and `destroy.yml` under `.github/workflows/`,
`infrastructure/aws/*.tf`, the modules under `infrastructure/aws/modules/`,
`infrastructure/aws/.terraform.lock.hcl` and the two scripts under
`scripts/` are seeded once and are yours from then on. Change them when the app needs it, and do not
weaken the checks the pipeline runs (the tests and the receipts).

- The platform checks some of these as seeded. Leave every file in `modules/user-requests/`,
  `modules/auth/outputs.tf`, and the `user_admin` statement and policy in `modules/api/main.tf`
  unchanged. Put a new auth output in a new file in that module.

## Changing the Terraform: addresses are live state

A resource's address (module name, resource name, `count` and `for_each` key) is what ties the
code to the thing running in the account. Change it and Terraform destroys the old one and creates
a new, empty one.

- Rename or move a resource or module only with a `moved` block, and keep a module's `count`.
- Run `terraform plan` against the deployed stack and read it before the change is applied.
- A planned destroy or replace of a table, bucket, user pool or CloudFront distribution is a
  blocker: stop and fix the change, unless removing it is exactly what was asked.
- Keep the modules as local paths (`./modules/<name>`); do not replace them with remote sources.

## What you may change

| To | Edit |
| --- | --- |
| Add or change a table | `services.tables` in `albitor.yaml` (up to five; a table dropped from the manifest fails the apply while `deletion_protection` is on) |
| Serve the site on a domain, or choose who hears about alarms | `infrastructure/aws/terraform.tfvars` (`dns_mode`, `domain_name`, `parent_zone_id`, `domain_ready`, `alarm_email`) |
| Give the function a setting (a model id, a flag) | `config` in `albitor.yaml`: `- key: NAME` and `value:`; it becomes the environment variable `NAME` |
| Give the function a secret (an API key) | `config` in `albitor.yaml`: `- key: NAME` and `secret: true`, no value; the function reads it from the secret store |
| Let the function call Amazon Bedrock | `bedrock_enabled = true` in `infrastructure/aws/terraform.tfvars`, only when the app's chosen AI provider is Amazon Bedrock |

The stack renders `site`, `http` (runtime `go`), `services.tables`, `services.auth` (a Cognito
pool, public client and groups; the function gets `AUTH_USER_POOL_ID` and `AUTH_CLIENT_ID`) and
`config`. It refuses, at plan time, a manifest that declares `services.objects` or `schedules`, a
runtime other than `go`, or build outputs other than `web/build` and `api/dist`. Do not work around
the refusal: remove the block or choose another deploy target.

`config` entries without `secret: true` are environment variables of the function (`value` defaults
to empty). `secret: true` entries add no variable: the app reads them from the secret store through
`ALBITOR_SECRETS_PARAMETER_PREFIX`. The plan is refused for a non-secret key that is `AWS_*`, `PORT`,
`AUTH_*`, `ALBITOR_TABLE_*`, `ALBITOR_QUEUE_*`, `ALBITOR_LOCAL*` or `ALBITOR_SECRETS_PARAMETER_PREFIX`, that is not upper-case letters, digits and `_`, or that appears twice.

An app that calls an AI model declares the model as a non-secret entry, `AI_MODEL` (or
`AI_MODEL_<NEEDSLUG>` when it has several AI needs), and reads it with `os.Getenv` at call time,
never as a literal in code. A provider that needs a key declares it as a `secret: true` entry.
Amazon Bedrock needs no key: set `bedrock_enabled = true` in `infrastructure/aws/terraform.tfvars`
only when the app's chosen AI provider is Amazon Bedrock. The `api` module then grants the function
role the four invoke calls (`InvokeModel`, `InvokeModelWithResponseStream`, `Converse`,
`ConverseStream`) on foundation models and this account's inference profiles, and the app signs with
the role's default AWS credentials. Leave it false otherwise; do not write an IAM policy of your
own, the module owns the only sanctioned Bedrock grant.

Who can sign in is handled for you: every `preview` deploy (`dev` before 0.15.0) seeds the demo and verifier accounts
(`scripts/seed-platform-accounts.sh`, under the deploy role, passwords from the app's secret store),
and the owner adds everyone else: from the app's People screen in an invite-only app, or from the platform, which asks the stack's
own `user-requests` function to do it (nothing to run in the repository).
In an invite-only app, and in an open app that has an admin group, the same seed also creates the
owner (a temporary password, no email, in the admin group and, when invite-only, every group in
`services.auth.user_admin_groups`, or the module's own `user-admins` group when none is declared,
which gate the People screen). The first sign-up never becomes an admin, so the app needs no code
that promotes one. In an invite-only app the
`api` module itself grants the function the eight user-administration calls the People screen needs
on the one pool; in `open` mode it grants none. Do not seed or create users in the stack, and do not
write a user-pool admin grant of your own: the module owns the only sanctioned one, and the floor
refuses any other. The first sign-in of an invited person is the
`auth-cognito` plugin's `new_password_required` step. The seed reads the passwords from the path
segment Albitor wrote into `env/<environment>.deploy.env` (`ALBITOR_APP_SECRETS_SEGMENT`), never from
the repository name, and the deploy receipt reports the pool, the client and the seed's status.
When the manifest declares `services.auth.groups`, the same seed adds both accounts to
`services.auth.admin_group` (default: the first group) and to no other group, and gives every
declared group an account of its own (`<role>@albitor-role.invalid`, that group alone), so a spec
signs in as one role through `auth.signInAs(role)`. The receipt's `seeded_roles` reports the roles
seeded. Never ask a person to add accounts to groups. Every fixture account is also added to the
reserved `platform-seeded` group, which the API exempts from a `signup_domains` list; never name an
app group that.
The API function can read the app's own secrets: the stack grants its role `ssm:GetParameter` and
`ssm:GetParameters` on `/albitor/apps/<segment>/secrets/*` (the same segment) and sets
`ALBITOR_SECRETS_PARAMETER_PREFIX` to that prefix. Read secrets through it (see the `api-go` skill);
never add an IAM policy or a `.tf` file of your own for it.
Inviting needs write access to the repository; `docs/inviting-people.md` is delivered at handover.
See the README.

## The site's Content-Security-Policy

The site is served with `default-src 'self'` and, among others, `img-src 'self' data:`,
`connect-src 'self'`, `font-src 'self'` and `object-src 'none'`. Scripts run by hash. Consequences
for a build and for the journeys that walk it:

- **No `blob:` image.** `URL.createObjectURL` for an image preview is blocked: the preview shows an
  uploaded image from the app's own served URL or a `data:` URL (`FileReader.readAsDataURL`).
- **No third-party image, font, script or fetch.** Serve it from the app's own origin.
- A journey that uploads an image asserts that the person sees it (the `img` is visible and loaded:
  `naturalWidth > 0`), which fails on a blocked source; do not weaken the check, change the source.

## Custom domains

`dns_mode = "none"` serves the CloudFront URL. `in_account` needs the parent zone in the same
account. `external_delegated` creates the child zone and certificate on the first apply and prints
`route53_nameservers`: delegate them, then set `domain_ready = true` and deploy again.

## The deploy

A push to main builds and tests, applies the Terraform under the deploy role named in
`infrastructure/aws/env/<environment>.deploy.env` (`preview`; `dev` in an app made before 0.15.0), syncs `web/build` to the site bucket and waits for the
CloudFront invalidation. The `env/` files are written by the platform when the repository is bound
to an account; never write them. A deploy that fails at "resolve the deploy identity" means the
repository is not bound yet.
