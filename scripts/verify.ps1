#!/usr/bin/env pwsh
# Local verification for Phase 03. Requires Go; Docker is optional and not used.
$ErrorActionPreference = "Stop"

$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

$goFiles = Get-ChildItem -Path cmd, internal, test -Recurse -Filter *.go -File |
    ForEach-Object { $_.FullName }
$unformatted = & gofmt -l $goFiles
if ($LASTEXITCODE -ne 0) {
    throw "gofmt failed"
}
if ($unformatted) {
    throw "Unformatted Go files:`n$($unformatted -join "`n")"
}

& go vet ./...
if ($LASTEXITCODE -ne 0) {
    throw "go vet failed"
}

& go build ./...
if ($LASTEXITCODE -ne 0) {
    throw "go build failed"
}

& go test ./... -count=1
if ($LASTEXITCODE -ne 0) {
    throw "unit tests failed"
}

& go test -tags=smoke -count=1 ./test/smoke
if ($LASTEXITCODE -ne 0) {
    throw "smoke test failed"
}

Write-Host "All local Phase 03 checks passed."
