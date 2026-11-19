# Installs warp-engine-mcp from the release page and, when WARP_ENGINE_URL is
# set and the claude command exists, registers it with Claude Code.
#
#   $env:WARP_ENGINE_URL="https://teletypegames.org"; irm https://git.teletypegames.org/engines/warp-engine-mcp/raw/branch/master/install.ps1 | iex
#
# WARP_ENGINE_URL, WARP_ENGINE_TOKEN, VERSION, INSTALL_DIR, MCP_NAME, MCP_SCOPE
# as in install.sh; INSTALL_DIR defaults to %LOCALAPPDATA%\Programs\warp-engine-mcp.
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'

$Forge = 'https://git.teletypegames.org'
$Repo = 'engines/warp-engine-mcp'
$Bin = 'warp-engine-mcp'
$InstallDir = if ($env:INSTALL_DIR) { $env:INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA "Programs\$Bin" }
$McpName = if ($env:MCP_NAME) { $env:MCP_NAME } else { 'warp-engine' }
$McpScope = if ($env:MCP_SCOPE) { $env:MCP_SCOPE } else { 'user' }

$arch = switch ($env:PROCESSOR_ARCHITECTURE) {
    'AMD64' { 'amd64' }
    'ARM64' { 'arm64' }
    default { throw "warp-engine-mcp install: unsupported CPU $($env:PROCESSOR_ARCHITECTURE)" }
}

$version = $env:VERSION
if (-not $version) {
    $version = (Invoke-RestMethod "$Forge/api/v1/repos/$Repo/releases/latest").tag_name
    if (-not $version) { throw "warp-engine-mcp install: no release found at $Forge/$Repo/releases" }
}

$asset = "$Bin-windows-$arch.exe"
$base = "$Forge/$Repo/releases/download/$version"
$tmp = Join-Path ([IO.Path]::GetTempPath()) ([IO.Path]::GetRandomFileName())
New-Item -ItemType Directory -Path $tmp | Out-Null
try {
    Write-Host "Downloading $Bin $version (windows/$arch)"
    Invoke-WebRequest -UseBasicParsing -Uri "$base/$asset" -OutFile (Join-Path $tmp $asset)
    $sums = (Invoke-WebRequest -UseBasicParsing -Uri "$base/SHA256SUMS").Content
    if ($sums -is [byte[]]) { $sums = [Text.Encoding]::UTF8.GetString($sums) }
    $line = $sums -split "`n" | Where-Object { ($_ -split '\s+')[1] -in @($asset, "*$asset") } | Select-Object -First 1
    if (-not $line) { throw "warp-engine-mcp install: $asset is not in SHA256SUMS" }
    $want = ($line -split '\s+')[0].ToLower()
    $got = (Get-FileHash -Algorithm SHA256 (Join-Path $tmp $asset)).Hash.ToLower()
    if ($want -ne $got) { throw "warp-engine-mcp install: checksum mismatch for $asset" }

    New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
    $exe = Join-Path $InstallDir "$Bin.exe"
    Move-Item -Force (Join-Path $tmp $asset) $exe
    Write-Host "Installed $exe"
} finally {
    Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
}

$userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
if (-not (($userPath -split ';') -contains $InstallDir)) {
    [Environment]::SetEnvironmentVariable('Path', (@($userPath, $InstallDir) | Where-Object { $_ }) -join ';', 'User')
    Write-Host "Added $InstallDir to your PATH (new terminals)."
}

if (-not $env:WARP_ENGINE_URL) {
    Write-Host ""
    Write-Host "Register it with your MCP client, e.g. Claude Code:"
    Write-Host "  claude mcp add $McpName --scope $McpScope -e WARP_ENGINE_URL=https://teletypegames.org -- `"$exe`""
    return
}

if (-not (Get-Command claude -ErrorAction SilentlyContinue)) {
    Write-Host ""
    Write-Host "No claude command found. Add this to your MCP client's configuration:"
    Write-Host "  command: $exe"
    Write-Host "  env:     WARP_ENGINE_URL=$($env:WARP_ENGINE_URL)"
    return
}

$envArgs = @('-e', "WARP_ENGINE_URL=$($env:WARP_ENGINE_URL)")
if ($env:WARP_ENGINE_TOKEN) { $envArgs += @('-e', "WARP_ENGINE_TOKEN=$($env:WARP_ENGINE_TOKEN)") }
& claude mcp remove $McpName --scope $McpScope *> $null
& claude mcp add $McpName --scope $McpScope @envArgs -- $exe | Out-Null
if ($LASTEXITCODE -ne 0) { throw "warp-engine-mcp install: claude mcp add failed" }
Write-Host "Registered with Claude Code as '$McpName' ($McpScope scope) for $($env:WARP_ENGINE_URL)"
