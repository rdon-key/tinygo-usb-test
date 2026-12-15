[CmdletBinding()]
param(
    [string]$PiHost = $env:PI_HOST,
    [string]$PiUser = $env:PI_USER,
    [string]$TinyGo = (Join-Path $PSScriptRoot '..\..\tinygo\build\tinygo.exe'),
    [string]$KnownHosts,
    [ValidateSet('pico', 'arduino-uno-r4-wifi')]
    [string]$Target = 'pico',
    [switch]$BuildOnly
)

$ErrorActionPreference = 'Stop'
if ($env:OS -ne 'Windows_NT') {
    throw 'Run this script on Windows.'
}

if (!$BuildOnly) {
    if ($PiUser -notmatch '^[A-Za-z_][A-Za-z0-9_.-]*$' -or
        ($PiHost -notmatch '^[A-Za-z0-9][A-Za-z0-9.-]*$' -and
         $PiHost -notmatch '^[0-9A-Fa-f]*:[0-9A-Fa-f:.]+$')) {
        throw 'Set -PiHost and -PiUser (or PI_HOST and PI_USER). Use -BuildOnly for a local build.'
    }
}

$compiler = (Get-Command -Name $TinyGo -CommandType Application | Select-Object -First 1).Source
$version = & $compiler version
if ($LASTEXITCODE -ne 0 -or $version -notmatch '^tinygo version 0\.46\.0-dev(?:-[^\s]+)? windows/') {
    throw "Expected Windows TinyGo 0.46.0-dev. Found: $version"
}
Write-Host $version

$buildRoot = Join-Path (Split-Path $PSScriptRoot -Parent) 'build'
$id = [Guid]::NewGuid().ToString('N').Substring(0, 8)
$variant = if ($Target -eq 'pico') { 'pico' } else { 'ra4m1' }
$prefix = if ($variant -eq 'pico') { 't13' } else { 't13-ra4m1' }
$extension = if ($variant -eq 'pico') { 'uf2' } else { 'bin' }
$serial = if ($variant -eq 'pico') { 'none' } else { 'usb' }
$bundleName = '{0}-{1}-{2}' -f $prefix, (Get-Date -Format 'yyyyMMdd-HHmmss'), $id
$bundle = Join-Path $buildRoot $bundleName
New-Item -ItemType Directory -Force -Path $bundle | Out-Null
$firmwareName = "t13-$variant.$extension"
$firmwarePath = Join-Path $bundle $firmwareName

Push-Location $PSScriptRoot
try {
    & $compiler build "-target=$Target" "-serial=$serial" -scheduler=tasks -o $firmwarePath "./$variant"
    if ($LASTEXITCODE -ne 0 -or !(Test-Path -LiteralPath $firmwarePath -PathType Leaf)) {
        throw 'TinyGo firmware build failed.'
    }
}
finally {
    Pop-Location
}

Copy-Item -LiteralPath @(
    (Join-Path $PSScriptRoot 'go.mod'),
    (Join-Path $PSScriptRoot 'README.md'),
    (Join-Path $PSScriptRoot 'pc')
) -Recurse -Destination $bundle
$internal = Join-Path $bundle 'internal'
New-Item -ItemType Directory -Path $internal | Out-Null
Copy-Item -LiteralPath (Join-Path $PSScriptRoot 'internal/protocol') -Recurse -Destination $internal
$flashScript = if ($variant -eq 'pico') { 'flash-test-pi.sh' } else { 'flash-test-ra4m1.sh' }
foreach ($name in @('setup-pi.sh', $flashScript, '72-cdctest-t13.rules')) {
    $content = [IO.File]::ReadAllText((Join-Path $PSScriptRoot $name))
    [IO.File]::WriteAllText((Join-Path $bundle $name), $content.Replace("`r`n", "`n"))
}
$hash = (Get-FileHash -LiteralPath $firmwarePath -Algorithm SHA256).Hash.ToLowerInvariant()
"$hash  $firmwareName" | Set-Content -LiteralPath (Join-Path $bundle 'SHA256SUMS') -Encoding ascii
$version | Set-Content -LiteralPath (Join-Path $bundle 'tinygo-version.txt') -Encoding ascii
Write-Host "Local bundle $bundle"
if ($BuildOnly) {
    return
}

$ssh = (Get-Command ssh.exe -CommandType Application | Select-Object -First 1).Source
$scp = (Get-Command scp.exe -CommandType Application | Select-Object -First 1).Source
$sshOptions = @('-o', 'ConnectTimeout=10')
if ($KnownHosts) {
    $keyFile = (Resolve-Path -LiteralPath $KnownHosts).Path.Replace('\', '/')
    $sshOptions += @('-o', "UserKnownHostsFile=`"$keyFile`"", '-o', 'StrictHostKeyChecking=yes')
}
$scpHost = $PiHost
if ($PiHost.Contains(':')) {
    $scpHost = "[$PiHost]"
}
& $ssh @sshOptions "$PiUser@$PiHost" 'mkdir -p cdctest/t13-runs'
if ($LASTEXITCODE -ne 0) {
    throw 'Could not prepare the Raspberry Pi transfer directory.'
}
Push-Location $buildRoot
try {
    & $scp @sshOptions -r "./$bundleName" "${PiUser}@${scpHost}:cdctest/t13-runs/"
    if ($LASTEXITCODE -ne 0) {
        throw 'SCP transfer failed. Keep the local bundle and rerun the transfer.'
    }
}
finally {
    Pop-Location
}
& $ssh @sshOptions "$PiUser@$PiHost" "cd cdctest/t13-runs/$bundleName && sha256sum -c SHA256SUMS"
if ($LASTEXITCODE -ne 0) {
    throw 'Firmware SHA-256 verification on Raspberry Pi failed.'
}
Write-Host "Raspberry Pi bundle ~/cdctest/t13-runs/$bundleName"
