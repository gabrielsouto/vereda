package table

import (
	"context"
	"database/sql"
	"errors"

	"github.com/gabrielsouto/vereda/auth"
	"github.com/gabrielsouto/vereda/examples/cms/model/entity"
	"github.com/gabrielsouto/vereda/orm"
)

// UsersTable lê os usuários para o login, como o Identifier Password do plugin
// Authentication: busca pelo e-mail e devolve o hash da senha para conferir.
type UsersTable struct {
	orm.Table[entity.User]
}

func NewUsers(db orm.Queryer, dialect orm.Dialect) UsersTable {
	return UsersTable{orm.Table[entity.User]{DB: db, Dialect: dialect, Projection: orm.Projection[entity.User]{
		Name:    "users",
		Columns: []string{"id", "email", "password"},
		Targets: func(u *entity.User) []any { return []any{&u.ID, &u.Email, &u.Password} },
	}}}
}

// Get busca pelo id da sessão. Um usuário sem senha não entra.
func (t UsersTable) Get(ctx context.Context, id int64) (entity.User, error) {
	return t.Find().OneBy(ctx, "id", id)
}

// FindByEmail devolve sql.ErrNoRows quando o e-mail não existe.
func (t UsersTable) FindByEmail(ctx context.Context, email string) (entity.User, error) {
	return t.Find().OneBy(ctx, "email", email)
}

// IdentifyPassword é o identificador compartilhado pelo formulário e por Basic.
func (t UsersTable) IdentifyPassword(ctx context.Context, email, password string) (entity.User, bool, error) {
	user, err := t.FindByEmail(ctx, email)
	if errors.Is(err, sql.ErrNoRows) {
		return entity.User{}, false, nil
	}
	if err != nil {
		return entity.User{}, false, err
	}
	if !auth.CheckPassword(user.Password, password) {
		return entity.User{}, false, nil
	}
	return user, true, nil
}
