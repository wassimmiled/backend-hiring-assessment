#!/bin/sh
# Measures the statement coverage of the code under ads/ and common/ with the unit tests, and fails below the threshold.
#
# Not counted: the hand-written DAO mock (test infrastructure), the OpenAPI package (no statements) and the integration
# package (it is the test). The integration tests are not needed to reach the threshold: they come on top of it.
set -eu

threshold="${COVERAGE_THRESHOLD:-85}"

packages=$(go list ./ads/... ./common/... | grep -v -e '/dao/mock$' -e '/specs$' -e '/integration$' | paste -sd, -)

go test -count=1 -coverprofile=coverage.out -coverpkg="$packages" ./ads/... ./common/... > /dev/null
total=$(go tool cover -func=coverage.out | awk '/^total:/ {gsub("%","",$3); print $3}')
rm -f coverage.out

echo "statement coverage: ${total}% (threshold ${threshold}%)"

awk -v t="$total" -v min="$threshold" 'BEGIN { exit (t + 0 >= min + 0) ? 0 : 1 }' || {
	echo "coverage is below the threshold" >&2
	exit 1
}
