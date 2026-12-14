#!/usr/bin/env bash
set -euo pipefail

apidocs="$1"
root="$2"
work="out/test"
mkdir -p "$work"
failed=0
shadow="$(basename "$PWD")/testdata/shadow"
[ -d "$root/$shadow" ] || shadow=../testdata/shadow

expect_rejection() {
  local name="$1" manifest="$2" prefixes="$3" want="$4" output
  if output="$("$apidocs" bundle -manifest "$manifest" -prefixes "$prefixes" -root "$root" -out "$work/$name" 2>&1)"; then
    echo "FAIL $name: bundle accepted it"
    failed=1
  elif ! grep -q -- "$want" <<<"$output"; then
    echo "FAIL $name: expected \"$want\" in:"
    echo "$output"
    failed=1
  else
    echo "ok   $name: $(grep -m1 -- "$want" <<<"$output" | sed 's/^ *//')"
  fi
}

cp manifest.yaml "$work/duplicate-route.yaml"
cat >>"$work/duplicate-route.yaml" <<'YAML'
  - name: shadow
    service: core-shadow
    source: services/core-kura
    version: 0.1.0
    openapi:
      - api/openapi/kura-ledger.v1.yaml
YAML
expect_rejection duplicate-route "$work/duplicate-route.yaml" prefixes.yaml "route /v1/ledgers: declared by kura"
cp manifest.yaml "$work/duplicate-operation-id.yaml"
cat >>"$work/duplicate-operation-id.yaml" <<YAML
  - name: shadow
    service: core-shadow
    source: $shadow
    version: 0.1.0
    openapi:
      - api/openapi/shadow.v1.yaml
YAML
expect_rejection duplicate-operation-id "$work/duplicate-operation-id.yaml" prefixes.yaml "operationId createLedger: declared by kura"

cp manifest.yaml "$work/duplicate-prefix.yaml"
cat >>"$work/duplicate-prefix.yaml" <<'YAML'
  - name: shadow
    service: core-shadow
    source: services/core-kura
    version: 0.1.0
    errors: api/errors.yaml
YAML
expect_rejection duplicate-prefix "$work/duplicate-prefix.yaml" prefixes.yaml "prefix KURA already used"
expect_rejection prefix-of-another-owner "$work/duplicate-prefix.yaml" prefixes.yaml "prefix KURA is registered to kura, not to block shadow"

grep -v '^  KURA:' prefixes.yaml | grep -v 'owner: kura' | grep -v '@kumi/kura' | grep -v 'Kura ledger codes' >"$work/unregistered.yaml"
expect_rejection unregistered-prefix manifest.yaml "$work/unregistered.yaml" "prefix KURA of block kura is not registered"

if [ "$failed" -ne 0 ]; then
  exit 1
fi
echo "test-conflicts: every injected conflict was rejected"
