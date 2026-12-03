# Compara Go e CakePHP em bases ficticias descartaveis do laboratorio.
param(
    [ValidateSet('ambos', 'sqlserver', 'mysql')]
    [string] $Motor = 'ambos',
    [ValidateRange(8, 100000)]
    [int] $Livros = 40
)

$ErrorActionPreference = 'Stop'
$projeto = Split-Path $PSScriptRoot
$motores = if ($Motor -eq 'ambos') { 'sqlserver', 'mysql' } else { $Motor }
$dockerfiles = [ordered]@{
    go   = 'examples/livraria/Dockerfile'
    cake = 'reference/livraria/Dockerfile'
}

function Wait-Livraria([int] $Porta) {
    $url = "http://127.0.0.1:$Porta/livros?limit=1"
    $limite = [DateTime]::UtcNow.AddSeconds(30)
    do {
        try {
            $null = Invoke-WebRequest -Uri $url -UseBasicParsing -TimeoutSec 2
            return
        } catch {
            if ([DateTime]::UtcNow -ge $limite) { throw "A livraria na porta $Porta ficou indisponivel: $_" }
            Start-Sleep -Milliseconds 500
        }
    } while ($true)
}

# A preparacao publica variaveis no processo. Preserve a sessao de quem chamou.
$ambiente = @{}
foreach ($nome in @('LIVRARIA_SQLSERVER_DSN', 'LIVRARIA_MYSQL_DSN', 'LIVRARIA_MYSQL_URL', 'LIVRARIA_ESCRITA',
        'CMS_SQLSERVER_DSN', 'CMS_MYSQL_DSN', 'CMS_MYSQL_URL', 'SESSION_KEY', 'SECURITY_SALT',
        'VEREDA_SA_PASSWORD', 'VEREDA_MYSQL_ROOT_PASSWORD')) {
    $ambiente[$nome] = [Environment]::GetEnvironmentVariable($nome)
}

Push-Location -LiteralPath $projeto
try {
    foreach ($stack in $dockerfiles.Keys) {
        docker build -f $dockerfiles[$stack] -t "vereda-livraria-${stack}:cadastro" .
        if ($LASTEXITCODE -ne 0) { throw "Falha ao construir a imagem de $stack." }
    }

    foreach ($banco in $motores) {
        Write-Host "Validando Go e CakePHP com $banco."
        $base = 'livraria_teste_' + [guid]::NewGuid().ToString('N').Substring(0, 12)
        & "$PSScriptRoot/livraria-local.ps1" -Motor $banco -Base $base -Livros $Livros -Escrita
        if ($banco -eq 'sqlserver') {
            $env:LIVRARIA_SQLSERVER_DSN = $env:LIVRARIA_SQLSERVER_DSN.Replace('127.0.0.1:11433', 'sqlserver:1433')
            $conexao = @{ go = 'LIVRARIA_SQLSERVER_DSN'; cake = 'LIVRARIA_SQLSERVER_DSN' }
        } else {
            $env:LIVRARIA_MYSQL_DSN = $env:LIVRARIA_MYSQL_DSN.Replace('127.0.0.1:13306', 'mysql:3306')
            $env:LIVRARIA_MYSQL_URL = $env:LIVRARIA_MYSQL_URL.Replace('127.0.0.1:13306', 'mysql:3306')
            $conexao = @{ go = 'LIVRARIA_MYSQL_DSN'; cake = 'LIVRARIA_MYSQL_URL' }
        }

        $sufixo = [guid]::NewGuid().ToString('N').Substring(0, 12)
        $containers = @()
        $portas = @{}
        try {
            foreach ($stack in $dockerfiles.Keys) {
                $nome = "vereda-validar-livraria-$stack-$sufixo"
                $null = docker create --name $nome --network vereda_default -p 127.0.0.1::8080 `
                    -e $conexao[$stack] -e LIVRARIA_ESCRITA "vereda-livraria-${stack}:cadastro"
                if ($LASTEXITCODE -ne 0) { throw "Falha ao criar $nome." }
                $containers += $nome
                $null = docker start $nome
                if ($LASTEXITCODE -ne 0) { throw "Falha ao iniciar $nome." }
                $endereco = docker port $nome 8080/tcp
                if ($LASTEXITCODE -ne 0 -or $endereco -notmatch '^127\.0\.0\.1:(\d+)$') {
                    throw "Falha ao localizar a porta publicada por $nome."
                }
                $portas[$stack] = [int] $Matches[1]
            }

            Wait-Livraria $portas.go
            Wait-Livraria $portas.cake
            python scripts/comparar-livraria.py --go $portas.go --cake $portas.cake --livros $Livros --relatorios --precos --movimentos --escrita --tarifas --grafos --banco $banco --base-teste $base
            if ($LASTEXITCODE -ne 0) { throw "A comparacao falhou em $banco." }
        } finally {
            if ($containers.Count) {
                docker rm -f @containers | Out-Null
                if ($LASTEXITCODE -ne 0) { Write-Warning 'Falha ao remover os containers temporarios.' }
            }
        }
    }
} finally {
    Pop-Location
    foreach ($variavel in $ambiente.GetEnumerator()) {
        if ($null -eq $variavel.Value) {
            Remove-Item -LiteralPath "Env:$($variavel.Key)" -ErrorAction SilentlyContinue
        } else {
            Set-Item -LiteralPath "Env:$($variavel.Key)" -Value $variavel.Value
        }
    }
}
