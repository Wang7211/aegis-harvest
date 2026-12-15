$ErrorActionPreference='Stop'
$workspace=(Resolve-Path -LiteralPath (Join-Path $PSScriptRoot '../..')).Path
$previousOS=$env:GOOS;$previousArch=$env:GOARCH;$previousCGO=$env:CGO_ENABLED
Push-Location $workspace
try{
 $env:GOOS='linux';$env:GOARCH='amd64';$env:CGO_ENABLED='0'
 $destination=Join-Path $workspace 'tmp/implementation/repository-integration.test'
 & go -C application/backend test -c ./collaboration -o $destination
 if($LASTEXITCODE -ne 0){throw 'Integration test compilation failed'}
 & docker cp $destination fabric-trace-app:/tmp/repository-integration.test
 if($LASTEXITCODE -ne 0){throw 'Cannot copy integration tests'}
 & docker exec fabric-trace-app chmod +x /tmp/repository-integration.test
 $lines=& docker exec -e RUN_MYSQL_INTEGRATION=1 fabric-trace-app /tmp/repository-integration.test '-test.run=TestMySQLShortTransactionsAndRecovery' '-test.v=true'
 $lines | Write-Output
 if($LASTEXITCODE -ne 0){throw 'MySQL integration tests failed'}
 $checks=@($lines | Where-Object {$_ -match '^    --- PASS: TestMySQLShortTransactionsAndRecovery/'} | ForEach-Object {($_ -split '/')[1] -replace ' \(.*$',''})
 if($checks.Count -ne 6){throw 'Expected six completed MySQL integration checks'}
 @{passed=$checks.Count;checks=$checks;finished=[DateTime]::UtcNow.ToString('o')} | ConvertTo-Json -Depth 5 | Set-Content -Encoding UTF8 tmp/implementation/mysql-hardening-result.json
}finally{Pop-Location;$env:GOOS=$previousOS;$env:GOARCH=$previousArch;$env:CGO_ENABLED=$previousCGO}
