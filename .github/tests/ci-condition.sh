#!/usr/bin/env bash
# Tests the job-level "if:" of ci.yml, which keeps a fork PR from starting
# a job, so fork code never runs where a token or secret could be reached. The expression is read from the workflow
# and run through jq against sample contexts. Run from the repository root.
set -u

wf=.github/workflows/ci.yml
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
  echo "FAIL no job-level if: found in $wf; the job must carry its guard." >&2
  exit 1
fi

# GitHub expression to jq: only the constructs the workflow uses.
# shellcheck disable=SC2016 # $repo is a jq variable, not a shell one
jqexpr=$(printf '%s' "$cond" | sed -e 's/github\.event_name/.event_name/g' -e 's/github\.event\./.event./g' -e 's/github\.ref/.ref/g' -e 's/github\.repository/$repo/g' -e "s/'/\"/g" -e 's/ && / and /g' -e 's/ || / or /g')

eval_cond() { # context json -> true|false
  printf '%s' "$1" | jq -r --arg repo "$repo" "$jqexpr" 2>&1
}

push() { # ref
  printf '{"event_name":"push","ref":"%s","event":{}}' "$1"
}
pr() { # head repo json value
  printf '{"event_name":"pull_request","ref":"refs/pull/1/merge","event":{"pull_request":{"head":{"repo":%s}}}}' "$1"
}

check "push to main: runs" true "$(eval_cond "$(push refs/heads/main)")"
check "push to another branch: skipped" false "$(eval_cond "$(push refs/heads/other)")"
check "same-repository PR: runs" true "$(eval_cond "$(pr "{\"full_name\":\"$repo\"}")")"
check "fork PR: skipped" false "$(eval_cond "$(pr '{"full_name":"someone/example"}')")"
check "deleted fork (null head repo): skipped" false "$(eval_cond "$(pr null)")"
check "uses no pull_request_target" 0 "$(/usr/bin/grep -c 'pull_request_target' "$wf")"
check "runs on a pinned GitHub-hosted runner" 1 "$(/usr/bin/grep -c '^    runs-on: ubuntu-24.04$' "$wf")"
check "no self-hosted runner" 0 "$(/usr/bin/grep -c 'self-hosted' "$wf")"
check "token is read-only" 1 "$(/usr/bin/grep -c '^  contents: read$' "$wf")"

exit "$fail"
