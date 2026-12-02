FROM composer:2 AS composer
FROM php:8.2-cli-bookworm

RUN curl -fsSLo /tmp/microsoft-prod.deb https://packages.microsoft.com/config/debian/12/packages-microsoft-prod.deb \
    && dpkg -i /tmp/microsoft-prod.deb \
    && apt-get update \
    && ACCEPT_EULA=Y apt-get install -y --no-install-recommends msodbcsql18 unixodbc-dev libicu-dev unzip \
    && rm -rf /var/lib/apt/lists/* /tmp/microsoft-prod.deb
RUN docker-php-ext-install -j2 intl opcache pdo_mysql
RUN curl -fsSLo /tmp/pdo_sqlsrv.tgz https://pecl.php.net/get/pdo_sqlsrv-5.12.0.tgz \
    && pecl install /tmp/pdo_sqlsrv.tgz \
    && docker-php-ext-enable pdo_sqlsrv \
    && rm /tmp/pdo_sqlsrv.tgz
RUN sed -i '/^\[ODBC Driver 18 for SQL Server\]/a CPTimeout=120' /etc/odbcinst.ini \
    && printf '\n[ODBC]\nPooling=Yes\n' >> /etc/odbcinst.ini

COPY --from=composer /usr/bin/composer /usr/local/bin/composer
WORKDIR /app
COPY reference/livraria/composer.json reference/livraria/composer.lock ./
RUN composer install --no-dev --no-interaction --no-progress --no-scripts
COPY reference/livraria/config config
COPY reference/livraria/src src
COPY reference/livraria/webroot webroot
COPY examples/livraria/cadastro/ui ui
ENV LIVRARIA_UI=/app/ui
ENV PHP_CLI_SERVER_WORKERS=4
CMD ["php", "-d", "opcache.enable_cli=1", "-S", "0.0.0.0:8080", "-t", "webroot", "webroot/index.php"]
