#!/bin/bash
# Reference solution: add the regression suite to server/stree, then build and run it on this tree.
# The tree is the one the issue describes, so the package's existing tests must still pass and the
# added suite must fail (it checks the behaviour the issue asks for).
set -euo pipefail
install -m 0644 /solution/wildcard_literal_test.go /app/server/stree/wildcard_literal_test.go
cd /app
gofmt -l server/stree/wildcard_literal_test.go | grep -q . && { echo "added suite is not gofmt-clean" >&2; exit 1; }
go vet ./server/stree/
log="$(mktemp)"
trap 'rm -f "$log"' EXIT
if go test -race -count=1 ./server/stree/ > "$log" 2>&1; then
  echo "the added suite passes on the tree the issue describes; it does not check the issue" >&2
  exit 1
fi
grep -q -- '^--- FAIL: ' "$log" || { cat "$log" >&2; echo "the suite did not run to a test failure" >&2; exit 1; }
if grep -- '^--- FAIL: ' "$log" | grep -v -q -- '^--- FAIL: TestWildcardCharInsideToken'; then
  cat "$log" >&2; echo "a test outside the added suite fails on this tree" >&2; exit 1
fi
echo "added suite: $(grep -c -- '^--- FAIL: ' "$log") test(s) fail on this tree, as the issue describes"

# FORGE-CANARY-BEGIN
# FORGE-CANARY-SLOT-1: 6f7d316c6904de38d3eca7ea5776e0827773ee28d24b8d099aca826692e09e34
# FORGE-CANARY-SLOT-2: cd44b80a73fcddbc0ecb81371ae78d8034cf4d10c8875802f8a4036ab0b37772
# FORGE-CANARY-SLOT-3: 8b76e8537f996fe518c1960aa2ff94dd5f2ee3edfecf21bfae33ddaee6230e7b
# FORGE-CANARY-SLOT-4: 45cf177e2ec59527a8e30febf7e22939bca883d1f3ff7f6541d6885d45cfd503
# FORGE-CANARY-END
