#!/usr/bin/env bash
# Writes the commit status access-review on the head of a pull request: waiting while it has the label access-widened
# and no owner of the access approved that same commit. Run by access-review.yml. From the environment:
#   REPOSITORY, NUMBER  the pull request
#   ACCESS_OWNERS       logins that own the access, separated by spaces; empty means whoever can write to the repository
#   RUN_URL             link of the status
set -euo pipefail

: "${REPOSITORY:?}" "${NUMBER:?}"
ACCESS_OWNERS="${ACCESS_OWNERS:-}"

owns_access() {
  local login=$1
  if [ -n "$ACCESS_OWNERS" ]; then
    grep -qixF -- "$login" <<<"${ACCESS_OWNERS// /$'\n'}"
    return
  fi
  [[ "$(gh api "repos/${REPOSITORY}/collaborators/${login}/permission" -q .permission 2>/dev/null)" =~ ^(admin|write)$ ]]
}

pull="$(gh api "repos/${REPOSITORY}/pulls/${NUMBER}")"
head="$(jq -r .head.sha <<<"$pull")"
state=success
description="Nenhum acesso se alarga"
if jq -e 'any(.labels[]; .name == "access-widened")' <<<"$pull" >/dev/null; then
  state=pending
  description="Um acesso se alarga: falta a aprovação do dono do acesso neste commit"
  while IFS= read -r login; do
    if owns_access "$login"; then
      state=success
      description="Acesso aprovado por ${login}"
      break
    fi
  done < <(gh api --paginate "repos/${REPOSITORY}/pulls/${NUMBER}/reviews" | jq -rs --arg head "$head" --arg author "$(jq -r .user.login <<<"$pull")" '
    [.[][] | select(.state == "APPROVED" or .state == "CHANGES_REQUESTED" or .state == "DISMISSED")] | group_by(.user.login)[] | last
    | select(.state == "APPROVED" and .commit_id == $head and .user.login != $author) | .user.login')
fi
gh api --method POST "repos/${REPOSITORY}/statuses/${head}" -f state="$state" -f context=access-review -f description="$description" \
  -f target_url="${RUN_URL:-}" >/dev/null
echo "access-review: ${state}: ${description}"
