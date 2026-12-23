#!/usr/bin/env bash
# Format-check, validate and test the deploy-byoa-aws plugin's Terraform with no AWS account: the
# AWS provider is mocked (terraform test), so nothing is created and no credential is read.
#
#   verify-deploy-byoa-aws.sh [--composed <dir>]
#
# The root and its modules are seeded into apps from templates/infrastructure/aws; the module tests
# stay in the plugin, under tests/modules/<name>, and each runs over a scratch copy of its module.
# The root, modules and all, is copied to a scratch directory, validated and run against the
# manifest fixtures in tests/root.
#
# --composed <dir> also validates and plans the root of a composed tree (the output of
# tests/compose, COMPOSE_OUT_BYOA): the real albitor.yaml the composer wrote, read by the composed
# stack and its composed modules. It runs the "composed" test only.
#
# Needs terraform >= 1.12 and network access to the Terraform registry for the provider plugins.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
plugin="$root/plugins/deploy-byoa-aws"
composed=""
case "${1:-}" in
  "") ;;
  --composed) composed="$(cd "${2:?--composed needs a directory}" && pwd)" ;;
  *) echo "usage: $0 [--composed <dir>]" >&2; exit 2 ;;
esac
command -v terraform >/dev/null || { echo "terraform is required" >&2; exit 2; }

echo "== internal references in what the plugin renders"
"$root/scripts/check-internal-references.sh" "$plugin"
"$root/scripts/test-check-internal-references.sh"

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

# terraform's plugin cache keeps repeated inits fast and offline-tolerant.
export TF_PLUGIN_CACHE_DIR="${TF_PLUGIN_CACHE_DIR:-$work/plugin-cache}"
mkdir -p "$TF_PLUGIN_CACHE_DIR"
export TF_IN_AUTOMATION=1

echo "== terraform fmt"
terraform fmt -check -recursive "$plugin/templates/infrastructure/aws" "$plugin/tests"

echo "== user-requests handler"
python3 -I -B -m unittest discover -s "$plugin/tests/modules/user-requests" -p 'test_*.py'

modules="$plugin/templates/infrastructure/aws/modules"
for dir in "$modules"/*/; do
  name="$(basename "$dir")"
  echo "== module $name"
  scratch="$work/modules/$name"
  mkdir -p "$scratch"
  cp -R "$dir/." "$scratch/"
  mkdir -p "$scratch/tests"
  cp "$plugin/tests/modules/$name/"*.tftest.hcl "$scratch/tests/"
  # A module states minimum provider versions; test it on the versions the root locks.
  cp "$plugin/templates/infrastructure/aws/.terraform.lock.hcl" "$scratch/"
  (
    cd "$scratch"
    terraform init -backend=false -input=false >/dev/null
    # No terraform validate here: the site module declares a provider alias it is handed by its
    # caller, so it cannot validate alone. Its tests plan it, and the root's validate covers it.
    terraform test
  )
done

# lay_root <root dir> <dest>: a copy of a stack, its modules included, with no backend.
lay_root() {
  local src="$1" dest="$2"
  mkdir -p "$dest"
  cp -R "$src/." "$dest/"
  # The backend is configured by the pipeline at init; there is none to reach here.
  rm -f "$dest/backend.tf"
  if grep -rq 'git::' "$dest" --include='*.tf'; then
    echo "error: the stack names a remote module source" >&2
    exit 1
  fi
}

if [[ -z "$composed" ]]; then
  echo "== root against the manifest fixtures"
  scratch="$work/root/infrastructure/aws"
  lay_root "$plugin/templates/infrastructure/aws" "$scratch"
  cp -R "$plugin/tests/root/." "$scratch/"
  # Fixtures are tests/root/fixtures; the test file sits beside them.
  rm -f "$scratch/terraform.tfvars"
  (
    cd "$scratch"
    terraform init -backend=false -input=false >/dev/null
    terraform validate
    terraform test -filter=root.tftest.hcl
  )
else
  echo "== composed tree: $composed"
  scratch="$work/composed"
  mkdir -p "$scratch"
  cp "$composed/albitor.yaml" "$scratch/albitor.yaml"
  # The composed tree's own stack, so a module file the manifest forgot to contribute fails here.
  lay_root "$composed/infrastructure/aws" "$scratch/infrastructure/aws"
  mkdir -p "$scratch/infrastructure/aws/tests"
  cp "$plugin/tests/root/composed.tftest.hcl" "$scratch/infrastructure/aws/tests/composed.tftest.hcl"
  # The stack hashes the built shell's inline scripts; a composed tree has no build, so stand one in.
  mkdir -p "$scratch/infrastructure/aws/tests/web"
  cp -R "$plugin/tests/root/fixtures/web/build" "$scratch/infrastructure/aws/tests/web/build"
  (
    cd "$scratch/infrastructure/aws"
    terraform init -backend=false -input=false >/dev/null
    terraform validate
    terraform test
  )
fi

echo "deploy-byoa-aws terraform verified"
