# AWS deploy target plugin (`deploy-byoa-aws`)

The `deploy-target@1` plugin for an app in the customer's own AWS account
(albitor-ltd/albitor#3174, ADR-0090 section 6), split from the starter's `infrastructure/` and
`.github/`. A schema-2 plugin: `.claude-plugin/plugin.json` declares what it provides and
contributes, and the platform composer renders it into a new app.

## What it ships

| Repository path in the app | Mode | What |
| --- | --- | --- |
| `infrastructure/aws/{main,variables,versions,backend,outputs}.tf` | starting point | The root: reads `albitor.yaml`, checks it, calls the modules |
| `infrastructure/aws/modules/{data,api,auth,user-requests,site,alarms}/` | starting point | The modules the root calls by local path, with the site's router function and the people-request handler |
| `infrastructure/aws/.terraform.lock.hcl` | starting point | Provider checksums for the pinned providers |
| `infrastructure/aws/terraform.tfvars` | example | Per-environment choices: DNS mode, domain, alarm address |
| `.github/workflows/ci.yml` | starting point (manifest mode `managed` until the platform admits example) | Build, test and Terraform checks; read-only |
| `.github/workflows/deploy.yml` | starting point (manifest mode `managed` until the platform admits example) | Build, test, apply, seed the platform accounts and ship under an OIDC-assumed role |
| `.github/workflows/destroy.yml` | starting point (manifest mode `managed` until the platform admits example) | Destroys one environment ("Delete app"): unblocks, `terraform destroy`, then a `destroy receipt`; manual dispatch only |
| `scripts/tf-unlock-stale.sh` | starting point | Clears a stale same-account state lock before init |
| `scripts/seed-platform-accounts.sh` | starting point | Seeds the demo, verifier and verifier-b accounts, and the owner when invite-only or when the app has an admin group, into the pool, from the deploy job |
| `infrastructure/aws/modules/user-requests` | starting point | A small function in the stack that applies the platform's invitations and owner recovery to the user pool (see "People requests") |
| `docs/inviting-people.md` | example, held for handover | Tells the owner how to add people and recover the owner; written into the repository at handover |

It contributes the `github-actions` and `terraform` entries of the held `dependabot.yml`. The
modules are seeded once, like the root, and the app owns them: no seeded file names a remote module
source. Their sources are under `templates/infrastructure/aws/modules/`; their tests stay in the
plugin, under `tests/modules/`, and are not seeded. Each new module file needs its own entry in
`plugin.json`'s `contributes.files`.

**An existing app** that still calls the modules at a release tag keeps working. To adopt the local
ones, copy `templates/infrastructure/aws/modules/` from 0.17.0 or later into
`infrastructure/aws/modules/`, set each `source` to `./modules/<name>`, and keep every module name,
resource name, `count` and `for_each` as it is. Read the plan before applying it: it should destroy
and replace nothing. Older releases' module files do not pass the platform's checks.

## Behaviour worth knowing

- **The site edge.** One response-headers policy of the module's own (HSTS, a same-origin
  Content-Security-Policy, frame DENY, nosniff, strict referrer) sits on the site and on `/api/*`.
  HSTS carries neither `includeSubDomains` nor `preload` unless `hsts_include_subdomains` or
  `hsts_preload` is set in `terraform.tfvars`: both commit hosts beyond this app and are the domain
  owner's call. There is no `custom_error_response`: `site.spa` is a viewer-request CloudFront
  Function on the site behaviour. Application routes serve the index, while `/api/...` and any path
  whose last segment has a dot pass through, so an unknown API path or a missing asset fails
  honestly instead of returning the shell. **A route whose last segment has a dot is therefore
  treated as a file**: `/users/jane.doe` reaches S3 and gets a 403. Keep dots out of the last
  segment of a client-side route (`/users/jane.doe/`, or an id in place of the name). Matching only
  known asset extensions was rejected: a real file with an unlisted extension would be rewritten to
  the shell.
