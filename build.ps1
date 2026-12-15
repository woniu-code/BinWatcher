# BinWatcher build script (PowerShell 5)
# Uses portable Go from tools/_go (underscore dir is ignored by the go module scanner); no system Go required.
# NOTE: ASCII only -- PowerShell 5 parses BOM-less scripts as ANSI.
$ErrorActionPreference = "Stop"

$ProjectRoot = Split-Path -Parent $MyInvocation.MyCommand.Path
$GoExe = Join-Path $ProjectRoot "tools\_go\bin\go.exe"
$DistDir = Join-Path $ProjectRoot "dist"

if (-not (Test-Path $GoExe)) {
    Write-Error "Portable Go not found: $GoExe (install vendor/go first, see README)"
}

New-Item -ItemType Directory -Force -Path $DistDir | Out-Null

# Keep all Go caches inside the project; never pollute the system.
$env:GOPATH   = Join-Path $ProjectRoot ".gopath"
$env:GOCACHE  = Join-Path $ProjectRoot ".gocache"
$env:GOMODCACHE = Join-Path $ProjectRoot ".gomodcache"
if (-not $env:GOPROXY) { $env:GOPROXY = "https://goproxy.cn,direct" }

Set-Location $ProjectRoot

# Extract app version from version.go (single source of truth)
$Src = Get-Content (Join-Path $ProjectRoot "version.go") -Raw
if ($Src -notmatch 'appVersion\s*=\s*"([^"]+)"') {
    Write-Error "Cannot extract appVersion from version.go"
}
$Version = $Matches[1]
Write-Host "Version: $Version"

# Generate PE version resource + file icon (rsrc_windows_amd64.syso, linked by go build automatically)
$WinResExe = Join-Path $ProjectRoot ".gopath\bin\go-winres.exe"
if (-not (Test-Path $WinResExe)) {
    Write-Host "Installing go-winres v0.3.3 into project .gopath..."
    & $GoExe install github.com/tc-hib/go-winres@v0.3.3
    if ($LASTEXITCODE -ne 0) { Write-Error "go-winres install failed" }
}
# Pre-clean stale .syso (a locked leftover makes go-winres fail with Access denied)
Remove-Item -ErrorAction SilentlyContinue "$ProjectRoot\rsrc_windows_amd64.syso"
& $WinResExe make --in "winres\winres.json" --arch amd64 --file-version $Version --product-version $Version
if ($LASTEXITCODE -ne 0) { Write-Error "go-winres make failed" }

& $GoExe build -trimpath -ldflags "-s -w -H=windowsgui" -o "$DistDir\BinWatcher.exe" .
if ($LASTEXITCODE -ne 0) { Write-Error "go build failed" }

$exe = Get-Item "$DistDir\BinWatcher.exe"
Write-Host ("BUILD OK: {0}  ({1:N1} MB)" -f $exe.FullName, ($exe.Length / 1MB))
