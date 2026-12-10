# Gera o agente para Windows, macOS e Linux em dist/.
# Uso: .\build.ps1 [-Version 1.0.0]
param([string]$Version = "1.0.0")
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot

go test ./...
if ($LASTEXITCODE -ne 0) { throw "testes falharam" }

New-Item -ItemType Directory -Force dist | Out-Null
$targets = @(
    @{ os = "windows"; arch = "amd64"; ext = ".exe" },
    @{ os = "windows"; arch = "arm64"; ext = ".exe" },
    @{ os = "darwin";  arch = "amd64"; ext = "" },
    @{ os = "darwin";  arch = "arm64"; ext = "" },
    @{ os = "linux";   arch = "amd64"; ext = "" },
    @{ os = "linux";   arch = "arm64"; ext = "" }
)
$env:CGO_ENABLED = "0"
foreach ($t in $targets) {
    $env:GOOS = $t.os; $env:GOARCH = $t.arch
    $out = "dist/skyscan-agent-$Version-$($t.os)-$($t.arch)$($t.ext)"
    go build -trimpath -ldflags "-s -w -X main.version=$Version" -o $out .
    if ($LASTEXITCODE -ne 0) { throw "build $($t.os)/$($t.arch) falhou" }
    Write-Host "ok  $out"
}
Remove-Item Env:GOOS, Env:GOARCH, Env:CGO_ENABLED