- **Script hashes, not `'unsafe-inline'`.** The stack reads the HTML under `web/build` at plan time
  and admits its inline scripts by `sha256` hash, and refuses to plan a site whose build is absent
  rather than serve a CSP that blanks the app. A framework's inline bootstrap names its
  content-hashed chunks, so its hash changes every build, and the apply puts the new policy live
  before the bundle ships. The deploy workflow therefore copies the HTML the site bucket serves
  now into a temporary directory before the apply (`previous_web_build_dir`), and the stack hashes
  it the same way: the policy admits the live shell and the new one. It is what is served, not
  what an earlier plan expected, so a deploy that applied and failed to ship leaves the next one
  correct. A first deploy has no bucket and copies nothing; a bucket that cannot be read stops the
  deploy before the apply (the role needs `s3:ListBucket` and `s3:GetObject` on it). The browser
  only calls its own origin (the API and sign-in go through `/api/*`), so `connect-src` is
  `'self'`; the `content_security_policy` variable replaces the whole policy.
- **The header limit.** CloudFront caps the Content-Security-Policy at 1,783 characters, which is
  room for about 28 hashes. One bootstrap per build fits with ease; a prerendered multi-page build
  whose pages each inline a distinct bootstrap can run out. If the live shell's hashes would pass
  the limit, they are dropped and the policy carries the new build's alone (pages already open may
  blank until reloaded); if the new build's own hashes pass it, the plan is refused and nothing
  changes. Inline less, or set `content_security_policy`.

- **One source of truth.** The root decodes `albitor.yaml` at plan time; nothing is generated per
  app. It renders `site`, `http`, `services.tables`, `services.auth` and `config`, and refuses a manifest
  that needs more (`services.objects`, `schedules`), rather than deploying without it.
