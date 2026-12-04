package web

import (
	"context"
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
	// Forms define os contratos por formulário quando a mesma URL recebe
	// vários envios. Use {{formTokenFor "nome"}} em cada formulário.
	Forms map[string]FormFields
	// SessionBinding vincula o token a uma sessão ativa quando configurado.
	SessionBinding func(*http.Request) (string, error)
	// OnFailure personaliza a resposta quando os campos ou o token divergem.
	OnFailure http.Handler
}

// FormFields define os campos de um formulário identificado por nome.
type FormFields struct {
	Required []string
	Optional []string
	Locked   map[string]string
	Unlocked []string
}

type submittedFormKey struct{}

// SubmittedForm devolve o nome do formulário aceito pelo middleware.
func SubmittedForm(r *http.Request) (string, bool) {
	name, ok := r.Context().Value(submittedFormKey{}).(string)
	return name, ok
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
		ctx := r.Context()
		tokens := f.tokens(parts)
		switch r.Method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
			if err := parseProtectedForm(w, r); err != nil {
				f.reject(w, r)
				return
			}
			name, ok := f.matchForm(r, tokens)
			if !ok {
				f.reject(w, r)
				return
			}
			if len(f.Forms) != 0 {
				ctx = context.WithValue(ctx, submittedFormKey{}, name)
			}
		}
		if len(f.Forms) == 0 {
			ctx = view.WithFormToken(ctx, tokens[""])
		} else {
			ctx = view.WithNamedFormTokens(ctx, tokens)
		}
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (f FormProtection) tokens(parts []string) map[string]string {
	signer := Session[string]{Key: f.Key}
	if len(f.Forms) == 0 {
		payload, _ := json.Marshal(parts)
		return map[string]string{"": signer.signature(string(payload))}
	}
	tokens := make(map[string]string, len(f.Forms))
	for name := range f.Forms {
		payload, _ := json.Marshal(append(parts, "form", name))
		tokens[name] = signer.signature(string(payload))
	}
	return tokens
}

func (f FormProtection) matchForm(r *http.Request, tokens map[string]string) (string, bool) {
	sent := r.PostForm["_formToken"]
	if len(sent) != 1 {
		return "", false
	}
	for name, token := range tokens {
		if !hmac.Equal([]byte(sent[0]), []byte(token)) {
			continue
		}
		fields := f.Forms[name]
		if len(f.Forms) == 0 {
			fields = FormFields{Required: f.Required, Optional: f.Optional, Locked: f.Locked, Unlocked: f.Unlocked}
		}
		return name, fields.matches(r)
	}
	return "", false
}

func (f FormProtection) reject(w http.ResponseWriter, r *http.Request) {
	if f.OnFailure != nil {
		f.OnFailure.ServeHTTP(w, r)
		return
	}
	http.Error(w, "Formulário alterado", http.StatusBadRequest)
}

func (f FormFields) matches(r *http.Request) bool {
	values := r.PostForm
	files := r.MultipartForm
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

func (f FormFields) accepts(name string) bool {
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
