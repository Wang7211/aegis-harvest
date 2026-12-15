param([string]$NodeDirectory = '', [string]$Tag = 'fabric-trace-app:local')
$ErrorActionPreference = 'Stop'
$projectDir = $PSScriptRoot
$artifactDir = Join-Path $projectDir '.runtime/build'
$backendDir = Join-Path $projectDir 'backend'
$frontendDir = Join-Path $projectDir 'web'
$savedEnvironment = @{}
foreach ($key in @('PATH','GOOS','GOARCH','CGO_ENABLED','GOTOOLCHAIN','NODE_USE_SYSTEM_CA','NODE_TLS_REJECT_UNAUTHORIZED')) { $savedEnvironment[$key] = [Environment]::GetEnvironmentVariable($key, 'Process') }
function Checked([string]$Program, [string[]]$Arguments) {
    & $Program @Arguments
    if ($LASTEXITCODE -ne 0) { throw "$Program exited with $LASTEXITCODE" }
}
function Copy-TreeFiles([string]$SourcePath, [string]$TargetPath) {
    New-Item -ItemType Directory -Path $TargetPath -Force | Out-Null
    $resolvedSource = (Resolve-Path -LiteralPath $SourcePath).Path
    foreach ($file in Get-ChildItem -LiteralPath $resolvedSource -File -Recurse) {
        $relative = $file.FullName.Substring($resolvedSource.Length).TrimStart([char[]]"\/")
        $target = Join-Path $TargetPath $relative
        New-Item -ItemType Directory -Path (Split-Path -Parent $target) -Force | Out-Null
        if (Test-Path -LiteralPath $target) { (Get-Item -LiteralPath $target).IsReadOnly = $false }
        Copy-Item -LiteralPath $file.FullName -Destination $target -Force
        (Get-Item -LiteralPath $target).IsReadOnly = $false
    }
}
try {
    if (!$NodeDirectory) {
        $localNode = Join-Path $projectDir '.runtime/tools/node'
        if (Test-Path -LiteralPath (Join-Path $localNode 'node.exe')) { $NodeDirectory = $localNode }
    }
    if ($NodeDirectory) { $env:PATH = "$NodeDirectory;$env:PATH" }
    $nodeVersion = (& node --version).Trim()
    if ([version]$nodeVersion.TrimStart('v') -lt [version]'24.15.0') { throw 'Node 24.15+ is required; pass -NodeDirectory for a project-local installation.' }
    $env:NODE_USE_SYSTEM_CA = '1'
    $env:NODE_TLS_REJECT_UNAUTHORIZED = '1'
    $env:GOTOOLCHAIN = 'go1.27.4'
    $env:GOOS = $null; $env:GOARCH = $null; $env:CGO_ENABLED = $null
    New-Item -ItemType Directory -Path $artifactDir -Force | Out-Null
    Push-Location $backendDir
    try {
        Checked 'go' @('test','./...')
        Checked 'go' @('vet','./...')
        $env:GOOS = 'linux'; $env:GOARCH = 'amd64'; $env:CGO_ENABLED = '0'
        Checked 'go' @('build','-trimpath','-o',(Join-Path $artifactDir 'server'),'.')
        Checked 'go' @('build','-trimpath','-o',(Join-Path $artifactDir 'authority'),'./cmd/authority')
        Checked 'go' @('build','-trimpath','-o',(Join-Path $artifactDir 'edgeproxy'),'./cmd/edgeproxy')
        $env:GOOS = 'js'; $env:GOARCH = 'wasm'
        Checked 'go' @('build','-trimpath','-o',(Join-Path $frontendDir 'public/crypto/crypto.wasm'),'./cmd/cryptowasm')
        $goRoot = (& go env GOROOT).Trim()
        $wasmJS = Join-Path $frontendDir 'public/crypto/wasm_exec.js'
        if (Test-Path -LiteralPath $wasmJS) { (Get-Item -LiteralPath $wasmJS).IsReadOnly = $false }
        Copy-Item -LiteralPath (Join-Path $goRoot 'lib/wasm/wasm_exec.js') -Destination $wasmJS -Force
        (Get-Item -LiteralPath $wasmJS).IsReadOnly = $false
        Copy-Item -LiteralPath (Join-Path $goRoot 'lib/time/zoneinfo.zip') -Destination (Join-Path $artifactDir 'zoneinfo.zip') -Force
    } finally { Pop-Location }
    Push-Location $frontendDir
    try {
        Checked 'npm.cmd' @('ci','--prefer-offline')
        Checked 'npm.cmd' @('run','test:ci')
    } finally { Pop-Location }
    $distTarget = Join-Path $artifactDir 'dist'
    if (Test-Path -LiteralPath $distTarget) {
        $resolvedDist = (Resolve-Path -LiteralPath $distTarget).Path
        $resolvedProject = (Resolve-Path -LiteralPath $projectDir).Path
        if (!$resolvedDist.StartsWith($resolvedProject + [IO.Path]::DirectorySeparatorChar, [StringComparison]::OrdinalIgnoreCase) -or $resolvedDist -ne [IO.Path]::GetFullPath($distTarget)) { throw 'Generated artifact directory escaped the project.' }
        Remove-Item -LiteralPath $resolvedDist -Recurse -Force
    }
    Copy-TreeFiles (Join-Path $frontendDir 'dist') $distTarget
    $settingsDir = Join-Path $artifactDir 'settings'
    New-Item -ItemType Directory -Path $settingsDir -Force | Out-Null
    Copy-Item -LiteralPath (Join-Path $backendDir 'settings/config_docker.yaml') -Destination (Join-Path $settingsDir 'config.yaml') -Force
    Checked 'docker' @('build','-t',$Tag,'-f',(Join-Path $projectDir 'build/Dockerfile.artifacts'),$artifactDir)
    @{ node = $nodeVersion; go = 'go1.27.4'; builtAt = (Get-Date).ToUniversalTime().ToString('o'); image = $Tag } | ConvertTo-Json | Set-Content -LiteralPath (Join-Path $artifactDir 'build-info.json') -Encoding UTF8
    Write-Output "Built $Tag. Run docker compose -f application/compose.yaml up -d --no-build."
} finally {
    foreach ($key in $savedEnvironment.Keys) { [Environment]::SetEnvironmentVariable($key, $savedEnvironment[$key], 'Process') }
}