- **Runtime config.** A non-secret `config` entry (`key`, `value`) becomes an environment variable of
  the API function; a `secret: true` entry (no value) adds none, the function reads it from the
  secret store under `ALBITOR_SECRETS_PARAMETER_PREFIX`. The plan is refused for a non-secret key
  that Lambda, the adapter or the stack own (`AWS_*`, `PORT`, `AUTH_*`, the stack's own `ALBITOR_TABLE_*`, `ALBITOR_QUEUE_*`, `ALBITOR_LOCAL*` and `ALBITOR_SECRETS_PARAMETER_PREFIX`), that is not
  upper-case letters, digits and `_`, or that is declared twice. An app that calls an AI model
  declares `AI_MODEL` (or `AI_MODEL_<NEEDSLUG>` for several needs) here.
- **Amazon Bedrock is opt-in.** `bedrock_enabled = true` in `terraform.tfvars` makes the `api` module
  attach one policy to the function role: `bedrock:InvokeModel`, `InvokeModelWithResponseStream`,
  `Converse` and `ConverseStream` on foundation models and this account's inference profiles, no
  wildcard action. Default false.
- **The manifest is not trusted.** It is agent-written. Every value that steers a resource passes a
  variable `validation` in its module (names, key types, paths, hosts) and is used only as an
  attribute value, never spliced into a policy, script or command.
- **Pins are exact.** The root's `required_providers`, the lockfile, Terraform itself and every
  workflow action (a full commit SHA). The modules state minimum provider versions only, so a
  provider bump is made in the root alone.
- **No stored cloud key.** `deploy.yml` assumes the role in `env/<environment>.deploy.env` by OIDC.
  `id-token: write` is on the deploy job alone; triggers are `push` to main and `workflow_dispatch`
  (inputs `environment` and `ref`, as the platform dispatches it for a promotion). The `ship SPA`
  job runs after a green apply and ends with the `deploy-receipt` notice the platform reads: the
  app url, the commit, and for an app with sign-in the user pool id, the app client id and what the
  seed did (`seed_status`), which is how the platform knows which pool to sign in through.
  The platform writes the `env/` files and pins the role's trust to the repository and environment.
- **State** is the S3 backend with native locking; the bucket and key come from
  `env/<environment>.s3.tfbackend` at `init`.
- Deletion protection is on for every table and for the user pool.
- **`services.auth`** renders one Cognito user pool (the email address is the username), one public
  app client (`USER_PASSWORD_AUTH` and refresh, no secret, `PreventUserExistenceErrors` on, which
  the `auth-cognito` plugin requires), usernames case-insensitive, and one group per `groups`
  entry. `sign_up: invite_only` (the default) refuses public sign-up and sends **no auth email**:
  nothing is auto-verified and account recovery is admin-only (an in-place pool update, never a
  replacement). The deploy seeds the platform accounts and the owner, and the owner adds everyone
  else from the app's People screen (below), so the pool is never one nobody can sign in to. `open`
  lets anyone register and confirm by email, exactly as before. `posture` and `public_routes` change nothing in the pool; they are handed to the function (below).
  The function
  is handed `AUTH_USER_POOL_ID`, `AUTH_CLIENT_ID`, `AUTH_SIGN_UP` (the mode), `AUTH_SIGNUP_DOMAINS` (`services.auth.signup_domains`, comma-joined, empty means no limit) and `AUTH_ADMIN_GROUP`,
  `AUTH_POSTURE` and, with `posture: public`, `AUTH_PUBLIC_ROUTES` (`services.auth.public_routes` as
  written, comma-joined) and `AUTH_PUBLIC_BODY_MAX` (`16384`, bytes)
  (Lambda supplies `AWS_REGION`) and the root
  outputs both ids as `auth_user_pool_id` and `auth_client_id`. Mail goes through Cognito's default
  sender, which has a daily cap. Only `provider: cognito` is accepted; the module refuses the rest.

## Who can sign in: the seeded accounts and the invite

The pool's app client cannot write `email_verified` (its `write_attributes` is `email` in `open`, `name`
in `invite_only`), and in `open` an address change must be confirmed by a mailed code before it takes
effect (`attributes_require_verification_before_update`), so the address in a token is one the pool
has verified. The `auth-cognito` API holds a `signup_domains` list to that claim. The fixture accounts
below are also added to the reserved pool group `platform-seeded`, which the API exempts from the list
instead of exempting their `.invalid` addresses. An administrator-created account (the invite, the seed)
is created with `email_verified=true`.

**Seeded on every `preview` deploy** (`dev` in an app made before 0.15.0) (Albitor's ADR-0071),
after the apply and before the bundle ships,
under the deploy role: `demo@albitor-demo.invalid`, the owner's account for trying the app, and
`verifier@albitor-verify.invalid`, which Albitor's checks sign in with. Each is created confirmed with
a permanent password and no email. The passwords are Albitor's: it mints them and writes them to the
app's own secret store (`/albitor/apps/<segment>/secrets/ALBITOR_DEMO_ACCOUNT_PASSWORD` and
`ALBITOR_VERIFIER_ACCOUNT_PASSWORD`), where the deploy role reads them. `<segment>` is the app's slug,
which Albitor writes into `env/<environment>.deploy.env` as `ALBITOR_APP_SECRETS_SEGMENT`: it is not
the repository name, so the seed never guesses it. Without that line the seed fails the deploy
(`seed_status=failed:no_secrets_segment`) rather than skipping. The same segment scopes the API
function's read of the app's own secrets: `deploy.yml` passes it to the stack as
`TF_VAR_secrets_segment`, and the `api` module grants its role `ssm:GetParameter` and
`ssm:GetParameters` on `/albitor/apps/<segment>/secrets/*` and sets the function's
`ALBITOR_SECRETS_PARAMETER_PREFIX` to that prefix. The platform seals them with the AWS-managed SSM
key, so no `kms:Decrypt` is granted (the module's optional `secrets_kms_key_arn` adds one for a
customer-managed key). No segment, no grant, and the deploy warns. Nothing here is in the app's
Terraform or its function: the seed's admin calls run under the deploy role (the function's own
user-pool grant is the invite-only module policy below). An app with no `services.auth` seeds
nothing. A promotion to another environment seeds nothing, so a known account
never reaches a place real users depend on. A missing parameter is a warning annotation naming it,
not a failure, and the receipt says so (`seed_status=skipped_unprovisioned:<accounts>`); any other
read failure fails the deploy.

