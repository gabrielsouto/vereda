package entity

import "example.org/vereda/validation"

type User struct {
	ID    int64  `json:"id"`
	Email string `json:"email"`
}

type Article struct {
	ID     int64  `json:"id"`
	Title  string `json:"title"`
	Slug   string `json:"-"` // usado nos links HTML e fora do JSON, como $_hidden no Cake
	UserID int64  `json:"user_id"`
	User   *User  `json:"user,omitempty"`
}

// ArticleInput declara os campos que o corpo de POST /articles pode preencher.
// Faz o papel de $_accessible na Entity do Cake: id e slug ficam de fora.
type ArticleInput struct {
	Title  validation.Field[string] `json:"title"`
	UserID validation.Field[int64]  `json:"user_id"`
}
