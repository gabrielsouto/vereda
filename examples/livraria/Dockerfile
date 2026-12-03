# Use a raiz do repositório como contexto de build.
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
COPY examples/livraria/go.mod examples/livraria/go.sum ./examples/livraria/
RUN cd examples/livraria && go mod download
COPY orm orm
COPY event event
COPY web web
COPY auth auth
COPY validation validation
COPY view view
COPY examples/livraria examples/livraria
RUN cd examples/livraria && CGO_ENABLED=0 go build -o /livraria .

FROM alpine:3.24
COPY --from=build /livraria /usr/local/bin/livraria
ENV LIVRARIA_HTTP_ADDR=0.0.0.0:8080
ENTRYPOINT ["/usr/local/bin/livraria"]