**The owner and verifier-b.** The owner is seeded in an `invite_only` app, and in an `open` app that
has an admin group (the first sign-up never becomes an admin, so without the seed nobody manages an
open app with roles); an `open` app without one reports `owner_status=skipped_open`. The platform user
who started the build is the app's first person. The platform writes `ALBITOR_OWNER_EMAIL` and
`ALBITOR_OWNER_TEMP_PASSWORD` to the secret store and shows the password once; the seed creates the
owner with `MessageAction SUPPRESS`, `email_verified=true`, that temporary password (the account
sits in `FORCE_CHANGE_PASSWORD`) and puts them in the admin group and in every user-admin group. An
owner who exists never has a password they chose touched, so a redeploy cannot reset one, with one
exception: in `open` mode the password of an unconfirmed sign-up at the owner's address is replaced,
because nobody has proved they own the address. There the seed reads the account with
`admin-get-user`: `CONFIRMED` and `RESET_REQUIRED` accounts only get the groups;
`FORCE_CHANGE_PASSWORD` ones also have the address marked verified; an `UNCONFIRMED` one has its
password replaced with the owner's temporary one and gets the groups only if it then reads
`FORCE_CHANGE_PASSWORD`, otherwise a warning and `owner_status=absent`; any other state gets a
warning and no group. The deploy role needs `cognito-idp:AdminGetUser` for those reads (without it
the deploy warns and leaves the groups alone, `owner_status=absent`) and
`cognito-idp:AdminUpdateUserAttributes` to mark the address verified (without it only a warning).
Missing parameters are a warning and `owner_status=absent`, never a failure. `owner_status`
(`seeded|exists|absent|skipped_open`) is a separate output and a separate, additive key on the
receipt; `seed_status` keeps its values.
`verifier-b@albitor-verify.invalid` is a second verifier (`ALBITOR_VERIFIER_B_ACCOUNT_PASSWORD`,
permanent password) for cross-account and other-role isolation checks; its absence is a warning
only. It is never an admin: it joins the lowest declared non-manage role (the last of `groups` that
is neither the admin nor a user-admin group), or no group when the app declares none, and claims
no role in `seeded_roles`. The demo, verifier and verifier-b accounts never join a user-admin
group of their own.

**People administration.** When `sign_up` is `invite_only`, people administration is a permission
any declared group can hold: `services.auth.user_admin_groups` (each one of `groups`; the compose
step defaults it to the role that manages people). The function is handed them comma-separated as
`AUTH_USER_ADMIN_GROUPS` (and the first as `AUTH_USER_ADMIN_GROUP`, for an app deployed before the
list), the People screen is for members of any, and the seed puts the owner in each. Cognito groups
here carry no role ARN, so none confers an AWS privilege. With none declared the `auth` module makes
its own group (`user_admin_group`, default `user-admins`) and that is the one. The root passes the `api` module
`user_admin_enabled` and the pool ARN, and the module attaches one inline policy to the function's
role: `cognito-idp:AdminCreateUser`, `AdminSetUserPassword`, `AdminDisableUser`, `AdminEnableUser`,
`ListUsers`, `AdminAddUserToGroup`, `AdminListGroupsForUser` and `AdminGetUser`, on that one pool
and nothing else (never `cognito-idp:*`). In `open` mode there is no policy and no group. The module
owns this grant; the tree must not add its own.

