param(
    [Parameter(Mandatory)][ValidateSet('pico','pico2','arduino-uno-r4-wifi')][string]$Target,
    [Parameter(Mandatory)][ValidateSet('tasks','cores')][string]$Scheduler,
    [Parameter(Mandatory)][string]$TinyGoRoot,
    [Parameter(Mandatory)][string]$Compiler,
    [Parameter(Mandatory)][string]$OutDir
)
$ErrorActionPreference = 'Stop'
if ($Target -eq 'arduino-uno-r4-wifi' -and $Scheduler -ne 'tasks') {
    throw 'Unsupported test, target and scheduler combination'
}
$TinyGoRoot = (Resolve-Path -LiteralPath $TinyGoRoot).Path
$Compiler = (Resolve-Path -LiteralPath $Compiler).Path
$OutDir = (New-Item -ItemType Directory -Force -Path $OutDir).FullName
$stem = "t16-$Target-$Scheduler"
$previousRoot = $env:TINYGOROOT
$env:TINYGOROOT = $TinyGoRoot
$diffFile = Join-Path $OutDir "$stem.tinygo.diff"

function Get-SourceStamp {
    $commit = git -C $TinyGoRoot rev-parse HEAD
    if ($LASTEXITCODE -ne 0) { throw 'Cannot read TinyGo commit' }
    git -C $TinyGoRoot diff --binary --no-ext-diff --submodule=short "--output=$diffFile" HEAD
    if ($LASTEXITCODE -ne 0) { throw 'Cannot capture TinyGo worktree diff' }
    "$commit/$((Get-FileHash -LiteralPath $diffFile).Hash.ToLowerInvariant())"
}

function Get-FixtureStamp {
    @(
        Get-FileHash -LiteralPath (Join-Path $PSScriptRoot 'go.mod')
        Get-ChildItem -LiteralPath (Join-Path $PSScriptRoot 'firmware') -Filter '*.go' | Sort-Object Name | Get-FileHash
    ) | ForEach-Object { "$(Split-Path -Leaf $_.Path):$($_.Hash.ToLowerInvariant())" }
}

function Get-TextDigest([string]$Value) {
    $sha = [Security.Cryptography.SHA256]::Create()
    try {
        $bytes = [Text.Encoding]::UTF8.GetBytes($Value)
        [BitConverter]::ToString($sha.ComputeHash($bytes)).Replace('-', '').ToLowerInvariant()
    } finally {
        $sha.Dispose()
    }
}

Push-Location $PSScriptRoot
try {
    $version = (& $Compiler version) -join ' '
    if ($LASTEXITCODE -ne 0) { throw 'Cannot read compiler version' }
    $compilerHash = (Get-FileHash -LiteralPath $Compiler).Hash.ToLowerInvariant()
    $stamp = Get-SourceStamp
    $commit, $diffHash = $stamp -split '/'
    $fixture = Get-TextDigest ((Get-FixtureStamp) -join "`n")
    $id = (Get-TextDigest ("T16|$Target|$Scheduler|serial.usb|$stamp|$version|$compilerHash|$fixture")).Substring(0,56)
    $suffix = if ($Target -eq 'arduino-uno-r4-wifi') { 'bin' } else { 'uf2' }
    $artifact = Join-Path $OutDir "$stem-$id.$suffix"
    & $Compiler build "-target=$Target" "-scheduler=$Scheduler" -serial=usb -ldflags "-X main.buildID=$id" -o $artifact ./firmware
    if ($LASTEXITCODE -ne 0) { throw 'Firmware build failed' }
    if ((Get-SourceStamp) -ne $stamp -or (Get-TextDigest ((Get-FixtureStamp) -join "`n")) -ne $fixture) {
        throw 'Sources changed during build'
    }
    $manifest = [ordered]@{
        Test='T16'; BuildID=$id; Target=$Target; Scheduler=$Scheduler
        TinyGoCommit=$commit; TinyGoDiffSHA256=$diffHash; Compiler=$version; CompilerSHA256=$compilerHash
        FixtureSHA256=$fixture; FirmwareSHA256=(Get-FileHash -LiteralPath $artifact).Hash.ToLowerInvariant()
    }
    $manifestPath = Join-Path $OutDir "$stem-$id.json"
    [IO.File]::WriteAllText($manifestPath, ($manifest | ConvertTo-Json) + "`n", (New-Object Text.UTF8Encoding($false)))
    Write-Output $manifestPath
} finally {
    Pop-Location
    $env:TINYGOROOT = $previousRoot
}
