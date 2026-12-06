#!/usr/bin/env bash
# Lint every composed starter tree the way a build's floor does (albitor#5614): a seeded template
# that fails the floor's lint stalls a build on a freshly seeded trunk, before any example is
# written onto it.
#
#   check-seeded-lint.sh <albitor checkout> [<dir of composed trees>]
#
# With no second argument the trees are composed first (compose-check.sh --seeded-lint-only); with
# one, it is the temporary directory compose-check.sh has already filled (app online offline kit ...).
#
# The lint is the runner's own gate script, not a copy of it: app/runner/gates/lint.sh from the
# checkout, with the recorder preamble spliced in as renderGateScript does. With no root `just
# lint` in a composed tree it runs golangci-lint (the runner image's pinned version, default
# config: errcheck, govet, ineffassign, staticcheck, unused) per Go module and `npm run lint` per
# package.json that defines it. The runner's tree-level verify also vets and type-checks, so each
# tree additionally gets `go vet` per Go module and `npm run check` (svelte-check) in web/.
# Needs golangci-lint, go, node >= 22.17 and npm; fails (never skips) when one is missing.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
albitor="${1:?usage: check-seeded-lint.sh <albitor checkout> [<composed trees dir>]}"
trees="${2:-}"
if [[ -z "$trees" ]]; then
  exec "$root/scripts/compose-check.sh" --seeded-lint-only "$albitor"
fi
gate="$albitor/app/runner/gates/lint.sh"
recorder="$albitor/app/runner/gates/gate_result_recorder.sh"
[[ -f "$gate" && -f "$recorder" ]] || { echo "no runner gate scripts under $albitor/app/runner/gates" >&2; exit 2; }
for tool in golangci-lint go node npm; do
  command -v "$tool" >/dev/null || { echo "$tool is required to lint the seeded trees" >&2; exit 2; }
done

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
# renderGateScript: splice the recorder over its token and drop the lint-bash-only lines.
awk -v rec="$recorder" '
  /^# @@gateResultRecorder@@$/ { while ((getline line < rec) > 0) if (line !~ /\(lint-bash only; stripped before the script is written\)/) print line; next }
  /\(lint-bash only; stripped before the script is written\)/ { next }
  { print }' "$gate" >"$work/lint.sh"

install_web() {
  if [[ "$(npm --version | cut -d. -f1)" -ge 11 ]]; then
    npm install --no-audit --no-fund
  else
    npx --yes npm@11.21.0 install --no-audit --no-fund
  fi
}

status=0
# Coverage: every plugin that seeds Go must be in at least one composed tree, or its templates
# would go unlinted without a word.
for plugin in "$root"/plugins/*; do
  seeded="$(find "$plugin/templates" -name '*.go' -print -quit 2>/dev/null || true)"
  [[ -n "$seeded" ]] || continue
  rel="${seeded#"$plugin"/templates/}"
  found=0
  for tree in "$trees"/*/; do [[ -f "$tree/$rel" ]] && found=1; done
  if [[ $found -eq 0 ]]; then
    echo "seeded-lint: $(basename "$plugin") seeds Go ($rel) that no composed tree holds: add it to a tests/compose tree" >&2
    status=1
  fi
done
for dir in app online offline kit kit-carbon kit-gds auth auth-carbon auth-gds auth-hosted auth-hosted-carbon auth-hosted-gds byoa hosted; do
  tree="$trees/$dir"
  [[ -d "$tree" ]] || { echo "seeded-lint: composed tree $dir is missing" >&2; status=1; continue; }
  echo "seeded-lint: $dir"
  if [[ -f "$tree/web/package.json" ]]; then
    export IBM_TELEMETRY_DISABLED=true
    (cd "$tree/web" && install_web >"$work/npm.log" 2>&1) || { cat "$work/npm.log" >&2; echo "seeded-lint: $dir: npm install failed" >&2; status=1; continue; }
  fi
  # The floor's lint, over the whole tree. Exit 2 is a blocking finding.
  : >"$work/results.jsonl"
  # GOWORK=off: the trees sit under compose-check's throwaway go.work, which a build's tree lacks.
  if ! GOWORK=off ALBITOR_GATE_ROOT="$tree" ALBITOR_GATE_RESULTS="$work/results.jsonl" bash "$work/lint.sh" >"$work/out.log" 2>&1; then
    cat "$work/out.log" >&2; echo "seeded-lint: $dir: the floor lint fails" >&2; status=1
  elif ! grep -q '"result":"pass"' "$work/results.jsonl" &&
    { [[ -n "$(find "$tree" -name go.mod -not -path '*/node_modules/*' -print -quit)" ]] ||
      grep -qE '"lint"[[:space:]]*:' "$tree/web/package.json" 2>/dev/null; }; then
    # A tree with Go or a lint script must lint; a web tree with no lint script is the floor's own gap.
    cat "$work/out.log" >&2; echo "seeded-lint: $dir: the floor lint did not run a linter" >&2; status=1
  fi
  while IFS= read -r mod; do
    mod="$(dirname "$mod")"
    (cd "$mod" && GOWORK=off go vet ./...) || { echo "seeded-lint: $dir: go vet fails in ${mod#"$tree"/}" >&2; status=1; }
  done < <(find "$tree" -name go.mod -not -path '*/node_modules/*')
  if [[ -f "$tree/web/package.json" ]] && grep -qE '"check"[[:space:]]*:' "$tree/web/package.json"; then
    (cd "$tree/web" && npm run --silent check) || { echo "seeded-lint: $dir: npm run check fails" >&2; status=1; }
  fi
done
exit $status
