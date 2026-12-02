package entity

import (
	"strings"

	"example.org/vereda/validation"
)

type User struct {
	ID    int64  `json:"id"`
	Email string `json:"email"`
}

type Tag struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
}

type Article struct {
	ID     int64  `json:"id"`
	Title  string `json:"title"`
	Slug   string `json:"-"` // usado nos links HTML e fora do JSON, como $_hidden no Cake
	UserID int64  `json:"user_id"`
	User   *User  `json:"user,omitempty"`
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
// Faz o papel de $_accessible na Entity do Cake: id e slug ficam de fora.
type ArticleInput struct {
	Title     validation.Field[string] `json:"title"`
	UserID    validation.Field[int64]  `json:"user_id"`
	TagString validation.Field[string] `json:"tag_string"`
}
