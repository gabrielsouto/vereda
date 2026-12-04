# Instalação padrão do CakePHP usada na comparação

O esqueleto é `cakephp/app` 5.4.0. Os manifestos Composer desta pasta fixam o núcleo em 5.4.5 e as dependências da instalação observada. Use PHP 8.5 para reproduzir este lock, que inclui PHPUnit 13 no ambiente de desenvolvimento. Os projetos abaixo devem ficar em diretórios novos, fora do repositório.

```powershell
$dev = Join-Path $env:TEMP ('cake-dev-' + [guid]::NewGuid())
$producao = Join-Path $env:TEMP ('cake-prod-' + [guid]::NewGuid())
composer create-project --no-install --no-scripts --no-interaction cakephp/app $dev 5.4.0
composer create-project --no-install --no-scripts --no-interaction cakephp/app $producao 5.4.0
Copy-Item reference/cake-standard/composer.json,reference/cake-standard/composer.lock -Destination $dev
Copy-Item reference/cake-standard/composer.json,reference/cake-standard/composer.lock -Destination $producao
composer --working-dir=$dev install --no-interaction
composer --working-dir=$producao install --no-dev --no-interaction
composer --working-dir=$dev check
python scripts/inventariar-cake-standard.py $dev (Join-Path $env:TEMP vereda-inventario-cake.json) --producao $producao
```

O relatório JSON inclui dependências, arquivos do esqueleto com SHA-256, comandos com a ajuda completa nos dois ambientes e declarações públicas ou protegidas dos pacotes voltados à aplicação. O script exige os manifestos fixados e verifica se cada instalação tem o perfil de dependências esperado. Símbolos marcados `@internal` e a configuração local criada pelo Composer ficam fora do relatório. O campo `item` liga cada entrada à frente responsável. A presença no inventário registra a superfície a verificar, e a evidência de equivalência é produzida no aceite de cada frente. Veja [o roteiro](../../docs/paridade-instalacao-cakephp.md).