**Recovering the owner.** The owner asks the platform for recovery. It mints a fresh temporary
password, shows it once and writes a `recover_owner` request (see "People requests"); the stack's
`user-requests` function sets it as a temporary password on the owner's account and re-enables it
(the point of recovery: a locked-out sole admin). The owner runs nothing. The account is the one
named by `ALBITOR_OWNER_EMAIL` in the secret store, never an address in the request. It works in
both modes: a seeded owner who has not yet chosen a password cannot use Forgot your password, and
the temporary one expires after 7 days. With no such account it is refused.

**Roles.** `services.auth.admin_group` names the group the seed adds both accounts to (default the
first of `groups`; it must be one of them; an app with no groups has no roles and no admin). The
root outputs the resolved name as `auth_admin_group`, the seed runs `cognito-idp
admin-add-user-to-group` for the demo and verifier accounts (idempotent, that group only), and the
receipt carries `seeded_roles` (empty with no groups). The deploy role therefore needs
`cognito-idp:AdminAddUserToGroup` on the app's user pool.

**One account per role** (`auth@2`, albitor-ltd/albitor#3937). Beside the demo and verifier accounts the
seed gives every `services.auth.groups` entry an account of its own, `<role>@albitor-role.invalid`,
in that group and no other (the root outputs the list as `auth_groups`; the demo account is never
given the other groups). The password is `ALBITOR_ROLE_<ROLE>_ACCOUNT_PASSWORD` in the app's secret
store (the role upper-cased, hyphens as underscores), written by Albitor like the other two. A role
whose parameter is missing is a warning and is left out of `seeded_roles`; it never fails the
deploy and never changes `seed_status`. `seeded_roles` lists the admin group (both platform accounts
seeded into it) and every role whose own account was seeded. The `auth@2` plugins' `signInAs(role)`
signs in as these accounts.

**Adding people.** The owner adds people from the platform (an `invite` request, see "People
requests"), or from the app's own People screen in an invite-only app, which shows a temporary
password once and sends no email. In an invite-only app the request carries a temporary password the
platform shows the inviter once and the pool sends no email; in an `open` app the pool emails the
person its own invitation. At first sign-in the app asks them to choose their own password (the
`auth-cognito` plugin answers the `NEW_PASSWORD_REQUIRED` challenge), so no one else ever knows it.
Inviting someone who already has an account changes nothing. The temporary password is valid for 7
days. The handover delivers `docs/inviting-people.md`, which says all of this to the owner.

**People requests.** The platform holds no deploy identity and no user-pool call in this account. It
writes one request through the secret-provision role the account owner granted (`ssm:PutParameter`
under `/albitor/apps/<segment>/secrets/`), and the `user-requests` module applies it. Applying
needs an app with a user pool and a secrets segment; an existing app picks the function up on its
next deploy (the deploy role needs to manage EventBridge rules, Lambda functions and IAM roles, as
it already does for the rest of the stack).

The contract, version 1:

- **Request.** A `SecureString` named `<secrets prefix>ALBITOR_USER_REQUEST_<environment>_<id>`:
  `<environment>` is this stack's `var.environment` (2 to 9 lower-case letters and digits) and
  `<id>` 32 lower-case hex characters. Value, JSON:
  `{"v":1,"kind":"invite"|"recover_owner","environment":"preview","requested_at":"<RFC 3339 UTC>",`
  `"email":"<invite only>","group":"<optional, invite only>","temporary_password":"<see below>"}`.
  `invite` in an invite-only app carries `temporary_password` (the user is created with the pool's
  message suppressed); in an `open` app it carries none and the pool emails the person.
  `recover_owner` carries `temporary_password` and nothing else. `group` must be one the app
  declares (or the people-admin group); the reserved seeded group is refused.
- **Trigger.** An EventBridge rule on Parameter Store `Create`/`Update` of that environment's name
  prefix starts the function (the function's own delete does not). Delivery is at least once: a
  redelivered event finds the request gone and does nothing.
- **TTL.** 15 minutes (`request_ttl_seconds`): a request is refused when `requested_at` or the
  parameter's own modification time is older, so a write the platform retried late is never applied.
- **Outcome.** Whatever happens, the function deletes the request (it may hold a password) and
  writes a `String` result `<secrets prefix>ALBITOR_USER_RESULT_<environment>_<id>`:
  `{"status":"ok"|"refused"|"failed","outcome"|"reason":...,"at":...}`, with no address and no
  password. `outcome` is `invited`, `exists` (the person already had an account, nothing changed) or
  `recovered`. The platform's grant is write-only, so it does not read results: it reports
  "requested", and the person appears on the app's People screen. Extending the grant with
  `ssm:GetParameter` on `ALBITOR_USER_RESULT_*` would let it report the outcome; it does not today.
- **Permissions.** The function may read and delete this environment's request parameters, read the
  owner's address parameter, write result parameters, and call `AdminCreateUser`,
  `AdminAddUserToGroup`, `AdminSetUserPassword` and `AdminEnableUser` on the one pool. Nothing else.

**Destroying an environment.** `destroy.yml` is the "Delete app" path and runs on `workflow_dispatch`
from the default branch only (no push, pull request or schedule trigger), with the inputs
`environment` (required) and `ref` (optional, as in `deploy.yml`). It assumes the same per-environment
OIDC deploy role, `id-token: write` on the one destroy job, and shares `deploy.yml`'s concurrency
group (`deploy-<environment>`, never cancelled), so it queues behind a running deploy. It inits from
`env/<environment>.s3.tfbackend`, then unblocks what Terraform cannot delete itself, reading every
name from the state: it deletes all object versions and delete markers in the site bucket, sets
`--no-deletion-protection-enabled` on each DynamoDB table and `--deletion-protection INACTIVE` on the
user pool; then it runs `terraform destroy`. A thing already gone is skipped, so a retry works. The
deploy role therefore needs, beyond what a deploy needs, `s3:ListBucketVersions` and
`s3:DeleteObjectVersion` on the site bucket, `dynamodb:UpdateTable` and `dynamodb:DescribeTable` on the
tables, `cognito-idp:UpdateUserPool` and `cognito-idp:DescribeUserPool` on the pool, and the delete
actions for every resource the stack makes. The job `destroy receipt` runs only after a green
destroy and prints `::notice title=destroy-receipt::{"environment":"..","commit":"..","state":"destroyed"}`;
the platform reads that job alone, so do not rename it. The receipt follows a check that
`terraform state list` is empty. `ref` must be empty or a full sha that is an ancestor of the default
branch head, checked before any repository code runs.

Two things to know. The deploy role's trust can be pinned per account to specific workflow files
(`cicd_job_workflow_refs` in albitor-aws-baselining): an account pinned to `deploy.yml` refuses
`destroy.yml`'s token, so `destroy.yml` must be added there. And a destroy waiting in the
`deploy-<environment>` group can be replaced by a newer queued deploy (GitHub keeps one pending run
per group); that fails safe, since nothing is destroyed and the platform sees no receipt.

## Verification

`scripts/verify-deploy-byoa-aws.sh` (run by CI) format-checks the Terraform, runs each module's
`terraform test` and the root's tests against manifest fixtures, all with the AWS provider mocked:
no account, no credential. `--composed <dir>` does the same over a tree the composer wrote
(`scripts/compose-check.sh` passes one). `tests/compose` runs the real parser, composer, the
deploy-target@1 conformance suite and the workflow lint over this plugin.

## Not in this plugin

Previews, promotion between environments, schedules and object stores are not
rendered yet; the stack refuses the manifest blocks at plan time.
