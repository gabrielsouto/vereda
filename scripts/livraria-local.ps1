# Cria uma base nova da livraria no Docker e configura a conexão na sessão.
param(
    [ValidateSet('sqlserver','mysql')]
    [string] $Motor = 'sqlserver',
    [ValidatePattern('(?-i:\Alivraria_teste_[0-9a-f]{12}\z)')]
    [string] $Base = ('livraria_teste_' + [guid]::NewGuid().ToString('N').Substring(0, 12)),
    [ValidateRange(4, 100000)]
    [int] $Livros = 20000,
    [switch] $Escrita
)

$ErrorActionPreference = 'Stop'
$project = Split-Path $PSScriptRoot
$configDir = Join-Path $env:LOCALAPPDATA 'Vereda'
$privilegios = if ($Escrita) { 'SELECT, INSERT, UPDATE, DELETE' } else { 'SELECT' }

function Read-LabPassword([string] $role) {
    $path = Join-Path $configDir "sqlserver-2025-$role.xml"
    return (Import-Clixml -LiteralPath $path).GetNetworkCredential().Password
}

# Reaproveita o contêiner e os logins do laboratório. Os comandos SQL pelo
# pipe descartam o BOM que o Windows PowerShell 5.1 pode enviar.
& "$PSScriptRoot/$Motor-local.ps1" -ListaVazia

if ($Motor -eq 'sqlserver') {
    "CREATE DATABASE [$Base];" | docker exec -i vereda-sqlserver-1 sh -c 'export SQLCMDPASSWORD=$MSSQL_SA_PASSWORD; sed ''1s/^\xEF\xBB\xBF//'' | /opt/mssql-tools18/bin/sqlcmd -U sa -S localhost -C -b -d master'
    if ($LASTEXITCODE -ne 0) { throw "Falha ao criar a base $Base." }
    $seedDsn = "sqlserver://sa:$(Read-LabPassword 'sa')@127.0.0.1:11433?database=$Base&encrypt=true&TrustServerCertificate=true"
} else {
    "CREATE DATABASE $Base CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci; GRANT ALL ON $Base.* TO 'vereda_app'@'%';" | docker exec -i vereda-mysql-1 sh -c 'export MYSQL_PWD=$MYSQL_ROOT_PASSWORD; sed ''1s/^\xEF\xBB\xBF//'' | mysql -uroot -h127.0.0.1'
    if ($LASTEXITCODE -ne 0) { throw "Falha ao criar a base $Base." }
    $seedDsn = $env:CMS_MYSQL_DSN.Replace('/vereda_cms_empty?', "/${Base}?")
}

$env:LIVRARIA_SQLSERVER_DSN = if ($Motor -eq 'sqlserver') { $seedDsn }
$env:LIVRARIA_MYSQL_DSN = if ($Motor -eq 'mysql') { $seedDsn }
try {
    go -C "$project/examples/livraria" run ./cmd/seed -livros $Livros
    if ($LASTEXITCODE -ne 0) { throw "Falha ao preencher a base $Base." }
} finally {
    Remove-Item Env:LIVRARIA_SQLSERVER_DSN, Env:LIVRARIA_MYSQL_DSN, Env:LIVRARIA_MYSQL_URL -ErrorAction SilentlyContinue
    if ($Motor -eq 'mysql') {
        "REVOKE ALL PRIVILEGES ON $Base.* FROM 'vereda_app'@'%'; GRANT $privilegios ON $Base.* TO 'vereda_app'@'%';" |
            docker exec -i vereda-mysql-1 sh -c 'export MYSQL_PWD=$MYSQL_ROOT_PASSWORD; sed ''1s/^\xEF\xBB\xBF//'' | mysql -uroot -h127.0.0.1'
        if ($LASTEXITCODE -ne 0) { throw "Falha ao configurar os privilégios na base $Base." }
    }
}

if ($Motor -eq 'sqlserver') {
    "CREATE USER vereda_app FOR LOGIN vereda_app; GRANT $privilegios ON SCHEMA::dbo TO vereda_app;" |
        docker exec -i vereda-sqlserver-1 sh -c 'export SQLCMDPASSWORD=$MSSQL_SA_PASSWORD; sed ''1s/^\xEF\xBB\xBF//'' | /opt/mssql-tools18/bin/sqlcmd -U sa -S localhost -C -b -d $1' sh $Base
    if ($LASTEXITCODE -ne 0) { throw "Falha ao configurar os privilégios na base $Base." }
    $env:LIVRARIA_SQLSERVER_DSN = $env:CMS_SQLSERVER_DSN.Replace('database=vereda_cms_empty', "database=$Base")
} else {
    $env:LIVRARIA_MYSQL_DSN = $seedDsn
    $env:LIVRARIA_MYSQL_URL = $env:CMS_MYSQL_URL.Replace('/vereda_cms_empty', "/$Base")
}
$env:LIVRARIA_ESCRITA = if ($Escrita) { '1' } else { '0' }
Write-Host "Base da livraria pronta: $Base ($Motor)."
