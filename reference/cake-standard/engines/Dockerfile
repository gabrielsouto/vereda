# PHP 8.5 com as extensões dos engines opcionais do CakePHP 5.4.5:
# RedisEngine (phpredis), MemcachedEngine (memcached) e ApcuEngine (apcu).
# Usado apenas pelos comparadores de cache e locks; monta a instalação
# padrão da referência em /app.
FROM php:8.5-cli
RUN apt-get update \
 && apt-get install -y --no-install-recommends libmemcached-dev zlib1g-dev libssl-dev libicu-dev libzip-dev \
 && pecl install redis memcached apcu \
 && docker-php-ext-enable redis memcached apcu \
 && docker-php-ext-install intl pdo_mysql \
 && echo "apc.enable_cli=1" > /usr/local/etc/php/conf.d/apcu-cli.ini \
 && rm -rf /var/lib/apt/lists/* /tmp/pear
WORKDIR /app
