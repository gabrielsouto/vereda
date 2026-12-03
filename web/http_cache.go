package web

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/gabrielsouto/vereda/event"
)

// CacheValidators descreve a versão de uma representação.
// ETag usa a sintaxe do cabeçalho HTTP, incluindo aspas.
type CacheValidators struct {
	ETag         string
	LastModified time.Time
}

func (v CacheValidators) Apply(headers http.Header) {
	if v.ETag != "" {
		headers.Set("ETag", v.ETag)
	}
	if !v.LastModified.IsZero() {
		headers.Set("Last-Modified", v.LastModified.UTC().Format(http.TimeFormat))
	}
}

// CheckHTTPCache entrega 304 antes da renderização quando os validadores do
// cliente correspondem aos da resposta para GET ou HEAD.
func CheckHTTPCache() Component {
	return Component{BeforeRender: func(_ context.Context, e *event.Event[*ControllerRequest]) error {
		current := e.Data
		response := &current.Response
		if response.Status != http.StatusOK || !notModified(current.Request, response.Header) {
			return nil
		}
		response.Status = http.StatusNotModified
		response.Body = nil
		response.Header.Del("Content-Type")
		response.Header.Del("Content-Length")
		if response.Header.Get("ETag") != "" {
			response.Header.Del("Last-Modified")
		}
		e.Stop()
		return nil
	}}
}

func notModified(request *http.Request, headers http.Header) bool {
	if request.Method != http.MethodGet && request.Method != http.MethodHead {
		return false
	}
	if headers.Get("ETag") == "" && headers.Get("Last-Modified") == "" {
		return false
	}
	if tags := request.Header.Values("If-None-Match"); len(tags) > 0 {
		return matchesETag(strings.Join(tags, ","), headers.Get("ETag"))
	}
	modified, err := http.ParseTime(headers.Get("Last-Modified"))
	if err != nil {
		return false
	}
	since, err := http.ParseTime(request.Header.Get("If-Modified-Since"))
	return err == nil && !modified.After(since)
}

func matchesETag(list, current string) bool {
	if strings.TrimSpace(list) == "*" {
		return true
	}
	current = strings.TrimPrefix(current, "W/")
	for list = strings.TrimSpace(list); list != ""; list = strings.TrimSpace(list) {
		tag := strings.TrimPrefix(list, "W/")
		if !strings.HasPrefix(tag, `"`) {
			return false
		}
		end := strings.IndexByte(tag[1:], '"') + 1
		if end == 0 {
			return false
		}
		rest := strings.TrimSpace(tag[end+1:])
		if rest != "" && !strings.HasPrefix(rest, ",") {
			return false
		}
		if tag[:end+1] == current {
			return true
		}
		if rest == "" {
			return false
		}
		list = rest[1:]
	}
	return false
}
