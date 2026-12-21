<#
.SYNOPSIS
    Builds Muse Cleaner with Windows-standard PE resources (Manifest, VERSIONINFO, Icon)
    and optionally signs the output binaries with Authenticode + RFC 3161 timestamp.

.EXAMPLE
    .\scripts\build-standard.ps1 -Version 0.6.1
    .\scripts\build-standard.ps1 -Version 0.6.1 -CertThumbprint "YOUR_THUMBPRINT"
    .\scripts\build-standard.ps1 -Version 0.6.1 -PfxPath ".\cert.pfx" -PfxPassword "secret"
#>
param(
    [string]$Version = "0.6.4",
    [string]$GoExe = "go",
    [string]$GoWinres = "go-winres",
    [string]$OutDir = ".",
    [string]$CertThumbprint = "",
    [string]$PfxPath = "",
    [string]$PfxPassword = "",
    [string]$TimestampUrl = "http://timestamp.digicert.com"
)

$ErrorActionPreference = "Stop"
$RepoRoot = Split-Path -Parent $PSScriptRoot
Set-Location $RepoRoot

if (-not (Get-Command $GoExe -ErrorAction SilentlyContinue)) {
    throw "Go compiler not found: $GoExe (install Go 1.24+ or pass -GoExe)"
}
if (-not (Get-Command $GoWinres -ErrorAction SilentlyContinue)) {
    throw "go-winres not found: $GoWinres (run: go install github.com/tc-hib/go-winres@latest)"
}
function Invoke-Native($Exe, [string[]]$NativeArgs) {
    & $Exe @NativeArgs
    if ($LASTEXITCODE -ne 0) { throw "$Exe $($NativeArgs -join ' ') failed with exit code $LASTEXITCODE" }
}

# 0. Decode binary assets stored base64 in the repo (doll frames + icon)
if (-not (Test-Path ".\cmd\muse-cleaner\assets")) {
    Write-Host "[0/4] Unpacking doll assets from assets.zip..." -ForegroundColor Cyan
    Expand-Archive -Force ".\cmd\muse-cleaner\assets.zip" ".\cmd\muse-cleaner"
}
if (-not (Test-Path ".\winres\icon-256.png")) {
    Write-Host "[0/4] Decoding icon from icon-256.png.b64..." -ForegroundColor Cyan
    $b64 = Get-Content ".\winres\icon-256.png.b64" -Raw
    [IO.File]::WriteAllBytes(".\winres\icon-256.png", [Convert]::FromBase64String($b64))
}
Write-Host "[1/4] Assets ready." -ForegroundColor DarkGray

# 2. Generate .syso resource (Manifest + VERSIONINFO + Icon)
Write-Host "[2/4] Generating cmd\muse-cleaner\rsrc_windows_amd64.syso..." -ForegroundColor Cyan
Invoke-Native $GoWinres @("make","--arch","amd64","--in",".\winres\winres.json","--out",".\cmd\muse-cleaner\rsrc")

# 3. Build GUI and CLI binaries
$env:GOOS = "windows"
$env:GOARCH = "amd64"
$guiOut = Join-Path $OutDir "muse-cleaner-v$Version-gui.exe"
$cliOut = Join-Path $OutDir "muse-cleaner-v$Version-cli.exe"

Write-Host "[3/4] Building GUI binary -> $guiOut" -ForegroundColor Cyan
Invoke-Native $GoExe @("build","-trimpath","-ldflags=-s -w -H windowsgui","-o",$guiOut,".\cmd\muse-cleaner")

Write-Host "[3/4] Building CLI binary -> $cliOut" -ForegroundColor Cyan
Invoke-Native $GoExe @("build","-trimpath","-ldflags=-s -w","-o",$cliOut,".\cmd\muse-cleaner")

# 4. Optional Authenticode signing
if ($CertThumbprint -or $PfxPath) {
    $signtool = (Get-Command signtool.exe -ErrorAction SilentlyContinue).Source
    if (-not $signtool) {
        throw "signtool.exe not found in PATH (install Windows SDK Signing Tools)."
    }
    foreach ($bin in @($guiOut, $cliOut)) {
        Write-Host "[4/4] Signing $bin..." -ForegroundColor Cyan
        if ($CertThumbprint) {
            & $signtool sign /sha1 $CertThumbprint /fd SHA256 /tr $TimestampUrl /td SHA256 $bin
        } else {
            & $signtool sign /f $PfxPath /p $PfxPassword /fd SHA256 /tr $TimestampUrl /td SHA256 $bin
        }
        & $signtool verify /pa /v $bin
    }
} else {
    Write-Host "[4/4] Unsigned build (pass -CertThumbprint or -PfxPath to sign with Authenticode)." -ForegroundColor Yellow
}

Write-Host "Done." -ForegroundColor Green
Get-Item $guiOut, $cliOut | Select-Object Name, Length, LastWriteTime
