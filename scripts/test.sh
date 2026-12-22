#!/usr/bin/env bash
# shellcheck disable=SC2016 # backticks in expected text are markdown
# Tests build-nav.sh and check.sh on a copy of this repository with fixture services built from testdata/v1.yaml.
# VACUUM and VACUUM_RULESET come from the environment (make test).
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
: "${VACUUM:?}" "${VACUUM_RULESET:?}"
export VACUUM VACUUM_RULESET
failures=0

check() {
  local name=$1 want=$2
  shift 2
  local got status=0
  got=$("$@" 2>&1) || status=$?
  if [ "$want" = ok ] && [ "$status" -ne 0 ]; then
    echo "FAIL ${name}: exit ${status}"
    printf '%s\n' "$got" | awk '{print "    " $0}'
    failures=$((failures + 1))
  elif [ "$want" != ok ] && { [ "$status" -eq 0 ] || ! grep -q -- "$want" <<<"$got"; }; then
    echo "FAIL ${name}: want failure with '${want}', exit ${status}"
    printf '%s\n' "$got" | awk '{print "    " $0}'
    failures=$((failures + 1))
  else
    echo "ok   ${name}"
  fi
}

expect() {
  local name=$1
  shift
  if "$@"; then echo "ok   ${name}"; else echo "FAIL ${name}"; failures=$((failures + 1)); fi
}

docs="$work/docs"
mkdir -p "$docs"
cp -R "$root/scripts" "$root/docs.base.json" "$docs/"
rm -rf "$docs/services"

add_service() {
  local name=$1 prefix=$2 spec=$3
  mkdir -p "$docs/services/$name"
  cp "$spec" "$docs/services/$name/openapi.yaml"
  printf 'name: %s\ntitle: %s\nroute_prefix: %s\nversion: 1.0.0\nsource: kumi-blocks/%s@0000000\n' "$name" "$name" "$prefix" "$name" \
    >"$docs/services/$name/service.yaml"
  printf -- '---\ntitle: "Changelog"\ndescription: "Mudanças."\n---\n' >"$docs/services/$name/changelog.mdx"
}
nav() { (cd "$docs" && ./scripts/build-nav.sh >/dev/null); }

v1="$root/testdata/v1.yaml"
add_service exemplo /exemplo "$v1"
nav
check "docs check passes" ok "$docs/scripts/check.sh"
expect "base tabs come first and are kept" test "$(jq -r '.navigation.tabs[0].tab' "$docs/docs.json")" = "$(jq -r '.navigation.tabs[0].tab' "$docs/docs.base.json")"
expect "service tab is appended" test "$(jq -r '.navigation.tabs[-1].groups[0].openapi' "$docs/docs.json")" = services/exemplo/openapi.yaml
expect "service tab has the errors page" test "$(jq -r '.navigation.tabs[-1].groups[1].pages[1]' "$docs/docs.json")" = services/exemplo/errors
expect "erros is listed once, where the base puts it" test "$(jq '[.. | .pages? // empty | .[] | select(. == "erros")] | length' "$docs/docs.json")" = 1
expect "errors page lists the codes of each route" grep -q '| `POST /v1/transfers` | `EXEMPLO-0001`, `EXEMPLO-0002`, `KUMI-0001`' "$docs/services/exemplo/errors.mdx"
expect "catalog page lists every code" grep -q '| `EXEMPLO-0001` | 422 | Insufficient funds | exemplo |' "$docs/erros.mdx"

expect "access page says when no contract declares callers" grep -q '^Nenhum contrato publicado diz ainda' "$docs/acessos.mdx"
cp "$docs/services/exemplo/openapi.yaml" "$work/without-callers.yaml"
yq -i '.["x-kumi-scopes"] = {"module": "exemplo", "scopes": [
  {"name": "exemplo:accounts:read", "description": "Read accounts", "label": {"en": "Accounts", "pt": "Contas"}, "callers": ["person", "app"], "tenant": "own"},
  {"name": "exemplo:tenants:apply", "description": "Apply {a} tenant", "label": {"en": "Tenants", "pt": "Tenants"}, "callers": ["service:kanri"], "tenant": "customers"}]}' "$docs/services/exemplo/openapi.yaml"
