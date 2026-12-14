package web

import (
	"crypto/rand"
	"crypto/subtle"
	"io"
	"mime"
	"net/http"
	"net/url"

	"github.com/gabrielsouto/vereda/view"
)

// CSRF exige um token enviado pelo formulário ou pelo cabeçalho X-CSRF-Token
// nas operações de escrita. O token deve coincidir com o do cookie assinado.
type CSRF struct {
	Key        []byte
	Secure     bool
	Skip       func(*http.Request) bool
	HeaderOnly bool // exige X-CSRF-Token sem ler o corpo
}

func (c CSRF) Middleware(next http.Handler) http.Handler {
	session := Session[string]{Name: "vereda_csrf", Key: c.Key, Secure: c.Secure}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, set := session.Read(r)
		safe := r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions
		if safe && !set {
			token = rand.Text()
			if err := session.Write(w, token); err != nil {
				http.Error(w, "Não foi possível inicializar a proteção do formulário", http.StatusInternalServerError)
				return
			}
		}
		if !safe && (c.Skip == nil || !c.Skip(r)) {
			if !set {
				http.Error(w, "Token do formulário inválido", http.StatusForbidden)
				return
			}
			sent := r.Header.Get("X-CSRF-Token")
			if !c.HeaderOnly && sent == "" {
				var err error
				previouslyParsed:=r.MultipartForm!=nil
				sent, err = submittedToken(w, r)
				if !previouslyParsed&&r.MultipartForm!=nil{defer r.MultipartForm.RemoveAll()}
				if err != nil {
					http.Error(w, "Formulário inválido", http.StatusBadRequest)
					return
				}
			}
			if subtle.ConstantTimeCompare([]byte(sent), []byte(token)) != 1 {
				http.Error(w, "Token do formulário inválido", http.StatusForbidden)
				return
			}
		}
		if safe {
			w.Header().Set("Cache-Control", "private, no-store")
		}
		next.ServeHTTP(w, r.WithContext(view.WithCSRF(r.Context(), token)))
	})
}

func submittedToken(w http.ResponseWriter, r *http.Request) (string, error) {
	if err := parseProtectedForm(w, r); err != nil {
		return "", err
	}
	return r.PostForm.Get("_csrfToken"), nil
}

func parseProtectedForm(w http.ResponseWriter, r *http.Request) error {
	contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	switch {
	case contentType == "multipart/form-data" && r.MultipartForm == nil:
		r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		return r.ParseMultipartForm(maxBody)
	case r.PostForm != nil:
		return nil
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	if r.Method != http.MethodDelete || contentType != "application/x-www-form-urlencoded" {
		return r.ParseForm()
	}
	// ParseForm só lê corpos URL-encoded nos métodos POST, PUT e PATCH.
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return err
	}
	r.PostForm, err = url.ParseQuery(string(body))
	if err != nil {
		return err
	}
	return r.ParseForm()
}
