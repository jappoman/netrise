param(
    [switch]$Corp,
    [string]$DataDir
)

$ErrorActionPreference = 'Stop'

$arguments = @()
if ($Corp) {
    $arguments += 'corp'
}
if ($DataDir) {
    $arguments += @('--data-dir', $DataDir)
}

& go run ./cmd/netrise @arguments
if ($LASTEXITCODE -ne 0) {
    throw "NETRISE exited with code $LASTEXITCODE"
}
