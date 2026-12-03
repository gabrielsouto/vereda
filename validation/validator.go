package validation

import (
	"errors"
	"fmt"
	"strconv"
)

// InputRule valida dados tipados da requisição e acrescenta seus erros.
type InputRule[T any] func(Errors, T, Operation)

// Validator aplica suas regras em ordem e reúne os erros dos campos.
type Validator[T any] []InputRule[T]

func (v Validator[T]) Validate(input T, op Operation) error {
	errs := Errors{}
	v.apply(errs, input, op)
	return errs.Err()
}

func (v Validator[T]) apply(errs Errors, input T, op Operation) {
	for _, rule := range v {
		rule(errs, input, op)
	}
}

// Validators reúne conjuntos de regras nomeados, como os validators de uma Table.
type Validators[T any] map[string]Validator[T]

// ErrUnknownValidator indica que o conjunto solicitado não foi registrado.
var ErrUnknownValidator = errors.New("conjunto de validação desconhecido")

func (v Validators[T]) Validate(name string, input T, op Operation) error {
	selected, ok := v[name]
	if !ok {
		return fmt.Errorf("%w: %q", ErrUnknownValidator, name)
	}
	return selected.Validate(input, op)
}

// ForField usa as mesmas regras da validação de campo em um conjunto reutilizável.
func ForField[T, V any](name string, field func(T) Field[V], rules FieldRules[V]) InputRule[T] {
	return func(errs Errors, input T, op Operation) {
		rules.Validate(errs, name, field(input), op)
	}
}

// When aplica a regra apenas quando a condição sobre o conjunto dos dados passa.
func When[T any](condition func(T, Operation) bool, rule InputRule[T]) InputRule[T] {
	return func(errs Errors, input T, op Operation) {
		if condition(input, op) {
			rule(errs, input, op)
		}
	}
}

// Nested valida um objeto e acrescenta seus erros com o prefixo do campo.
func Nested[T, V any](name string, field func(T) Field[V], shape FieldRules[V], child Validator[V]) InputRule[T] {
	return func(errs Errors, input T, op Operation) {
		validateChild(errs, name, field(input), op, shape, child)
	}
}

// NestedMany inclui o índice de cada elemento no caminho de seus erros.
func NestedMany[T, V any](name string, field func(T) Field[[]Field[V]], shape FieldRules[[]Field[V]], itemRules FieldRules[V], child Validator[V]) InputRule[T] {
	return func(errs Errors, input T, op Operation) {
		items := field(input)
		if !shape.Validate(errs, name, items, op) || items.Null {
			return
		}
		for index, item := range items.Value {
			path := name + "." + strconv.Itoa(index)
			validateChild(errs, path, item, op, itemRules, child)
		}
	}
}

func validateChild[V any](errs Errors, path string, field Field[V], op Operation, shape FieldRules[V], child Validator[V]) {
	if !shape.Validate(errs, path, field, op) || field.Null {
		return
	}
	childErrors := Errors{}
	child.apply(childErrors, field.Value, op)
	for name, rules := range childErrors {
		for rule, message := range rules {
			errs.Add(path+"."+name, rule, message)
		}
	}
}
