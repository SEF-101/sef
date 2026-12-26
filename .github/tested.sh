#!/bin/sh
# Prints passed=true once the tests that ran when a commit was pushed have passed, or
# passed=false when there were none. Fails when they failed: rerun those first, then this.
set -eu
runs() {
  gh run list --workflow test.yml --commit "$1" --event push --limit 20 --json status,conclusion \
    --jq '[.[] | if .status == "completed" then .conclusion else "waiting" end] | join(" ")'
}
tries=0
while :; do
  found=$(runs "$1") || found=waiting # GitHub didn't answer, so ask again
  case " $found " in
    *" success "*) echo "passed=true"; exit ;;
    *" waiting "*) ;;
    "  ")
      # The run can take a moment to appear when the branch and tag are pushed together.
      if [ "$tries" -ge 4 ]; then echo "passed=false"; exit; fi ;;
    *) echo "The tests for $1 didn't pass: $found" >&2; exit 1 ;;
  esac
  tries=$((tries + 1))
  if [ "$tries" -ge 180 ]; then echo "The tests for $1 are taking too long" >&2; exit 1; fi
  sleep "${WAIT:-15}"
done
