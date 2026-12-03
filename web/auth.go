package web

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"net/url"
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
// Com Store, o cookie guarda o identificador da sessão. Sem Store,
// a sessão usa o cookie assinado com o ID do usuário e o instante de login.
type Auth[I any] struct {
	Key      []byte                                         // chave da assinatura, guardada fora do código
	Load     func(ctx context.Context, id int64) (I, error) // busca a identidade, como o Identifier do Cake
	Label    func(I) string                                 // texto do layout: o e-mail do usuário logado
	LoginURL string                                         // para onde vai quem não está logado
	MaxAge   time.Duration                                  // validade da sessão; 0 vale 8 horas
	Secure   bool                                           // exige HTTPS para enviar o cookie
	Store    SessionStore[int64]                            // ativa sessões revogáveis no servidor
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
		id, ok, err := a.readSession(r)
		if err != nil {
			reportHTTPError(w, http.StatusInternalServerError, err)
			http.Error(w, "Erro interno", http.StatusInternalServerError)
			return
		}
		if ok {
			identity, err := a.Load(r.Context(), id)
			switch {
			case err == nil:
				ctx := context.WithValue(r.Context(), identityKey{}, identity)
				if a.Label != nil {
					ctx = view.WithIdentity(ctx, a.Label(identity))
				}
				r = r.WithContext(ctx)
			case !errors.Is(err, sql.ErrNoRows):
				// Banco fora do ar não é o mesmo que sessão vencida: responde 500.
				reportHTTPError(w, http.StatusInternalServerError, err)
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

// SignIn grava a sessão assinada do usuário. Para Store, use SignInRequest.
func (a Auth[I]) SignIn(w http.ResponseWriter, id int64) {
	if err := a.session().Write(w, id); err != nil {
		log.Print(err)
	}
}

// SignOut apaga o cookie da sessão assinada. Para Store, use SignOutRequest.
func (a Auth[I]) SignOut(w http.ResponseWriter) {
	a.session().Clear(w)
}

// SignInRequest grava a sessão e substitui a sessão anterior no servidor.
func (a Auth[I]) SignInRequest(w http.ResponseWriter, r *http.Request, id int64) error {
	if a.Store != nil {
		return a.serverSession().Write(w, r, id)
	}
	return a.session().Write(w, id)
}

// SignOutRequest revoga a sessão no servidor e expira o cookie.
func (a Auth[I]) SignOutRequest(w http.ResponseWriter, r *http.Request) error {
	if a.Store != nil {
		return a.serverSession().Clear(w, r)
	}
	a.session().Clear(w)
	return nil
}

func (a Auth[I]) readSession(r *http.Request) (int64, bool, error) {
	if a.Store != nil {
		return a.serverSession().Read(r)
	}
	id, ok := a.session().read(r, true)
	return id, ok, nil
}

func (a Auth[I]) serverSession() ServerSession[int64] {
	return ServerSession[int64]{Name: sessionCookie, Store: a.Store, MaxAge: a.MaxAge, Secure: a.Secure}
}

func (a Auth[I]) session() Session[int64] {
	return Session[int64]{Name: sessionCookie, Key: a.Key, MaxAge: a.MaxAge, Secure: a.Secure}
}

// SafeRedirect aceita só caminhos locais em ?redirect=, como o getLoginRedirect()
// do Cake: "//outro-site" e "https://..." voltam para fallback.
func SafeRedirect(target, fallback string) string {
	if !strings.HasPrefix(target, "/") || strings.HasPrefix(target, "//") || strings.HasPrefix(target, `/\`) {
		return fallback
	}
	return target
}
