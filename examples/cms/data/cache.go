package data

import (
	"fmt"
	"os"
	"time"

	"github.com/gabrielsouto/vereda/cache"
)

// ArticlesGroup é o grupo invalidado depois de cada gravação de artigo.
const ArticlesGroup = "articles"

// CatalogCache monta a configuração "catalog", como o Cache::setConfig da
// referência. Com CMS_CACHE_DIR, usa arquivos nessa pasta e o servidor e o
// console compartilham o cache; sem ela, cada processo guarda em memória.
// CMS_CACHE_DURATION aceita durações Go, como 90s; o padrão é uma hora.
func CatalogCache() (*cache.Cache, error) {
	duration := time.Hour
	if value := os.Getenv("CMS_CACHE_DURATION"); value != "" {
		parsed, err := time.ParseDuration(value)
		if err != nil || parsed <= 0 {
			return nil, fmt.Errorf("CMS_CACHE_DURATION inválido %q", value)
		}
		duration = parsed
	}
	var store cache.Store = &cache.Memory{}
	if dir := os.Getenv("CMS_CACHE_DIR"); dir != "" {
		store = cache.File{Dir: dir}
	}
	return &cache.Cache{Name: "catalog", Store: store, Prefix: "cms_", Duration: duration, Groups: []string{ArticlesGroup}}, nil
}