nav
expect "access page lists who calls each scope" grep -q '^| `exemplo:accounts:read` | Contas | Pessoa, App | O próprio | Não |$' "$docs/acessos.mdx"
expect "access page lists what Kumi does in a customer tenant" grep -q '^| Apply &#123;a&#125; tenant | Serviço Kanri | `exemplo:tenants:apply` |$' "$docs/acessos.mdx"
expect "access page lists which service calls which" grep -q '^| Kanri | Exemplo (exemplo) | `exemplo:tenants:apply` |$' "$docs/acessos.mdx"
cp "$work/without-callers.yaml" "$docs/services/exemplo/openapi.yaml"
nav

jq 'del(.navigation.tabs[0].groups[] | select(.pages | index("erros")))' "$root/docs.base.json" >"$docs/docs.base.json"
check "base without erros fails" "erros exactly once" env CHECK=1 "$docs/scripts/build-nav.sh"
cp "$root/docs.base.json" "$docs/docs.base.json"

spec="$docs/services/exemplo/openapi.yaml"
cp "$spec" "$work/published.yaml"
yq -i '.servers[].url |= sub("/exemplo$"; "") | .paths |= with_entries(.key = "/exemplo" + .key)' "$spec"
nav
check "route prefix in the paths passes" ok "$docs/scripts/check.sh"
yq -i '.servers[].url += "/exemplo"' "$spec"
check "route prefix twice fails" "exactly once" "$docs/scripts/check.sh"
yq -i '.servers[].url |= sub("/exemplo$"; "") | .paths |= with_entries(.key |= sub("^/exemplo"; ""))' "$spec"
nav
check "route without the prefix fails" "exactly once" "$docs/scripts/check.sh"
cp "$work/published.yaml" "$spec"
nav

yq '.servers[].url = "https://auth.kumi.dev" | (.paths[][] | select(has("operationId")) | .operationId) |= "raiz" + .' "$v1" >"$work/root.yaml"
add_service raiz / "$work/root.yaml"
nav
check "host-rooted service alone on its host passes" ok "$docs/scripts/check.sh"
yq -i '.servers[].url = "https://auth.kumi.dev/v1"' "$docs/services/raiz/openapi.yaml"
check "host-rooted service with a server path fails" "owns the root of its host" "$docs/scripts/check.sh"
yq -i '.servers[].url = "https://api.kumi.dev"' "$docs/services/raiz/openapi.yaml"
check "host-rooted service sharing a host fails" "must be alone on its host" "$docs/scripts/check.sh"
rm -rf "$docs/services/raiz"
nav

yq -i '.paths["/v1/transfers"].post["x-kumi-error-codes"] += ["EXEMPLO-0999"]' "$spec"
check "route code missing from the catalog fails" "missing from x-kumi-errors" "$docs/scripts/check.sh"
check "stale errors page fails" "errors.mdx is out of date" env CHECK=1 "$docs/scripts/build-nav.sh"
cp "$work/published.yaml" "$spec"
nav
cp -R "$docs/services/exemplo" "$docs/services/outro"
yq -i '.name = "outro"' "$docs/services/outro/service.yaml"
check "stale navigation fails" "out of date" env CHECK=1 "$docs/scripts/build-nav.sh"
nav
check "operationId repeated across services fails" "more than one service" "$docs/scripts/check.sh"
check "same prefix on the same host fails" "must be alone on its host" "$docs/scripts/check.sh"
yq -i '(.paths[][] | select(has("operationId")) | .operationId) |= "outro" + . | .servers[].url = "https://api.kumi.dev/outro"' "$docs/services/outro/openapi.yaml"
yq -i '.route_prefix = "/outro"' "$docs/services/outro/service.yaml"
yq -i '(.["x-kumi-errors"][] | select(.code == "KUMI-0002") | .status) = 410' "$docs/services/outro/openapi.yaml"
nav
check "same code with another status in another service fails" "different status or title" "$docs/scripts/check.sh"

if [ "$failures" -ne 0 ]; then
  echo "${failures} failure(s)"
  exit 1
fi
echo "all docs script tests passed"
