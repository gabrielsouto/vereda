# Prepara o MySQL 8.4 do laboratório no Docker Desktop e configura as conexões
# na sessão atual: CMS_MYSQL_DSN para o Go e CMS_MYSQL_URL para o CakePHP.
# As senhas ficam protegidas pelo usuário Windows, fora do repositório.
param(
    [switch] $ListaVazia,
    [ValidatePattern('(?-i:\Avereda_teste_[0-9a-f]{12}\z)')]
    [string] $BancoTeste
)

$ErrorActionPreference = 'Stop'
$project = Split-Path $PSScriptRoot
$compose = Join-Path $project 'compose.yaml'
$configDir = Join-Path $env:LOCALAPPDATA 'Vereda'
$null = New-Item -Path $configDir -ItemType Directory -Force

function Get-LabPassword([string] $role) {
    $path = Join-Path $configDir "sqlserver-2025-$role.xml"
    if (!(Test-Path -LiteralPath $path)) {
        $bytes = [byte[]]::new(32)
        $rng = [Security.Cryptography.RandomNumberGenerator]::Create()
        try { $rng.GetBytes($bytes) } finally { $rng.Dispose() }
        $secret = 'V9a' + [BitConverter]::ToString($bytes).Replace('-', '')
        $credential = [pscredential]::new($role, (ConvertTo-SecureString $secret -AsPlainText -Force))
        $credential | Export-Clixml -LiteralPath $path -NoClobber
    }
    return (Import-Clixml -LiteralPath $path).GetNetworkCredential().Password
}

# Executa SQL como root no contêiner e devolve as linhas, sem cabeçalho.
# Sem aspas duplas no comando: o Windows PowerShell 5.1 as descarta ao chamar o docker.
function Invoke-LabMySql([string] $database, [string] $batch) {
    $out = $batch | docker compose -f $compose exec -T mysql sh -c 'export MYSQL_PWD=$MYSQL_ROOT_PASSWORD; sed ''1s/^\xEF\xBB\xBF//'' | mysql -uroot -h127.0.0.1 -N -B --default-character-set=utf8mb4 $1 2>&1' sh $database
    $code = $LASTEXITCODE
    $out = @($out | Where-Object { $_ -notmatch 'Using a password' })
    if ($code -ne 0) { throw "Falha no MySQL ($database): $out" }
    return $out
}

# O compose exige as duas senhas, mesmo subindo só o MySQL.
$env:VEREDA_SA_PASSWORD = Get-LabPassword 'sa'
$env:VEREDA_MYSQL_ROOT_PASSWORD = Get-LabPassword 'mysql_root'
try {
    docker compose -f $compose up -d mysql
    if ($LASTEXITCODE -ne 0) { throw 'Falha ao iniciar o MySQL.' }
    # Na primeira execução, o contêiner inicializa sem rede e reinicia; o TCP só responde no fim.
    $deadline = [DateTime]::UtcNow.AddMinutes(3)
    do {
        # No Windows PowerShell 5.1, stderr de um programa vira erro com 'Stop'; aqui ele é esperado.
        $ErrorActionPreference = 'Continue'
        docker compose -f $compose exec -T mysql sh -c 'export MYSQL_PWD=$MYSQL_ROOT_PASSWORD; mysql -uroot -h127.0.0.1 -e ''SELECT 1''' *> $null
        $ready = $LASTEXITCODE -eq 0
        $ErrorActionPreference = 'Stop'
        if ($ready) { break }
        if ([DateTime]::UtcNow -ge $deadline) { throw 'MySQL indisponível após três minutos.' }
        Start-Sleep -Seconds 2
    } while ($true)

    $app = Get-LabPassword 'mysql_app'
    $database = if ($BancoTeste) { $BancoTeste } elseif ($ListaVazia) { 'vereda_cms_empty' } else { 'vereda_cms' }
    Invoke-LabMySql '' @"
CREATE DATABASE IF NOT EXISTS $database CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
CREATE USER IF NOT EXISTS 'vereda_app'@'%' IDENTIFIED BY '$app';
GRANT SELECT, INSERT, UPDATE, DELETE ON $database.* TO 'vereda_app'@'%';
CREATE TABLE IF NOT EXISTS $database.vereda_migrations (name VARCHAR(191) NOT NULL PRIMARY KEY);
"@ | Out-Null

    # Esquema e dados na primeira vez; depois, cada migração de data/mysql uma única vez.
    $exists = Invoke-LabMySql $database "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = '$database' AND table_name = 'articles';"
    if ("$exists".Trim() -eq '0') {
        $batch = Get-Content -Raw (Join-Path $project 'examples/cms/data/schema.sql')
        if (!$ListaVazia) { $batch += "`n" + (Get-Content -Raw (Join-Path $project 'examples/cms/data/seed.sql')) }
        Invoke-LabMySql $database $batch | Out-Null
    }
    foreach ($file in Get-ChildItem (Join-Path $project 'examples/cms/data/mysql') -Filter *.sql | Sort-Object Name) {
        $done = Invoke-LabMySql $database "SELECT COUNT(*) FROM vereda_migrations WHERE name = '$($file.Name)';"
        if ("$done".Trim() -eq '0') {
            $sql = (Get-Content -Raw $file.FullName) + "`nINSERT INTO vereda_migrations (name) VALUES ('$($file.Name)');"
            Invoke-LabMySql $database $sql | Out-Null
            Write-Host "Migração aplicada: $($file.Name)"
        }
    }
    Invoke-LabMySql '' 'SELECT VERSION();'

    Remove-Item Env:CMS_SQLSERVER_DSN -ErrorAction SilentlyContinue
    $env:CMS_MYSQL_DSN = "vereda_app:${app}@tcp(127.0.0.1:13306)/${database}?parseTime=true"
    $env:CMS_MYSQL_URL = "mysql://vereda_app:${app}@127.0.0.1:13306/$database"
    $env:SECURITY_SALT = Get-LabPassword 'cake_salt'
    # Chave da sessão do Go: fixa, para o login sobreviver a reinícios do servidor.
    $env:SESSION_KEY = Get-LabPassword 'session_key'
} finally {
    Remove-Item Env:VEREDA_SA_PASSWORD -ErrorAction SilentlyContinue
    Remove-Item Env:VEREDA_MYSQL_ROOT_PASSWORD -ErrorAction SilentlyContinue
}
