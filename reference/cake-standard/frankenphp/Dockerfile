# O CLI do Cake precisa de intl. O servidor HTTP usa o FrankenPHP da imagem.
FROM dunglas/frankenphp:1-php8.5-alpine@sha256:8870212ca8490c94509d5410f6bd7414298234b515b13d5bf68eb0f09a742414
RUN apk add --no-cache php85 php85-ctype php85-dom php85-iconv php85-intl \
    php85-mbstring php85-openssl php85-pdo_sqlite php85-session php85-simplexml \
    php85-tokenizer php85-xml php85-xmlwriter
