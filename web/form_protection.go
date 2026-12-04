package web

import (
	"crypto/hmac"
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	"github.com/gabrielsouto/vereda/view"
)

// FormProtection valida a ação, os campos e os valores fixos de um formulário.
// Instale depois de CSRF e renderize {{formToken}} dentro da tag form.
type FormProtection struct {
	Key      []byte
	Required []string
	Optional []string
	Locked   map[string]string
	// Unlocked permite omitir ou acrescentar um campo dinâmico, inclusive
	// seus descendentes. Use notação pontuada, como "editor.labels".
	Unlocked []string
	// SessionBinding vincula o token a uma sessão ativa quando configurado.
	SessionBinding func(*http.Request) (string, error)
	// OnFailure personaliza a resposta quando os campos ou o token divergem.
	OnFailure http.Handler
}

// Middleware atua na tela que renderiza e recebe o formulário na mesma URL.
func (f FormProtection) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		csrf := view.CSRFToken(r.Context())
		if csrf == "" || len(f.Key) == 0 {
			http.Error(w, "Proteção de formulário não inicializada", http.StatusInternalServerError)
			return
		}
		parts := []string{"web.FormProtection", r.URL.RequestURI(), csrf}
		if f.SessionBinding != nil {
			binding, err := f.SessionBinding(r)
			if err != nil {
				http.Error(w, "Não foi possível consultar a sessão do formulário", http.StatusInternalServerError)
				return
			}
			if binding == "" {
				f.reject(w, r)
				return
			}
			parts = append(parts, binding)
		}
		payload, _ := json.Marshal(parts)
		token := (Session[string]{Key: f.Key}).signature(string(payload))
		switch r.Method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
			if err := parseProtectedForm(w, r); err != nil || !f.matches(r, token) {
				f.reject(w, r)
				return
			}
		}
		next.ServeHTTP(w, r.WithContext(view.WithFormToken(r.Context(), token)))
	})
}

func (f FormProtection) reject(w http.ResponseWriter, r *http.Request) {
	if f.OnFailure != nil {
		f.OnFailure.ServeHTTP(w, r)
		return
	}
	http.Error(w, "Formulário alterado", http.StatusBadRequest)
}

func (f FormProtection) matches(r *http.Request, want string) bool {
	values := r.PostForm
	files := r.MultipartForm
	tokens := values["_formToken"]
	if len(tokens) != 1 || !hmac.Equal([]byte(tokens[0]), []byte(want)) {
		return false
	}
	for _, name := range f.Required {
		if len(values[name]) == 0 && (files == nil || len(files.File[name]) == 0) {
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
		if !f.accepts(name) {
			return false
		}
	}
	if files != nil {
		for name := range files.File {
			if _, locked := f.Locked[name]; locked || !f.accepts(name) {
				return false
			}
		}
	}
	return true
}

func (f FormProtection) accepts(name string) bool {
	if slices.Contains(f.Required, name) || slices.Contains(f.Optional, name) {
		return true
	}
	for _, field := range f.Unlocked {
		parts := strings.Split(field, ".")
		root := parts[0]
		if root == "" {
			continue
		}
		if len(parts) > 1 {
			root += "[" + strings.Join(parts[1:], "][") + "]"
		}
		if name == root || strings.HasPrefix(name, root+"[") {
			return true
		}
	}
	return false
}
