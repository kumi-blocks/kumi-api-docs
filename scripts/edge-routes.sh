#!/usr/bin/env bash
set -euo pipefail

root="$1"
out="$2"
strict="${3:-}"
read -r service source version < <(awk '$1 == "-" && $2 == "name:" { name = $3 } $1 == "service:" { service = $2 } $1 == "source:" { source = $2 } $1 == "version:" && name == "torii" { print service, source, $2; exit }' manifest.yaml)
repo="${root}/${source}"
file=internal/authz/routes/routes.yaml
mkdir -p "$(dirname "$out")"
if git -C "$repo" rev-parse --verify --quiet "refs/tags/v${version}" >/dev/null; then
  git -C "$repo" show "v${version}:${file}" >"$out"
elif [ -n "$strict" ]; then
  echo "edge-routes: ${service} has no tag v${version}" >&2
  exit 1
else
  echo "edge-routes: ${service} has no tag v${version}, reading the working tree" >&2
  cp "${repo}/${file}" "$out"
fi
