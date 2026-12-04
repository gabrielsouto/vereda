# Prepara o laboratório no Docker Desktop e configura o DSN na sessão atual.
# As credenciais ficam protegidas pelo usuário Windows, fora do repositório.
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

function Invoke-LabSql([string] $database, [string] $batch) {
    # Sem aspas duplas dentro do comando: o Windows PowerShell 5.1 as remove ao chamar o docker.
    # A senha gerada e os nomes dos bancos só têm letras, dígitos e sublinhado.
    # O sed descarta o BOM UTF-8 que alguns consoles acrescentam ao pipe; o sqlcmd o trataria como SQL.
    $batch | docker compose -f $compose exec -T sqlserver sh -c 'export SQLCMDPASSWORD=$MSSQL_SA_PASSWORD; sed ''1s/^\xEF\xBB\xBF//'' | /opt/mssql-tools18/bin/sqlcmd -S localhost -U sa -C -b -x -d $1' sh $database
    if ($LASTEXITCODE -ne 0) { throw "Falha ao preparar o banco $database." }
}

$env:VEREDA_SA_PASSWORD = Get-LabPassword 'sa'
# O compose exige as senhas de todos os serviços, mesmo subindo só o SQL Server.
$env:VEREDA_MYSQL_ROOT_PASSWORD = Get-LabPassword 'mysql_root'
try {
    docker compose -f $compose up -d sqlserver
    if ($LASTEXITCODE -ne 0) { throw 'Falha ao iniciar SQL Server.' }
    $deadline = [DateTime]::UtcNow.AddMinutes(3)
    do {
        docker compose -f $compose exec -T sqlserver sh -c 'export SQLCMDPASSWORD=$MSSQL_SA_PASSWORD; exec /opt/mssql-tools18/bin/sqlcmd -S localhost -U sa -C -b -l 2 -Q ''SELECT 1''' *> $null
        if ($LASTEXITCODE -eq 0) { break }
        if ([DateTime]::UtcNow -ge $deadline) { throw 'SQL Server indisponível após três minutos.' }
        Start-Sleep -Seconds 2
    } while ($true)

    # As aplicações conectam como vereda_app: leitura de users e leitura e escrita em articles.
    $app = Get-LabPassword 'vereda_app'
    $database = if ($BancoTeste) { $BancoTeste } elseif ($ListaVazia) { 'vereda_cms_empty' } else { 'vereda_cms' }
    Invoke-LabSql 'master' @"
IF DB_ID('$database') IS NULL CREATE DATABASE [$database];
GO
IF SUSER_ID('vereda_app') IS NULL CREATE LOGIN vereda_app WITH PASSWORD = '$app';
"@
    $schema = Get-Content -Raw (Join-Path $project 'examples/cms/data/schema.sql')
    $slugMigration = Get-Content -Raw (Join-Path $project 'examples/cms/data/sqlserver/001_article_slug.sql')
    $identityMigration = Get-Content -Raw (Join-Path $project 'examples/cms/data/sqlserver/002_article_identity.sql')
    $tagsMigration = Get-Content -Raw (Join-Path $project 'examples/cms/data/sqlserver/003_tags.sql')
    $passwordMigration = Get-Content -Raw (Join-Path $project 'examples/cms/data/sqlserver/004_users_password.sql')
    $timestampMigration = Get-Content -Raw (Join-Path $project 'examples/cms/data/sqlserver/005_articles_timestamp.sql')
    $counterMigration = Get-Content -Raw (Join-Path $project 'examples/cms/data/sqlserver/006_article_count.sql')
    $categoriesMigration = Get-Content -Raw (Join-Path $project 'examples/cms/data/sqlserver/007_categories.sql')
    $translationsMigration = Get-Content -Raw (Join-Path $project 'examples/cms/data/sqlserver/008_articles_translations.sql')
    $categoryScopesMigration = Get-Content -Raw (Join-Path $project 'examples/cms/data/sqlserver/009_category_scopes.sql')
    $editorialNotesMigration = Get-Content -Raw (Join-Path $project 'examples/cms/data/sqlserver/010_editorial_notes.sql')
    $locksMigration = Get-Content -Raw (Join-Path $project 'examples/cms/data/sqlserver/011_locks.sql')
    $jobsMigration = Get-Content -Raw (Join-Path $project 'examples/cms/data/sqlserver/012_jobs.sql')
    $seed = if (!$ListaVazia) { Get-Content -Raw (Join-Path $project 'examples/cms/data/seed.sql') }
    Invoke-LabSql $database @"
SET XACT_ABORT ON;
BEGIN TRANSACTION;
$slugMigration
GO
IF OBJECT_ID('dbo.articles') IS NULL AND OBJECT_ID('dbo.users') IS NULL
BEGIN
$schema
$seed
END;
GO
$identityMigration
GO
$tagsMigration
GO
$passwordMigration
GO
$timestampMigration
GO
$counterMigration
GO
$categoriesMigration
GO
$translationsMigration
GO
$categoryScopesMigration
GO
$editorialNotesMigration
GO
$locksMigration
GO
$jobsMigration
GO
IF USER_ID('vereda_app') IS NULL CREATE USER vereda_app FOR LOGIN vereda_app;
GRANT SELECT ON dbo.users TO vereda_app;
GRANT UPDATE ON dbo.users (article_count, editorial_total, editorial_open, editorial_priority) TO vereda_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON dbo.articles TO vereda_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON dbo.tags TO vereda_app;
GRANT SELECT, INSERT, DELETE ON dbo.articles_tags TO vereda_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON dbo.categories TO vereda_app;
GRANT SELECT, UPDATE ON dbo.tree_locks TO vereda_app;
GRANT SELECT, INSERT, UPDATE ON dbo.articles_translations TO vereda_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON dbo.editorial_notes TO vereda_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON dbo.vereda_locks TO vereda_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON dbo.vereda_jobs TO vereda_app;
COMMIT;
SELECT CAST(SERVERPROPERTY('Edition') AS varchar(80)) AS edition,
       CAST(SERVERPROPERTY('ProductVersion') AS varchar(30)) AS build;
"@
    $env:CMS_SQLSERVER_DSN = "sqlserver://vereda_app:${app}@127.0.0.1:11433?database=$database&encrypt=true&TrustServerCertificate=true"
    # Salt fixo do CakePHP de referência. O Cake assina o cookie csrfToken com ele;
    # um salt novo a cada início invalida o cookie que o navegador já guardou.
    $env:SECURITY_SALT = Get-LabPassword 'cake_salt'
    # Chave da sessão do Go: fixa, para o login sobreviver a reinícios do servidor.
    $env:SESSION_KEY = Get-LabPassword 'session_key'
    # Na mesma sessão, a conexão do MySQL teria prioridade no CakePHP.
    Remove-Item Env:CMS_MYSQL_DSN, Env:CMS_MYSQL_URL -ErrorAction SilentlyContinue
} finally {
    Remove-Item Env:VEREDA_SA_PASSWORD -ErrorAction SilentlyContinue
    Remove-Item Env:VEREDA_MYSQL_ROOT_PASSWORD -ErrorAction SilentlyContinue
}
