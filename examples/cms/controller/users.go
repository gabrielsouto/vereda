package controller

import (
	"net/http"
	"net/url"

	"github.com/gabrielsouto/vereda/auth"
	"github.com/gabrielsouto/vereda/examples/cms/model/entity"
	"github.com/gabrielsouto/vereda/examples/cms/model/table"
	"github.com/gabrielsouto/vereda/view"
	"github.com/gabrielsouto/vereda/web"
)

// UsersController tem o login e o logout do capítulo de autenticação do tutorial.
// As actions recebem a resposta HTTP porque gravam ou apagam a sessão.
type UsersController struct {
	Users table.UsersTable
	Auth  web.Auth[entity.User]
	Views *view.View
}

// LoginForm é o que o template recebe: o action do formulário repete o
// ?redirect=, como o $this->Form->create() do Cake mantém a URL atual.
type LoginForm struct {
	Action string
}

// Login segue o UsersController::login() do tutorial: com e-mail e senha
// válidos, grava a sessão e volta para ?redirect= ou para a lista de artigos;
// sem eles, mostra o formulário de novo com o Flash de erro.
func (c UsersController) Login(w http.ResponseWriter, r *http.Request) {
	next := web.SafeRedirect(r.URL.Query().Get("redirect"), "/articles")
	if _, ok := web.Identity[entity.User](r.Context()); ok && r.Method == http.MethodGet {
		http.Redirect(w, r, next, http.StatusFound)
		return
	}
	values := url.Values{}
	var flashes []view.Flash
	if r.Method == http.MethodPost {
		if err := r.ParseForm(); err != nil {
			http.Error(w, "Formulário inválido", http.StatusBadRequest)
			return
		}
		email := r.PostForm.Get("email")
		user, err := c.Users.FindByEmail(r.Context(), email)
		if err == nil && auth.CheckPassword(user.Password, r.PostForm.Get("password")) {
			if err := c.Auth.SignInRequest(w, r, user.ID); err != nil {
				web.ReplyJSON(w, http.StatusOK, nil, err)
				return
			}
			http.Redirect(w, r, next, http.StatusFound)
			return
		}
		values.Set("email", email)
		flashes = append(flashes, view.Flash{Kind: "error", Message: "E-mail ou senha inválidos."})
	}
	form := view.FormData{Values: values, Data: LoginForm{Action: r.URL.RequestURI()}}
	web.HTML(w, r, c.Views, "Users/login", form, flashes...)
}

// Logout segue o UsersController::logout() do tutorial.
func (c UsersController) Logout(w http.ResponseWriter, r *http.Request) {
	if err := c.Auth.SignOutRequest(w, r); err != nil {
		web.ReplyJSON(w, http.StatusOK, nil, err)
		return
	}
	http.Redirect(w, r, "/users/login", http.StatusFound)
}
