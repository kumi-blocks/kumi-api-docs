#!/usr/bin/env bash
set -euo pipefail

root="$1"
org="${KUMI_ORG_URL:-https://github.com/kumi-labs}"

awk '$1 == "service:" { service = $2 } $1 == "source:" { source = $2 } $1 == "version:" && service != "" { print service, source, $2; service = "" }' manifest.yaml |
  while read -r service source version; do
    target="${root}/${source}"
    if [ -d "${target}/.git" ] && git -C "${target}" rev-parse --verify --quiet "refs/tags/v${version}" >/dev/null; then
      continue
    fi
    rm -rf "${target}"
    git clone --quiet --depth 1 --branch "v${version}" "${org}/${service}.git" "${target}" </dev/null
  done
