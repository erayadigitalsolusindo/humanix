# Gerbang CI lokal Eraya HR: format, vet, test, build backend; web/mobile bila sudah ada.
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot

function Step([string]$name, [scriptblock]$cmd) {
  Write-Host "== $name"
  & $cmd
  if ($LASTEXITCODE -ne 0) { throw "$name gagal (exit $LASTEXITCODE)" }
}

Push-Location (Join-Path $root 'source/backend')
try {
  Step 'gofmt' {
    $out = gofmt -l .
    if ($out) { Write-Host ($out -join "`n"); $global:LASTEXITCODE = 1 } else { $global:LASTEXITCODE = 0 }
  }
  Step 'go vet' { go vet ./... }
  Step 'go test' { go test ./... }
  Step 'go build' { go build ./cmd/... }
} finally {
  Pop-Location
}

$web = Join-Path $root 'source/web'
if (Test-Path (Join-Path $web 'package.json')) {
  Push-Location $web
  try {
    Step 'web check' { bun run check }
    Step 'web test' { bun run test }
    Step 'web build' { bun run build }
  } finally {
    Pop-Location
  }
}

$mobile = Join-Path $root 'source/mobile'
if (Test-Path (Join-Path $mobile 'pubspec.yaml')) {
  Push-Location $mobile
  try {
    Step 'flutter analyze' { flutter analyze }
    Step 'flutter test' { flutter test }
  } finally {
    Pop-Location
  }
}

Write-Host 'CI OK'
