package web

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gabrielsouto/vereda/view"
)

// ErrForbidden corresponde à ForbiddenException do plugin Authorization: o
// usuário está logado, mas não pode fazer isto. Vira 403.
var ErrForbidden = errors.New("acesso negado")

// Auth faz o papel dos middlewares de Authentication do Cake: lê a sessão,
// carrega a identidade e protege as rotas que exigem login.
//
// A sessão é um cookie assinado com HMAC-SHA256 que guarda só o id do usuário
// e a hora do login. Sem a chave, ninguém forja nem altera o cookie.
type Auth[I any] struct {
	Key      []byte                                         // chave da assinatura, guardada fora do código
	Load     func(ctx context.Context, id int64) (I, error) // busca a identidade, como o Identifier do Cake
	Label    func(I) string                                 // texto do layout: o e-mail do usuário logado
	LoginURL string                                         // para onde vai quem não está logado
	MaxAge   time.Duration                                  // validade da sessão; 0 vale 8 horas
}

const sessionCookie = "vereda_session"

type identityKey struct{}

// Identity devolve a identidade da requisição, como $this->request->getAttribute('identity').
func Identity[I any](ctx context.Context) (I, bool) {
	i, ok := ctx.Value(identityKey{}).(I)
	return i, ok
}

// Middleware carrega a identidade da sessão em todas as requisições,
// como o AuthenticationMiddleware.
func (a Auth[I]) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if id, ok := a.read(r); ok {
			identity, err := a.Load(r.Context(), id)
			switch {
			case err == nil:
				ctx := context.WithValue(r.Context(), identityKey{}, identity)
				r = r.WithContext(view.WithIdentity(ctx, a.Label(identity)))
			case !errors.Is(err, sql.ErrNoRows):
				// Banco fora do ar não é o mesmo que sessão vencida: responde 500.
				log.Print(err)
				http.Error(w, "Erro interno", http.StatusInternalServerError)
				return
			}
			// Usuário apagado: segue sem identidade, como uma sessão vencida.
		}
		next.ServeHTTP(w, r)
	})
}

// Require exige login, como uma action fora de allowUnauthenticated(): sem
// identidade, redireciona ao login. Como no Cake, só um GET leva ?redirect=
// para voltar depois; um POST perderia o corpo de qualquer forma.
func (a Auth[I]) Require(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := Identity[I](r.Context()); !ok {
			target := a.LoginURL
			if r.Method == http.MethodGet {
				target += "?redirect=" + url.QueryEscape(r.URL.RequestURI())
			}
			http.Redirect(w, r, target, http.StatusFound)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// SignIn grava a sessão do usuário, como $this->Authentication->setIdentity().
func (a Auth[I]) SignIn(w http.ResponseWriter, id int64) {
	payload := strconv.FormatInt(id, 10) + "|" + strconv.FormatInt(time.Now().Unix(), 10)
	value := base64.RawURLEncoding.EncodeToString([]byte(payload)) + "." + a.sign(payload)
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: value, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode})
}

// SignOut apaga a sessão, como $this->Authentication->logout().
func (a Auth[I]) SignOut(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode})
}

func (a Auth[I]) sign(payload string) string {
	m := hmac.New(sha256.New, a.Key)
	m.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func (a Auth[I]) read(r *http.Request) (int64, bool) {
	c, err := r.Cookie(sessionCookie)
	if err != nil || len(a.Key) == 0 {
		return 0, false
	}
	encoded, signature, found := strings.Cut(c.Value, ".")
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if !found || err != nil || !hmac.Equal([]byte(signature), []byte(a.sign(string(raw)))) {
		return 0, false
	}
	idText, issuedText, _ := strings.Cut(string(raw), "|")
	id, err1 := strconv.ParseInt(idText, 10, 64)
	issued, err2 := strconv.ParseInt(issuedText, 10, 64)
	maxAge := a.MaxAge
	if maxAge == 0 {
		maxAge = 8 * time.Hour
	}
	if err1 != nil || err2 != nil || time.Since(time.Unix(issued, 0)) > maxAge {
		return 0, false
	}
	return id, true
}

// SafeRedirect aceita só caminhos locais em ?redirect=, como o getLoginRedirect()
// do Cake: "//outro-site" e "https://..." voltam para fallback.
func SafeRedirect(target, fallback string) string {
	if !strings.HasPrefix(target, "/") || strings.HasPrefix(target, "//") || strings.HasPrefix(target, `/\`) {
		return fallback
	}
	return target
}
