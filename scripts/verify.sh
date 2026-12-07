#!/usr/bin/env sh
# Local verification for Phase 00. Requires Go; Docker is optional and not used.
set -eu

cd "$(dirname "$0")/.."

unformatted="$(gofmt -l cmd internal test)"
if [ -n "$unformatted" ]; then
    echo "Unformatted Go files:" >&2
    echo "$unformatted" >&2
    exit 1
fi

go vet ./...
go test ./... -count=1
go test -tags=smoke -count=1 ./test/smoke

echo "All local Phase 00 checks passed."
