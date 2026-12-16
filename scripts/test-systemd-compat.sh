#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../guest/systemd-compat"
export CGO_ENABLED=0
export CALENDAR_SOURCE=${CALENDAR_SOURCE:-../../.specify/workflows/runs/c40b4f09/upstream/test-calendarspec.c}
if [[ ! -f $CALENDAR_SOURCE ]]; then
  CALENDAR_SOURCE=$(mktemp)
  trap 'unlink "$CALENDAR_SOURCE"' EXIT
  curl -fsSL https://raw.githubusercontent.com/systemd/systemd/63511d7283d7d0e2a2fc28075481afaf1a7be8f5/src/test/test-calendarspec.c -o "$CALENDAR_SOURCE"
fi
head -1 /usr/share/zoneinfo/tzdata.zi
sha256sum "$CALENDAR_SOURCE" /usr/lib/systemd/libsystemd-shared-262.2-1.so
timeout=${TEST_TIMEOUT:-300s}
if [[ $# -gt 0 ]]; then
  go test -mod=readonly -count=1 -timeout="$timeout" -v "$@" .
else
  for file in native_test.go build_test.go admin_test.go service_test.go timer_test.go recovery_test.go parity_test.go; do
    selector=$(sed -n 's/^func \(Test[A-Za-z0-9_]*\)(.*/\1/p' "$file" | paste -sd '|')
    go test -mod=readonly -count=1 -timeout="$timeout" -v -run "^($selector)$" .
  done
fi
