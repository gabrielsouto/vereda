package validation

import "context"

// Operation distingue a validação da criação da validação de uma edição parcial.
type Operation uint8

const (
	Create Operation = iota
	Update
)

// ValueRule testa um valor recebido com o tipo correto.
type ValueRule[T any] struct {
	Name    string
	Message string
	Accept  func(T) bool
}

// FieldRules descreve as etapas de validação de um campo tipado.
// Uma mensagem vazia permite omitir o campo, ou aceitar nulo, na etapa correspondente.
type FieldRules[T any] struct {
	RequiredOnCreate string
	RequiredOnUpdate string
	NotEmpty         string
	Empty            func(T) bool
	TypeRule         string
	TypeMessage      string
	StopOnFailure    bool
	Rules            []ValueRule[T]
}

// Validate registra erros por campo e informa se o valor pode ser aplicado.
// Campos ausentes nunca são aplicados a uma entidade.
func (r FieldRules[T]) Validate(errs Errors, name string, field Field[T], op Operation) bool {
	if !field.Present {
		required := r.RequiredOnCreate
		if op == Update {
			required = r.RequiredOnUpdate
		}
		if required != "" {
			errs.Add(name, "_required", required)
		}
		return false
	}
	if field.Null || (r.Empty != nil && !field.Invalid && r.Empty(field.Value)) {
		if r.NotEmpty != "" {
			errs.Add(name, "_empty", r.NotEmpty)
			return false
		}
		return true
	}
	if field.Invalid {
		errs.Add(name, r.TypeRule, r.TypeMessage)
		return false
	}
	valid := true
	for _, rule := range r.Rules {
		if !rule.Accept(field.Value) {
			errs.Add(name, rule.Name, rule.Message)
			valid = false
			if r.StopOnFailure {
				break
			}
		}
	}
	return valid
}

// Check é uma regra de persistência. A função devolve um erro operacional
// quando não consegue consultar o banco, ou false quando a regra reprova.
type Check struct {
	Field, Name, Message string
	Accept               func(context.Context) (bool, error)
}

// Apply acrescenta uma falha de regra ao conjunto existente de erros por campo.
func (c Check) Apply(ctx context.Context, errs Errors) error {
	ok, err := c.Accept(ctx)
	if err != nil {
		return err
	}
	if !ok {
		errs.Add(c.Field, c.Name, c.Message)
	}
	return nil
}

// CheckAll reúne falhas de regras por campo e propaga falhas operacionais.
func CheckAll(ctx context.Context, checks ...Check) error {
	errs := Errors{}
	for _, check := range checks {
		if err := check.Apply(ctx, errs); err != nil {
			return err
		}
	}
	return errs.Err()
}
