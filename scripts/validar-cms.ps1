# Compara o CMS Go com a referencia CakePHP em bases ficticias descartaveis.
# Para cada banco: cria uma base vereda_teste_<hex>, sincroniza reference/cakephp
# na copia de laboratorio do Cake, compila o CMS e o console, inicia os dois
# servidores em portas livres e roda o comparador com os sinalizadores pedidos.
#
#   .\scripts\validar-cms.ps1 -Console
#   .\scripts\validar-cms.ps1 -Migracoes
#   .\scripts\validar-cms.ps1 -Fila
#   .\scripts\validar-cms.ps1 -Elasticsearch
#   .\scripts\validar-cms.ps1 -Comparar '--formatos','--html' -Bancos mysql
#
# O texto deste arquivo fica em ASCII porque o Windows PowerShell 5.1 le
# scripts sem BOM com a pagina de codigo do sistema.
param(
    [ValidateSet('sqlserver', 'mysql')]
    [string[]] $Bancos = @('sqlserver', 'mysql'),
    # Sinalizadores do comparador HTTP. Vazio pula os servidores.
    [string[]] $Comparar = @(),
    # Roda tambem a comparacao de console (sem servidores HTTP).
    [switch] $Console,
    # Compara o bake de projeto e comando, no primeiro banco (sem HTTP).
    [switch] $BakeApp,
    # Compara migrations e introspeccao em bases vazias novas (sem HTTP).
    [switch] $Migracoes,
    # Compara locks nomeados entre processos de console (sem HTTP).
    [switch] $Locks,
    # Compara a fila de jobs entre consoles e workers concorrentes (sem HTTP).
    [switch] $Fila,
    # Compara pesquisa e reindexacao em um Elasticsearch local (sem HTTP do CMS).
    [switch] $Elasticsearch,
    # Compara o envio do resumo por SMTP de laboratorio (sem HTTP).
    [switch] $Mailer,
    # Compara routes, cache, schema_cache e i18n extract (sem HTTP).
    [switch] $Manutencao,
    # Compara a recomputacao de contadores em uma base ficticia (sem HTTP).
    [switch] $CounterCache,
    # Composer usado pelo bake plugin do CakePHP.
    [string] $Composer = 'D:/php/php8510/composer.phar',
    # Copia do esqueleto CakePHP 5.4.5 com vendor instalado.
    [string] $Cake = '',
    # Variaveis de ambiente extras para os dois servidores, por banco.
    [hashtable] $Ambiente = @{},
    # Executavel PHP 8.2 com intl, mbstring, openssl e pdo_mysql em ext.
    [string] $Php = 'D:/php/php8223/php.exe',
    # Mantem os servidores ativos ate Enter, para inspecao manual.
    [switch] $Pausar
)

$ErrorActionPreference = 'Stop'
$projeto = Split-Path $PSScriptRoot
Set-Location $projeto

if (!$Cake) {
    $candidatos = @(Get-ChildItem $env:TEMP -Directory -Filter 'vereda-paridade-*' -ErrorAction SilentlyContinue |
        Sort-Object LastWriteTime -Descending | ForEach-Object { Join-Path $_.FullName 'cake' })
    $candidatos += Join-Path $env:LOCALAPPDATA 'Vereda/cake-cms'
    $Cake = $candidatos | Where-Object { Test-Path -LiteralPath (Join-Path $_ 'vendor/autoload.php') } | Select-Object -First 1
}
if (!$Cake -or !(Test-Path -LiteralPath (Join-Path $Cake 'vendor/autoload.php'))) { throw 'Copia de laboratorio do Cake indisponivel.' }
$lab = Split-Path $Cake
$logs = Join-Path $lab 'logs-validar-cms'
$null = New-Item -ItemType Directory -Path $logs -Force

