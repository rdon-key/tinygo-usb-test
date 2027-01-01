$ErrorActionPreference = 'Stop'
$repo = 'C:\Users\user\work\tinygo-usb-test'
$tinygoRoot = 'C:\Users\user\work\tinygo'
$compiler = Join-Path $tinygoRoot 'build\tinygo-TG-20261229-006.exe'
$out = Join-Path $repo 'build\t21-midi-prep-20261229-v2'
if (Test-Path -LiteralPath $out) { throw "Output exists: $out" }
$head = (git -C $tinygoRoot rev-parse HEAD).Trim()
$branch = (git -C $tinygoRoot branch --show-current).Trim()
if ($branch -cne 'fix/usb-tx-state-reset') { throw "Unexpected branch: $branch" }
if (-not (Test-Path -LiteralPath $compiler)) { throw "Missing compiler: $compiler" }
$compilerSHA = (Get-FileHash -Algorithm SHA256 -LiteralPath $compiler).Hash.ToLowerInvariant()
$version = (& $compiler version | Out-String).Trim()
$original = Join-Path $repo 't21\firmware\main.go'
$originalSHA = (Get-FileHash -Algorithm SHA256 -LiteralPath $original).Hash.ToLowerInvariant()
$id = "T21-$($head.Substring(0,8))-$($originalSHA.Substring(0,8))"
New-Item -ItemType Directory -Path $out, (Join-Path $out 'pc') | Out-Null
$source = Join-Path $out 'firmware.go'
$code = [IO.File]::ReadAllText($original)
$needle = 'var buildID = "unidentified"'
if (-not $code.Contains($needle)) { throw 'BuildID placeholder missing' }
$code = $code.Replace($needle, "var buildID = `"$id`"")
[IO.File]::WriteAllText($source, $code, [Text.Encoding]::UTF8)
gofmt -w $source
Copy-Item -LiteralPath (Join-Path $repo 't21\pc\main.go') -Destination (Join-Path $out 'pc\main.go')
Copy-Item -LiteralPath (Join-Path $repo 't21\go.mod') -Destination (Join-Path $out 'go.mod')
Copy-Item -LiteralPath (Join-Path $repo 't21\run.sh') -Destination (Join-Path $out 'run.sh')
$firmware = Join-Path $out 't21-pico-tasks.uf2'
$log = Join-Path $out 'build.log'
$env:TINYGOROOT = $tinygoRoot
$buildArgs = @('build', '-target=pico', '-scheduler=tasks', '-opt=z', '-serial=usb', '-o', $firmware, $source)
"$compiler $($buildArgs -join ' ')" | Set-Content -LiteralPath $log -Encoding ascii
& $compiler @buildArgs *>> $log
$rc = $LASTEXITCODE
$size = if (Test-Path -LiteralPath $firmware) { (Get-Item -LiteralPath $firmware).Length } else { 0 }
$firmwareSHA = if ($size -gt 0) { (Get-FileHash -Algorithm SHA256 -LiteralPath $firmware).Hash.ToLowerInvariant() } else { $null }
$manifest = [ordered]@{
    Test='T21 MIDI Bus Reset TX'; Target='pico'; Scheduler='tasks'; Optimization='z'; Serial='usb'
    TinyGoBranch=$branch; TinyGoHEAD=$head; Compiler=$compiler; CompilerVersion=$version; CompilerSHA256=$compilerSHA
    TinyGoRoot=$tinygoRoot; BuildID=$id; FirmwareSHA256=$firmwareSHA; FirmwareBytes=$size
    OriginalSourceSHA256=$originalSHA; CompiledSourceSHA256=(Get-FileHash -Algorithm SHA256 -LiteralPath $source).Hash.ToLowerInvariant()
    ExitCode=$rc; Command="$compiler $($buildArgs -join ' ')"
}
$manifest | ConvertTo-Json -Depth 5 | Set-Content -LiteralPath (Join-Path $out 'manifest.json') -Encoding ascii
Write-Output "$id exit=$rc bytes=$size sha=$firmwareSHA output=$out"
if ($rc -ne 0 -or $size -le 0) { exit 1 }
