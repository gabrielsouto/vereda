package entity

type Editora struct {
	ID   int64  `json:"id"`
	Nome string `json:"nome"`
}

type Autor struct {
	ID   int64  `json:"id"`
	Nome string `json:"nome"`
}

type Livro struct {
	ID        int64   `json:"id"`
	Titulo    string  `json:"titulo"`
	EditoraID int64   `json:"editora_id"`
	Editora   Editora `json:"editora"`
	Autores   []Autor `json:"autores"`
}
