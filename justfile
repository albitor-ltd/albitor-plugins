# Local merge gate: `just ci` is the only gate; there is no hosted CI workflow (#98). Needs
# shellcheck, jq, go, terraform and Docker (data-dynamodb starts amazon/dynamodb-local). Needs
# network for Go modules, the Terraform registry and the dynamodb-local image.

default:
    @just --list

ci: manifests catalogue lint api-go data-dynamodb auth deploy-byoa-aws deploy-hosted object-s3

manifests:
    scripts/validate-plugins.sh
    scripts/check-runner-playwright.sh
    scripts/check-openapi-variants.sh
    scripts/check-kit-fixtures.sh plugins
    scripts/check-type-scale.sh
    scripts/test-catalogue-guards.sh
    scripts/validate-preview-tokens.sh
    scripts/test-preview-tokens.sh
    scripts/check-release-paths.sh
    scripts/test-check-release-paths.sh
    scripts/validate-fonts.sh
    scripts/test-fonts.sh
    scripts/check-all-internal-references.sh
    scripts/test-check-internal-references.sh
    scripts/check-auth-cognito-signin.sh

catalogue: catalogue-check catalogue-legacy

catalogue-check:
    scripts/build-catalogue.sh --check

catalogue-legacy:
    #!/usr/bin/env bash
    set -euo pipefail
    out="$(mktemp)"; trap 'rm -f "$out"' EXIT
    scripts/build-catalogue.sh --mode legacy --out "$out"
    jq -e '.plugins | length > 0' "$out"

lint:
    find scripts plugins -name '*.sh' -print0 | xargs -0 shellcheck
    find . -name '*.json' -not -path './.git/*' -print0 | xargs -0 -n1 jq -e . >/dev/null

api-go:
    scripts/verify-api-go.sh

data-dynamodb:
    scripts/verify-data-dynamodb.sh

auth:
    scripts/verify-auth.sh auth-cognito
    scripts/verify-auth.sh auth-none
    scripts/verify-auth.sh auth-hosted

deploy-byoa-aws:
    scripts/verify-deploy-byoa-aws.sh

deploy-hosted:
    scripts/verify-deploy-hosted.sh

object-s3:
    scripts/verify-object-s3.sh

# Not part of `ci`, but REQUIRED before merging a change to plugin templates, manifests or the
# composer contract: needs a checkout of the private albitor-ltd/albitor repo (app/core) and
# Node >= 22.17 plus npm (and Playwright with --journeys), which this gate does not require.
# Usage: just compose ~/albitor/albitor
compose albitor:
    scripts/compose-check.sh --build {{albitor}}

# Not part of `ci`: lint every composed starter tree with the build floor's own lint gate (needs an
# albitor checkout, golangci-lint, go, Node >= 22.17). `just compose` runs it too.
# Usage: just seeded-lint ~/albitor/albitor
seeded-lint albitor:
    scripts/check-seeded-lint.sh {{albitor}}

# Compose the default shells, build them and boot each locally under Playwright (the journeys),
# with no GitHub Actions. Same prerequisites as `compose`, plus Chromium (npx playwright install).
# Usage: just compose-journeys ~/albitor/albitor
compose-journeys albitor:
    scripts/compose-check.sh --build --journeys {{albitor}}

# Not part of `ci` (needs an albitor checkout, and fontTools from the network once): cut the
# Look-step font previews (ADR-0107 section 3) into the checkout's web/static/fonts/looks/.
# Usage: just font-previews ~/albitor/albitor
font-previews albitor:
    scripts/subset-previews.sh {{albitor}}

# The drift test: the previews checked into that checkout reproduce from these plugins.
# Usage: just font-previews-check ~/albitor/albitor
font-previews-check albitor:
    scripts/check-font-previews.sh {{albitor}}

# Prove the drift test fails on a tampered plugin file, a missing or stale preview and a kept RFN.
font-previews-test:
    scripts/test-font-previews.sh