# Sincroniza a referencia: o repositorio e a fonte; a copia so tem vendor e tmp.
Copy-Item reference/cakephp/src/* (Join-Path $Cake 'src') -Recurse -Force
Copy-Item reference/cakephp/config/*.php (Join-Path $Cake 'config') -Force
$null = New-Item -ItemType Directory -Path (Join-Path $Cake 'config/Migrations') -Force
Copy-Item reference/cakephp/config/Migrations/*.php (Join-Path $Cake 'config/Migrations') -Force
Copy-Item reference/cakephp/templates/* (Join-Path $Cake 'templates') -Recurse -Force
$null = New-Item -ItemType Directory -Path (Join-Path $Cake 'plugins') -Force
Copy-Item reference/cakephp/plugins/* (Join-Path $Cake 'plugins') -Recurse -Force
Copy-Item reference/cakephp/webroot/* (Join-Path $Cake 'webroot') -Recurse -Force
Remove-Item (Join-Path $Cake 'tmp/cache/models/*') -Force -ErrorAction SilentlyContinue

$servidor = Join-Path $lab 'cms-validar.exe'
$consoleGo = Join-Path $lab 'cms-console-validar.exe'
go -C examples/cms build -o $servidor .
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
go -C examples/cms build -o $consoleGo ./cmd/cms
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
$smtpLab = Join-Path $lab 'cms-smtplab-validar.exe'
go -C examples/cms build -o $smtpLab ./cmd/smtplab
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
$migrateGo = Join-Path $lab 'cms-migrate-validar.exe'
go -C examples/cms build -o $migrateGo ./cmd/migrate
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

function Get-FreePort {
    $listener = [System.Net.Sockets.TcpListener]::new([System.Net.IPAddress]::Loopback, 0)
    $listener.Start()
    try { return $listener.LocalEndpoint.Port } finally { $listener.Stop() }
}

$dll = Join-Path $env:LOCALAPPDATA 'Vereda/php-drivers512/Windows/php_pdo_sqlsrv_82_ts_x64.dll'
$phpExt = Join-Path (Split-Path $Php) 'ext'
$phpBase = @('-n', '-d', "extension_dir=$phpExt", '-d', 'extension=intl', '-d', 'extension=mbstring',
    '-d', 'extension=openssl', '-d', 'extension=pdo_mysql', '-d', "extension=$dll")

if ($Elasticsearch) { & "$PSScriptRoot/elasticsearch-local.ps1" }

foreach ($banco in $Bancos) {
    $base = 'vereda_teste_' + [guid]::NewGuid().ToString('N').Substring(0, 12)
    Write-Output "== $banco, base $base"
    & "./scripts/$banco-local.ps1" -BancoTeste $base
    if ($Ambiente.ContainsKey($banco)) {
        foreach ($item in $Ambiente[$banco].GetEnumerator()) { Set-Item "Env:$($item.Key)" $item.Value }
    }

    if ($BakeApp -and $banco -eq $Bancos[0]) {
        $phpArgs = $phpBase | ForEach-Object { "--console-php-arg=$_" }
        python -u scripts/comparar-artigos.py --bake-app --console-cake $Cake --console-php $Php --composer $Composer @phpArgs
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    }
    if ($Migracoes) {
        $phpArgs = $phpBase | ForEach-Object { "--console-php-arg=$_" }
        python -u scripts/comparar-artigos.py --migracoes --migracoes-go $migrateGo --console-cake $Cake --console-php $Php --banco $banco --base-teste $base @phpArgs
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    }
    if ($Manutencao) {
        $phpArgs = $phpBase | ForEach-Object { "--console-php-arg=$_" }
        python -u scripts/comparar-artigos.py --manutencao --banco $banco --servidor-go $servidor --console-go $consoleGo --console-cake $Cake --console-php $Php @phpArgs
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    }
    if ($CounterCache) {
        $phpArgs = $phpBase | ForEach-Object { "--console-php-arg=$_" }
        python -u scripts/comparar-artigos.py --counter-cache --banco $banco --base-teste $base --servidor-go $servidor --console-cake $Cake --console-php $Php @phpArgs
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    }
    if ($Mailer) {
        $phpArgs = $phpBase | ForEach-Object { "--console-php-arg=$_" }
        python -u scripts/comparar-artigos.py --mailer --smtp-lab $smtpLab --console-go $consoleGo --console-cake $Cake --console-php $Php @phpArgs
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    }
    if ($Locks) {
        $phpArgs = $phpBase | ForEach-Object { "--console-php-arg=$_" }
        python -u scripts/comparar-artigos.py --locks --console-go $consoleGo --console-cake $Cake --console-php $Php @phpArgs
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    }
    if ($Fila) {
        $phpArgs = $phpBase | ForEach-Object { "--console-php-arg=$_" }
        python -u scripts/comparar-artigos.py --fila --console-go $consoleGo --console-cake $Cake --console-php $Php @phpArgs
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    }
    if ($Elasticsearch) {
        $phpArgs = $phpBase | ForEach-Object { "--console-php-arg=$_" }
        python -u scripts/comparar-artigos.py --elasticsearch $env:CMS_ELASTICSEARCH_URL --console-go $consoleGo --console-cake $Cake --console-php $Php @phpArgs
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    }
    if ($Console) {
        $phpArgs = $phpBase | ForEach-Object { "--console-php-arg=$_" }
        python -u scripts/comparar-artigos.py --console --console-go $consoleGo --console-cake $Cake --console-php $Php @phpArgs
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    }
    if ($Comparar.Count -eq 0) { continue }

    $goPort = Get-FreePort
    $cakePort = Get-FreePort
    $env:CMS_HTTP_ADDR = "127.0.0.1:$goPort"
    # Cada aplicacao tem a propria pasta de cache, dividida entre servidor e console.
    $cacheGo = Join-Path $lab "cache-go-$banco"
    $cacheCake = Join-Path $lab "cache-cake-$banco"
    Remove-Item $cacheGo, $cacheCake -Recurse -Force -ErrorAction SilentlyContinue
    $env:CMS_CACHE_DURATION = '3s'
    # Destinos de log em arquivos, um conjunto por aplicacao.
    $logGo = Join-Path $lab "logs-go-$banco"
    $logCake = Join-Path $lab "logs-cake-$banco"
    if ($Comparar -contains '--logs' -or $Comparar -contains '--diagnosticos-http') { $env:VEREDA_HTTP_DIAGNOSTICS = '1' }
    $apps = @()
    try {
        $env:CMS_CACHE_DIR = $cacheGo
        $env:CMS_LOG_DIR = $logGo
        $apps += Start-Process -FilePath $servidor -WindowStyle Hidden -PassThru `
            -RedirectStandardError (Join-Path $logs "go-$banco.err") -RedirectStandardOutput (Join-Path $logs "go-$banco.out")
        $env:CMS_CACHE_DIR = $cacheCake
        $env:CMS_LOG_DIR = $logCake
        $apps += Start-Process -FilePath $Php -ArgumentList ($phpBase + @('-S', "127.0.0.1:$cakePort", '-t', 'webroot', 'webroot/index.php')) `
            -WorkingDirectory $Cake -WindowStyle Hidden -PassThru `
            -RedirectStandardError (Join-Path $logs "cake-$banco.err") -RedirectStandardOutput (Join-Path $logs "cake-$banco.out")
        foreach ($port in $goPort, $cakePort) {
            $pronto = $false
            for ($i = 0; $i -lt 40 -and !$pronto; $i++) {
                try {
                    $pronto = (Invoke-WebRequest -UseBasicParsing -Headers @{ Accept = 'application/json' } -TimeoutSec 2 "http://127.0.0.1:$port/articles").StatusCode -eq 200
                } catch { Start-Sleep -Milliseconds 300 }
            }
            if (!$pronto) { throw "A aplicacao na porta $port nao respondeu. Veja $logs." }
        }
        Remove-Item Env:CMS_CACHE_DIR, Env:CMS_LOG_DIR
        $phpArgs = $phpBase | ForEach-Object { "--console-php-arg=$_" }
        python -u scripts/comparar-artigos.py --go $goPort --cake $cakePort --banco $banco --base-teste $base @Comparar `
            --console-go $consoleGo --console-cake $Cake --console-php $Php --cache-go-dir $cacheGo --cache-cake-dir $cacheCake --cache-duracao 3 --log-go-dir $logGo --log-cake-dir $logCake @phpArgs
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
        if ($Pausar) { Read-Host "Go em $goPort, Cake em $cakePort. Enter encerra" | Out-Null }
    } finally {
        foreach ($app in $apps) { if (!$app.HasExited) { Stop-Process -Id $app.Id -ErrorAction SilentlyContinue } }
    }
}
