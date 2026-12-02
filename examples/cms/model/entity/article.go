package entity

import (
	"strings"
	"time"

	"github.com/gabrielsouto/vereda/validation"
)

type User struct {
	ID    int64  `json:"id"`
	Email string `json:"email"`
	// Password é o hash bcrypt; nunca sai no JSON, como $_hidden = ['password'] no Cake.
	Password string `json:"-"`
}

type Article struct {
	ID     int64  `json:"id"`
	Title  string `json:"title"`
	Slug   string `json:"-"` // usado nos links HTML e fora do JSON, como $_hidden no Cake
	UserID int64  `json:"user_id"`
	User   *User  `json:"user,omitempty"`
	// As datas são preenchidas pela Table. Registros antigos podem ter NULL.
	Created  *time.Time `json:"-"`
	Modified *time.Time `json:"-"`
	// Tags fica fora do JSON quando não foi carregada (nil) e sai como [] quando
	// foi carregada sem itens, como o contain() do Cake.
	Tags []Tag `json:"tags,omitzero"`
	// TagString é o campo virtual tag_string do tutorial; nil quando não veio na requisição.
	TagString *string `json:"-"`
}

// TagList junta os títulos das tags com ", ", como o _getTagString() do tutorial.
func (a Article) TagList() string {
	titles := make([]string, len(a.Tags))
	for i, t := range a.Tags {
		titles[i] = t.Title
	}
	return strings.Join(titles, ", ")
}

// ArticleInput declara os campos que o corpo de POST /articles pode preencher.
// Faz o papel de $_accessible na Entity do Cake: id, slug e user_id ficam de
// fora. O autor vem do usuário logado, e um user_id no corpo é ignorado.
type ArticleInput struct {
	Title     validation.Field[string] `json:"title"`
	TagString validation.Field[string] `json:"tag_string"`
}
