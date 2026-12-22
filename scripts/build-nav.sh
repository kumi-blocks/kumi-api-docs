#!/usr/bin/env bash
# shellcheck disable=SC2016 # backticks are markdown, not expansions
# Builds what is generated from services/: docs.json (docs.base.json, the hand-written navigation, plus one tab per
# service appended in name order; base tabs are never edited), the
# error table of each service (services/<name>/errors.mdx, codes per route from x-kumi-error-codes), the whole
# catalog (erros.mdx, from x-kumi-errors of every service) and who may call each scope (acessos.mdx, from
# x-kumi-scopes, with the words of scripts/kumi-access.json for what Kumi does in a customer's tenant). CHECK=1 only compares and fails when any is out of date.
set -euo pipefail
export LC_ALL=C

cd "$(dirname "$0")/.."
out_dir="$(mktemp -d)"
trap 'rm -rf "$out_dir"' EXIT
pairs=()

write_errors_page() {
  local name=$1 title=$2 spec="services/$1/openapi.yaml"
  {
    printf -- '---\ntitle: "Erros"\ndescription: "Códigos de erro de %s, por rota."\n---\n\n' "$title"
    echo 'Todo erro é `application/problem+json` (RFC 9457). Decida pelo `code`, nunca pelo `title`.'
    echo
    echo '| Rota | Códigos |'
    echo '|---|---|'
    yq -r '.paths | to_entries[] | .key as $p | .value | to_entries[]
      | select(.value | has("x-kumi-error-codes"))
      | "| `" + (.key | upcase) + " " + $p + "` | " + ([.value["x-kumi-error-codes"][] | "`" + . + "`"] | join(", ")) + " |"' "$spec" | sort
    echo
    echo '## Catálogo'
    echo
    echo '| Código | Status | Título |'
    echo '|---|---|---|'
    yq -r '.["x-kumi-errors"][] | "| `" + .code + "` | " + (.status | tostring) + " | " + .title + " |"' "$spec"
  } >"$out_dir/errors-$name.mdx"
  pairs+=("errors-$name.mdx:services/$name/errors.mdx")
}

