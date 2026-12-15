#!/usr/bin/env bash
set -euo pipefail

routes="$1"
work="out/test-docsite"
rm -rf "$work"
mkdir -p "$work"
go build -o "$work/docsgen" ./cmd/docsgen
failed=0

new_case() {
  local dir="$work/$1"
  mkdir -p "$dir"
  cp -R site "$dir/site"
  cp "$routes" "$dir/routes.yaml"
  cp openapi/kura.v1.yaml "$dir/kura.v1.yaml"
  sed -e "s|^    spec: openapi/kura.v1.yaml$|    spec: $dir/kura.v1.yaml|" -e "s|^site: .*|site: $dir/site|" public.yaml >"$dir/public.yaml"
  echo "$dir"
}

regenerate() {
  "$work/docsgen" generate -config "$1/public.yaml" >/dev/null
}

expect_rejection() {
  local name="$1" want="$2" dir="$work/$1" output
  if output="$("$work/docsgen" check -config "$dir/public.yaml" -routes "$dir/routes.yaml" 2>&1)"; then
    echo "FAIL $name: docsgen check accepted it"
    failed=1
  elif ! grep -qF -- "$want" <<<"$output"; then
    echo "FAIL $name: expected \"$want\" in:"
    echo "$output"
    failed=1
  else
    echo "ok   $name: $(grep -m1 -F -- "$want" <<<"$output" | sed 's/^ *//')"
  fi
}

add_to_guide() {
  printf '\n%s\n' "$2" >>"$1/site/limites.mdx"
}

dir=$(new_case baseline)
if ! "$work/docsgen" check -config "$dir/public.yaml" -routes "$dir/routes.yaml" >/dev/null; then
  echo "FAIL baseline: the unchanged docs must pass"
  failed=1
fi

dir=$(new_case operation-without-guide)
sed -i.bak 's|(/referencia/holds/cancel-hold)|(/holds)|g' "$dir"/site/*.mdx && rm -f "$dir"/site/*.bak
expect_rejection operation-without-guide "operation cancelHold is not cited by any guide"

dir=$(new_case contract-new-operation)
python3 -I - "$dir/kura.v1.yaml" <<'PY'
import sys
path = sys.argv[1]
text = open(path).read()
marker = "  /v1/ledgers/{ledger_id}:\n"
op = marker + """    delete:
      tags: [ledgers]
      operationId: archiveLedger
      security: [{bearerAuth: ["ledger:ledgers:write"]}]
      summary: Archive a ledger
      responses:
        "204":
          description: Archived
"""
open(path, "w").write(text.replace(marker, op, 1))
PY
cp -R "$dir" "$work/contract-change-not-regenerated"
sed -i.bak "s|$dir|$work/contract-change-not-regenerated|g" "$work/contract-change-not-regenerated/public.yaml"
regenerate "$dir"
expect_rejection contract-new-operation "operation archiveLedger is not cited by any guide"
expect_rejection contract-new-operation "operation archiveLedger: page referencia/ledgers/archive-ledger is not in the docs.json navigation"
expect_rejection contract-new-operation "archiveLedger (DELETE /ledger/v1/ledgers/{ledger_id}) is in the docs but the edge does not route it"
expect_rejection contract-change-not-regenerated "openapi/kura.yaml is not what the bundle generates"

dir=$(new_case hand-edited-public-spec)
sed -i.bak 's/summary: Create a ledger$/summary: Create a ledger by hand/' "$dir/site/openapi/kura.yaml"
expect_rejection hand-edited-public-spec "openapi/kura.yaml is not what the bundle generates"

dir=$(new_case guide-links-missing-page)
add_to_guide "$dir" "Veja [arquivar](/referencia/ledgers/archive-ledger)."
expect_rejection guide-links-missing-page "limites.mdx links to /referencia/ledgers/archive-ledger, which does not exist"

dir=$(new_case invalid-guide-example)
add_to_guide "$dir" $'{/* op: createLedger request */}\n```json\n{"name": ""}\n```'
expect_rejection invalid-guide-example "limites.mdx: an example of createLedger request does not match the schema"

dir=$(new_case invalid-contract-example)
sed -i.bak 's/value: {name: Main ledger}/value: {name: ""}/' "$dir/kura.v1.yaml"
regenerate "$dir"
expect_rejection invalid-contract-example "contract example \"main\" of createLedger request does not match its schema"

dir=$(new_case host-not-allowed)
add_to_guide "$dir" "Veja https://intranet.example.org/painel."
expect_rejection host-not-allowed "host intranet.example.org is not in allowed_hosts"

dir=$(new_case ip-address)
add_to_guide "$dir" "O servidor fica em 10.20.30.40."
expect_rejection ip-address "IP address 10.20.30.40"

dir=$(new_case internal-term)
add_to_guide "$dir" "As leituras vão para o query-api."
expect_rejection internal-term "forbidden term \"query-api\""

dir=$(new_case internal-topic)
add_to_guide "$dir" "Assine o tópico kura.hold.v1."
expect_rejection internal-topic "forbidden pattern"

dir=$(new_case path-without-edge-prefix)
add_to_guide "$dir" "Chame \`GET /v1/ledgers\`."
expect_rejection path-without-edge-prefix "path without an edge prefix (/ledger)"

dir=$(new_case unescaped-dollar)
add_to_guide "$dir" "Custa R\$ 1,00 ou R\$ 2,00."
expect_rejection unescaped-dollar "unescaped \$ outside code"

dir=$(new_case edge-does-not-route)
sed -i.bak '/path: "\/v1\/ledgers", scope: ledger:ledgers:write/d' "$dir/routes.yaml"
expect_rejection edge-does-not-route "createLedger (POST /ledger/v1/ledgers) is in the docs but the edge does not route it"

dir=$(new_case edge-scope-differs)
sed -i.bak 's|path: "/v1/ledgers", scope: ledger:ledgers:write|path: "/v1/ledgers", scope: ledger:admin|' "$dir/routes.yaml"
expect_rejection edge-scope-differs "createLedger: the docs say scope ledger:ledgers:write, the edge asks for ledger:admin"

dir=$(new_case edge-prefix-differs)
sed -i.bak 's|^    prefix: /ledger$|    prefix: /books|' "$dir/routes.yaml"
expect_rejection edge-prefix-differs "module kura is served at /books, but public.yaml says /ledger"

exit "$failed"
