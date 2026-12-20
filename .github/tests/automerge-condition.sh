#!/usr/bin/env bash
# Tests the "if:" expression of dependabot-automerge.yml against sample
# pull_request events. The expression is read from the workflow and run
# through jq, so the test cannot drift from what GitHub evaluates. It
# also checks the workflow's token scopes and that it never checks out
# code or squashes. Run from the repository root.
set -u

wf=.github/workflows/dependabot-automerge.yml
# A sample name, not this repository: the test passes it to the expression
# as github.repository, so any value works as long as the events agree.
repo="windingriverholdings/example"
fail=0

check() { # name, expected, actual
  if [ "$2" = "$3" ]; then
    echo "ok   $1"
  else
    echo "FAIL $1: expected $2, got $3" >&2
    fail=1
  fi
}

cond=$(sed -n 's/^    if: //p' "$wf")
if [ -z "$cond" ]; then
  echo "FAIL no job-level if: found in $wf; the auto-merge job must carry its condition." >&2
  exit 1
fi

# GitHub expression to jq: only the constructs the workflow uses.
# shellcheck disable=SC2016 # $repo is a jq variable, not a shell one
jqexpr=$(printf '%s' "$cond" | sed -e "s/github\.event\./\./g" -e 's/github\.repository/$repo/g' -e "s/'/\"/g" -e 's/ && / and /g')

eval_cond() { # event json -> true|false
  printf '%s' "$1" | jq -r --arg repo "$repo" "$jqexpr" 2>&1
}

event() { # author, head repo
  printf '{"pull_request":{"user":{"login":"%s"},"head":{"repo":{"full_name":"%s"}}}}' "$1" "$2"
}

check "dependabot, same repository: runs" true "$(eval_cond "$(event 'dependabot[bot]' "$repo")")"
check "human author, same repository: skipped" false "$(eval_cond "$(event 'someone' "$repo")")"
check "dependabot name on a fork head: skipped" false "$(eval_cond "$(event 'dependabot[bot]' 'someone/example')")"
check "human author on a fork: skipped" false "$(eval_cond "$(event 'someone' 'someone/example')")"
check "lookalike author: skipped" false "$(eval_cond "$(event 'dependabot-bot' "$repo")")"
check "deleted fork (null head repo): skipped" false "$(eval_cond '{"pull_request":{"user":{"login":"dependabot[bot]"},"head":{"repo":null}}}')"

# The workflow file itself.
check "uses pull_request, not pull_request_target" 0 "$(/usr/bin/grep -c 'pull_request_target' "$wf")"
check "no checkout step" 0 "$(/usr/bin/grep -c 'actions/checkout' "$wf")"
check "no self-hosted runner" 0 "$(/usr/bin/grep -c 'self-hosted' "$wf")"
check "no squash" 0 "$(/usr/bin/grep -c -- '--squash' "$wf")"
check "merge commit flag present" 1 "$(/usr/bin/grep -c -- 'gh pr merge --auto --merge ' "$wf")"
check "top-level permissions empty" 1 "$(/usr/bin/grep -c '^permissions: {}$' "$wf")"
check "job permissions are exactly contents and pull-requests write" "contents: write|pull-requests: write" \
  "$(sed -n '/^    permissions:$/,/^    steps:$/p' "$wf" | /usr/bin/grep -E '^      [a-z-]+: ' | sed 's/^ *//' | paste -sd'|')"

exit "$fail"
