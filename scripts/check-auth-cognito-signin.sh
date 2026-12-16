#!/usr/bin/env bash
# The auth-cognito example sign-in route carries the first-password step the platform's
# invite-signin floor gate (albitor-ltd/albitor, app/runner/gates/invite_signin.sh) looks for in
# an invite-only app: the new_password_required challenge handled by newPassword, and the
# new-password-form, new-password-input and new-password-button test ids. The platform keeps a
# copy of this page as its fixture; if the tokens change here, change the gate with them.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
page="$root/plugins/auth-cognito/skills/auth-cognito/examples/web/src/routes/(auth)/sign-in/+page.svelte"
[[ -f "$page" ]] || { echo "FAIL: $page is missing" >&2; exit 1; }

for token in new_password_required newPassword \
  'data-testid="new-password-form"' 'data-testid="new-password-input"' 'data-testid="new-password-button"'; do
  if ! grep -F -e "$token" "$page" >/dev/null; then
    echo "FAIL: the auth-cognito example sign-in route no longer carries $token" >&2
    exit 1
  fi
done
echo "auth-cognito example sign-in route carries the first-password step"
