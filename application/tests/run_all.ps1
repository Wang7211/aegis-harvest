param([string]$NodeDirectory='', [ValidateSet('all','stage1','stage2','stage2-faults','frontend-flow','stage3-security-performance','hardening-1','hardening-2','hardening-3','hardening-4','hardening-5','frontend-governance','frontend-views','frontend-feedback','explorer','consensus')][string]$From='all')
$ErrorActionPreference='Stop'
$workspace=(Resolve-Path -LiteralPath (Join-Path $PSScriptRoot '../..')).Path
$oldPath=$env:PATH
function Checked([string]$Program,[string[]]$Arguments){& $Program @Arguments;if($LASTEXITCODE -ne 0){throw "$Program exited with $LASTEXITCODE"}}
Push-Location $workspace
try{
 if(!$NodeDirectory){$NodeDirectory=Join-Path $workspace 'application/.runtime/tools/node'}
 if(Test-Path -LiteralPath (Join-Path $NodeDirectory 'node.exe')){$env:PATH="$NodeDirectory;$env:PATH"}
 New-Item -ItemType Directory -Path 'tmp/implementation' -Force | Out-Null
 if($From -eq 'all'){
 @{started=(Get-Date).ToUniversalTime().ToString('o');suite='five-stage-frontend-v2.5'} | ConvertTo-Json | Set-Content -LiteralPath 'tmp/implementation/current-run.json' -Encoding utf8
 Checked 'go' @('-C','application/backend','test','./...')
 Checked 'go' @('-C','application/backend','vet','./...')
 Checked 'go' @('-C','blockchain/chaincode','test','./...')
 Checked 'go' @('-C','blockchain/chaincode','vet','./...')
 Checked 'npm.cmd' @('--prefix','application/web','run','test:ci')
 }
 Copy-Item -LiteralPath 'application/tests/fixtures/inspection.pdf' -Destination 'tmp/implementation/inspection-fixture.pdf' -Force
 $scripts=@('stage1','stage2','stage2-faults','frontend-flow','stage3-security-performance','hardening-1','hardening-2','hardening-3','hardening-4','hardening-5','frontend-governance','frontend-views','frontend-feedback','explorer','consensus')
 $start=0;if($From -ne 'all'){$start=[Array]::IndexOf($scripts,$From)}
 foreach($script in $scripts[$start..($scripts.Count-1)]){Checked 'node' @("application/tests/$script.mjs")}
 & ./application/tests/mysql_integration.ps1
 if($LASTEXITCODE -ne 0){throw 'MySQL integration checks failed'}
 Checked 'node' @('application/tests/summarize-current.mjs')
 Checked 'node' @('application/tests/verify-current.mjs')
}finally{Pop-Location;$env:PATH=$oldPath}
