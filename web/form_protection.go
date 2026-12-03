package web

import (
	"crypto/hmac"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"

	"github.com/gabrielsouto/vereda/view"
)

// FormProtection valida a ação, os campos e os valores fixos de um formulário.
// Instale depois de CSRF e renderize {{formToken}} dentro da tag form.
type FormProtection struct {
	Key      []byte
	Required []string
	Optional []string
	Locked   map[string]string
}

// Middleware atua na tela que recebe GET para renderizar e POST para enviar.
func (f FormProtection) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		csrf := view.CSRFToken(r.Context())
		if csrf == "" || len(f.Key) == 0 {
			http.Error(w, "Proteção de formulário não inicializada", http.StatusInternalServerError)
			return
		}
		// A assinatura pertence a esta ação e ao cookie do navegador.
		payload, _ := json.Marshal([]string{"web.FormProtection", r.URL.RequestURI(), csrf})
		token := (Session[string]{Key: f.Key}).signature(string(payload))
		if r.Method == http.MethodPost {
			r.Body = http.MaxBytesReader(w, r.Body, maxBody)
			if err := r.ParseForm(); err != nil || !f.matches(r.PostForm, token) {
				http.Error(w, "Formulário alterado", http.StatusBadRequest)
				return
			}
		}
		next.ServeHTTP(w, r.WithContext(view.WithFormToken(r.Context(), token)))
	})
}

func (f FormProtection) matches(values url.Values, want string) bool {
	tokens := values["_formToken"]
	if len(tokens) != 1 || !hmac.Equal([]byte(tokens[0]), []byte(want)) {
		return false
	}
	for _, name := range f.Required {
		if len(values[name]) == 0 {
			return false
		}
	}
	for name, expected := range f.Locked {
		if found := values[name]; len(found) != 1 || found[0] != expected {
			return false
		}
	}
	for name := range values {
		if _, locked := f.Locked[name]; locked || name == "_csrfToken" || name == "_formToken" {
			continue
		}
		if !slices.Contains(f.Required, name) && !slices.Contains(f.Optional, name) {
			return false
		}
	}
	return true
}
