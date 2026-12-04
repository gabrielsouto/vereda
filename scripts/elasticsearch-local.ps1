$ErrorActionPreference = 'Stop'
$name = 'vereda-elasticsearch-1'
$image = 'docker.elastic.co/elasticsearch/elasticsearch:9.2.3'
$endpoint = 'http://127.0.0.1:19200'
$existing = docker ps -a --filter "name=^/$name$" --format '{{.Names}}'
if ($LASTEXITCODE -ne 0) { throw 'Falha ao consultar o Docker.' }
if ($existing -eq $name) {
    docker start $name | Out-Null
} else {
    $options = @('run','-d','--name',$name,'-p','127.0.0.1:19200:9200','--memory','1g','-e','discovery.type=single-node','-e','xpack.security.enabled=false','-e','node.store.allow_mmap=false','-e','ES_JAVA_OPTS=-Xms256m -Xmx256m',$image)
    docker @options | Out-Null
}
if ($LASTEXITCODE -ne 0) { throw 'Falha ao iniciar o Elasticsearch de laboratório.' }
$deadline = [DateTime]::UtcNow.AddSeconds(90)
while ([DateTime]::UtcNow -lt $deadline) {
    try {
        $health = Invoke-RestMethod -Uri "$endpoint/_cluster/health?wait_for_status=yellow&timeout=2s" -TimeoutSec 4
        if ($health.status -in 'green', 'yellow') {
            $env:CMS_ELASTICSEARCH_URL = $endpoint
            Write-Output "Elasticsearch de laboratório em $endpoint ($($health.status))."
            return
        }
    } catch {
        Start-Sleep -Seconds 1
    }
}
throw "Elasticsearch sem resposta. Consulte docker logs $name."