# write_access_page reads a list of {service, title, console, scopes}. A contract without callers is named as such, never
# guessed (ADR 42, section 7).
write_access_page() {
  jq -r --slurpfile words scripts/kumi-access.json '
    def clean: gsub("&"; "&amp;") | gsub("<"; "&lt;") | gsub("\\{"; "&#123;") | gsub("\\}"; "&#125;") | gsub("\\|"; "\\|");
    def service: ltrimstr("service:") | (.[:1] | ascii_upcase) + .[1:];
    def caller: if . == "person" then "Pessoa" elif . == "app" then "App" elif . == "operator" then "Operador da Kumi"
      else "Serviço " + service end;
    def tenant: {own: "O próprio", customers: "O de um cliente", installation: "A instalação"}[.] // .;
    def mark($m): (.marks // []) | index($m) != null;
    def factor: if mark("fresh_mfa") then "Recente" elif mark("money") then "Sim, e token com DPoP" elif mark("step_up") then "Sim" else "Não" end;
    map(. + {declared: ([.scopes[] | select(.callers)] | length > 0)}) as $all
    | ($all | map(select(.declared))) as $services
    | [$services[] | . as $s | .scopes[] | . + {title: $s.title, service: $s.service}] as $scopes
    | (if ($services | length) == 0 then ["Nenhum contrato publicado diz ainda quem chama cada escopo."] else
      ($services[] | "", "### \(.title)", "",
        "| Escopo | Assunto | Quem chama | Em qual tenant | Segundo fator |", "|---|---|---|---|---|",
        (.scopes[] | "| `\(.name)` | \((.label.pt // .label.en // "") | clean) | \([.callers[] | caller] | join(", ")) | \(.tenant | tenant) | \(factor) |"))
      end | if type == "array" then .[] else . end),
    ($all | map(select(.declared | not) | .title) | select(length > 0)
      | "", "<Note>", "O contrato publicado ainda não diz quem chama cada escopo em: \(join(", ")).", "</Note>"),
    "", "## O que a Kumi faz no tenant de um cliente", "",
    "Nos contratos acima, estes são os únicos escopos que alcançam o tenant de outra organização. Nenhum app e nenhuma pessoa de um cliente pode ter um deles, e nenhum existe numa instalação própria (BYOC).",
    "", "| O quê | Quem | Escopo |", "|---|---|---|",
    ($scopes[] | select(.tenant == "customers") | "| \($words[0][.name] // .description | clean) | \([.callers[] | caller] | join(", ")) | `\(.name)` |"),
    "", "O que um operador muda fica gravado na trilha da Kumi e na do cliente, mesmo com o Kiroku desligado. No console, a página **Kumi\u0027s access** mostra esta lista e o que já foi feito.",
    "", "## Qual serviço chama qual", "",
    "Um serviço chama a API de outro com a identidade e a chave dele, e só nos escopos abaixo.",
    "", "| Quem chama | Quem responde | Para quê |", "|---|---|---|",
    ($scopes[] | . as $scope | .callers[] | select(startswith("service:")) | "| \(service) | \($scope.service | service) (\($scope.title)) | `\($scope.name)` |"),
    ($all[] | select(.console) | "| Mado (console) | \(.service | service) (\(.title)) | O login: a pessoa ainda não tem token, e o console prova quem ele é com a própria chave |"),
    "", "Depois do login, o console chama os serviços com o token da pessoa, e vale o que ela pode chamar."
  ' <<<"$1"
}

tabs='[]'
catalog='[]'
access='[]'
for meta in services/*/service.yaml; do
  [ -f "$meta" ] || continue
  dir="$(dirname "$meta")"
  name="$(yq -r '.name' "$meta")"
  title="$(yq -r '.title' "$meta")"
  if [ "$name" != "$(basename "$dir")" ]; then
    echo "build-nav: ${meta} names ${name}, but it is in ${dir}" >&2
    exit 1
  fi
  guides='[]'
  for g in "$dir"/guides/*.mdx; do
    [ -f "$g" ] || continue
    guides="$(jq -c --arg p "${g%.mdx}" '. + [$p]' <<<"$guides")"
  done
  has_errors="$(yq -r 'has("x-kumi-errors")' "$dir/openapi.yaml")"
  if [ "$has_errors" = true ]; then
    write_errors_page "$name" "$title"
    catalog="$(jq -c --arg svc "$name" --argjson errs "$(yq -o=json -I0 '.["x-kumi-errors"]' "$dir/openapi.yaml")" \
      '. + [$errs[] | . + {service: $svc}]' <<<"$catalog")"
  fi
  access="$(jq -c --arg service "$name" --arg title "$title" \
    --argjson scopes "$(yq -o=json -I0 '.["x-kumi-scopes"].scopes // []' "$dir/openapi.yaml")" \
    --argjson console "$(yq -o=json -I0 '[.paths[][] | select(.["x-kumi-open"].class == "console")] | length > 0' "$dir/openapi.yaml")" \
    'if ($scopes | length) > 0 then . + [{service: $service, title: $title, console: $console, scopes: $scopes}] else . end' <<<"$access")"
  tab="$(jq -n --arg title "$title" --arg dir "$dir" --argjson guides "$guides" --arg errors "$has_errors" '{
    tab: $title,
    groups: (
      (if ($guides | length) > 0 then [{group: "Guias", pages: $guides}] else [] end)
      + [{group: "Referência", openapi: ($dir + "/openapi.yaml")}]
      + [{group: "Mudanças e erros", pages: ([($dir + "/changelog")] + (if $errors == "true" then [($dir + "/errors")] else [] end))}]
    )
  }')"
  tabs="$(jq -c --argjson t "$tab" '. + [$t]' <<<"$tabs")"
done

{
  printf -- '---\ntitle: "Catálogo de erros"\ndescription: "Todos os códigos de erro da Kumi."\n---\n\n'
  echo 'Os códigos `KUMI-*` valem em todo serviço; os demais são de um produto. A página "Erros" de cada serviço mostra os códigos que cada rota pode devolver.'
  echo
  echo '| Código | Status | Título | Serviços |'
  echo '|---|---|---|---|'
  jq -r 'group_by(.code)[] | "| `" + .[0].code + "` | " + (.[0].status | tostring) + " | " + .[0].title + " | " + ([.[].service] | unique | join(", ")) + " |"' <<<"$catalog"
} >"$out_dir/erros.mdx"
pairs+=("erros.mdx:erros.mdx")

{
  printf -- '---\ntitle: "Quem pode chamar o quê"\ndescription: "Cada escopo da Kumi, quem pode chamar, em qual tenant, o que a Kumi faz no tenant de um cliente e qual serviço chama qual."\n---\n\n'
  echo 'Um pedido às APIs da Kumi leva um token, e o token diz três coisas: de qual organização (o tenant) ele é, quem está chamando e quais escopos ele tem. O serviço só atende quando as três servem à rota. Esta página sai dos mesmos contratos que os serviços usam para decidir.'
  echo
  echo '- **Pessoa**: alguém da organização, que entrou no console.'
  echo '- **App**: um sistema da organização, com `client_id` e segredo próprios.'
  echo '- **Operador da Kumi**: alguém da Kumi que opera a plataforma. No tenant da própria Kumi, ele também conta como pessoa.'
  echo '- **Serviço**: um serviço da Kumi, com a chave dele.'
  echo
  echo 'Em **segundo fator**, `Sim` pede a uma pessoa o segundo fator no login, a menos que a organização o tenha dispensado. `Recente` pede sempre, feito há até 10 minutos. Com DPoP, o token só vale junto com a chave de quem o pediu, seja pessoa ou app.'
  echo
  echo '## Escopo por escopo'
  write_access_page "$access"
} >"$out_dir/acessos.mdx"
pairs+=("acessos.mdx:acessos.mdx")

for page in erros acessos; do
  if [ "$(jq --arg page "$page" '[.. | .pages? // empty | .[] | select(. == $page)] | length' docs.base.json)" != 1 ]; then
    echo "build-nav: docs.base.json must list the generated page ${page} exactly once" >&2
    exit 1
  fi
done
jq --argjson tabs "$tabs" '.navigation.tabs += $tabs' docs.base.json >"$out_dir/docs.json"
pairs+=("docs.json:docs.json")

if [ "${CHECK:-}" = "1" ]; then
  status=0
  for pair in "${pairs[@]}"; do
    if ! cmp -s "$out_dir/${pair%%:*}" "${pair#*:}"; then
      echo "build-nav: ${pair#*:} is out of date, run make nav and commit" >&2
      status=1
    fi
  done
  [ "$status" -ne 0 ] || echo "build-nav: generated pages are up to date"
  exit "$status"
fi
for pair in "${pairs[@]}"; do
  cp "$out_dir/${pair%%:*}" "${pair#*:}"
done
echo "build-nav: docs.json has $(jq length <<<"$tabs") service tab(s), $(jq 'map(.code) | unique | length' <<<"$catalog") error code(s)"
