package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/gabrielsouto/vereda/examples/cms/model/entity"
	"github.com/gabrielsouto/vereda/validation"
	"github.com/gabrielsouto/vereda/web"
)

type uploadedReceipt struct {
	Filename string `json:"filename"`
	Bytes    int64  `json:"bytes"`
	SHA256   string `json:"sha256"`
}

func registerHTTPPolicies(mux *http.ServeMux, auth web.Auth[entity.User]) {
	scoped := web.NewRouter(mux).Scope("/service", "service:")
	cors := web.CORS{
		Origins: []string{"https://redacao.example.org"},
		Methods: []string{http.MethodGet},
		Headers: []string{"Content-Type", "X-Request-ID"},
	}
	intake := scoped.Scope("/intake", "intake:").With(cors.Middleware, web.NewRateLimiter(2, time.Minute, nil).Middleware)
	catalog := scoped.Scope("/catalog", "catalog:").With(web.NewRateLimiter(4, time.Minute, nil).Middleware)
	status := func(scope string) http.Handler {
		return web.JSON(func(*http.Request) (map[string]string, error) {
			return map[string]string{"scope": scope}, nil
		})
	}
	intake.Handle("status", "GET /status", status("intake"))
	intake.Handle("preflight", "OPTIONS /status", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	catalog.Handle("status", "GET /status", status("catalog"))

	limits := web.UploadLimits{BodyBytes: 128 << 10, FileBytes: 64 << 10, MemoryBytes: 8 << 10, MaxFiles: 1}
	csrf := web.CSRF{Key: sessionKey, HeaderOnly: true}
	upload := csrf.Middleware(auth.Middleware(auth.Require(limits.Middleware(web.JSON(receiveUpload)))))
	mux.Handle("POST /service/intake/upload", upload)
}

func receiveUpload(r *http.Request) (uploadedReceipt, error) {
	result := uploadedReceipt{}
	file, header, err := r.FormFile("attachment")
	if errors.Is(err, http.ErrMissingFile) {
		return result, validation.Errors{"attachment": {"_required": "Informe o arquivo"}}
	}
	if err != nil {
		return result, err
	}
	defer file.Close()
	hash := sha256.New()
	size, err := io.Copy(hash, file)
	if err != nil {
		return result, err
	}
	filename := path.Base(strings.ReplaceAll(header.Filename, `\`, "/"))
	return uploadedReceipt{Filename: filename, Bytes: size, SHA256: hex.EncodeToString(hash.Sum(nil))}, nil
}
