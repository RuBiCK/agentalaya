#!/bin/sh
# Repository invariants that tests and linters do not cover.
set -eu
cd "$(dirname "$0")/.."
fail=0

# 1. Providers must never write to an agent's data.
if grep -rnE 'os\.(Create|WriteFile|Remove|RemoveAll|Rename|Truncate|Mkdir|MkdirAll)\(|os\.O_(WRONLY|RDWR)' \
	internal/provider --include='*.go' --exclude='*_test.go'; then
	echo "error: providers must be read-only" >&2
	fail=1
fi

# 2. This repository is public: no real home directories or email addresses
#    in tests or docs.
if git grep -nE '(/Users|/home)/[a-z]|[A-Za-z0-9._%+-]+@(gmail|outlook|hotmail|icloud|yahoo|proton)\.[a-z]+' \
	-- . ':!scripts/guard.sh'; then
	echo "error: personal data found; use made-up values such as /work/demo-app" >&2
	fail=1
fi

[ "$fail" -eq 0 ] && echo "guard: ok"
exit "$fail"
