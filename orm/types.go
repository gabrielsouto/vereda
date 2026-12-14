package orm

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Decimal guarda os dígitos de um decimal exato, incluindo zeros finais.
// Para uma coluna anulável, use *Decimal (nil representa NULL).
type Decimal string

var decimalText = regexp.MustCompile(`^-?[0-9]+(?:\.[0-9]+)?$`)

// ParseDecimal valida a precisão e a escala de DECIMAL(p,s) e preenche as
// casas ausentes. Dígitos em excesso produzem erro em vez de arredondamento.
func ParseDecimal(text string, precision, scale int) (Decimal, error) {
	if precision < 1 || precision > 38 || scale < 0 || scale > precision || !decimalText.MatchString(text) {
		return "", fmt.Errorf("orm: decimal ou precisão/escala inválida")
	}
	magnitude := strings.TrimPrefix(text, "-")
	integer, fraction, _ := strings.Cut(magnitude, ".")
	integer = strings.TrimLeft(integer, "0")
	if len(integer) > precision-scale || len(fraction) > scale {
		return "", fmt.Errorf("orm: decimal excede a precisão ou escala")
	}
	sign := ""
	if strings.HasPrefix(text, "-") && (integer != "" || strings.Trim(fraction, "0") != "") {
		sign = "-"
	}
	if integer == "" {
		integer = "0"
	}
	if scale > 0 {
		return Decimal(sign + integer + "." + fraction + strings.Repeat("0", scale-len(fraction))), nil
	}
	return Decimal(sign + integer), nil
}

func (d *Decimal) Scan(src any) error {
	var text string
	switch value := src.(type) {
	case []byte:
		text = string(value)
	case string:
		text = value
	case int64:
		text = strconv.FormatInt(value, 10)
	default:
		return fmt.Errorf("orm: tipo %T não representa um decimal exato", src)
	}
	// A leitura não conhece a escala da coluna. Preserve os dígitos do driver.
	if !decimalText.MatchString(text) {
		return fmt.Errorf("orm: representação decimal inválida")
	}
	*d = Decimal(text)
	return nil
}

func (d Decimal) Value() (driver.Value, error) {
	if !decimalText.MatchString(string(d)) {
		return nil, fmt.Errorf("orm: representação decimal inválida")
	}
	return string(d), nil
}

// Date guarda uma data civil no formato YYYY-MM-DD, sem horário ou fuso.
type Date string

func ParseDate(text string) (Date, error) {
	t, err := time.Parse(time.DateOnly, text)
	if err != nil || t.Year() < 1 || t.Format(time.DateOnly) != text {
		return "", fmt.Errorf("orm: data inválida, use YYYY-MM-DD")
	}
	return Date(text), nil
}

func (d *Date) Scan(src any) error {
	var text string
	switch value := src.(type) {
	case []byte:
		text = string(value)
	case string:
		text = value
	case time.Time:
		text = value.Format(time.DateOnly)
	default:
		return fmt.Errorf("orm: tipo %T não representa uma data", src)
	}
	date, err := ParseDate(text)
	if err != nil {
		return err
	}
	*d = date
	return nil
}

func (d Date) Value() (driver.Value, error) {
	date, err := ParseDate(string(d))
	if err != nil {
		return nil, err
	}
	return string(date), nil
}

// UUID guarda a representação textual canônica de um identificador UUID.
// Use *UUID para colunas SQL anuláveis. O driver recebe texto, evitando
// ambiguidades de endianness de representações binárias específicas do banco.
type UUID string

var uuidText = regexp.MustCompile("^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$")

func ParseUUID(text string) (UUID, error) {
	if !uuidText.MatchString(text) {
		return "", fmt.Errorf("orm: UUID inválido")
	}
	return UUID(strings.ToLower(text)), nil
}

func (u *UUID) Scan(src any) error {
	var text string
	switch v := src.(type) {
	case string:
		text = v
	case []byte:
		text = string(v)
	default:
		return fmt.Errorf("orm: tipo %T não representa UUID textual", src)
	}
	value, err := ParseUUID(text)
	if err != nil {
		return err
	}
	*u = value
	return nil
}

func (u UUID) Value() (driver.Value, error) {
	value, err := ParseUUID(string(u))
	if err != nil {
		return nil, err
	}
	return string(value), nil
}

// JSONValue preserva o documento JSON, sem converter números para float64.
// Uma slice nil representa NULL SQL; os bytes "null" representam JSON null.
type JSONValue json.RawMessage

func (j *JSONValue) Scan(src any) error {
	var data []byte
	switch v := src.(type) {
	case nil:
		*j = nil
		return nil
	case string:
		data = []byte(v)
	case []byte:
		data = v
	default:
		return fmt.Errorf("orm: tipo %T não representa JSON", src)
	}
	if !json.Valid(data) {
		return fmt.Errorf("orm: JSON inválido")
	}
	// Não retenha o buffer temporário do driver.
	*j = append(JSONValue(nil), data...)
	return nil
}

func (j JSONValue) Value() (driver.Value, error) {
	if j == nil {
		return nil, nil
	}
	if !json.Valid(j) {
		return nil, fmt.Errorf("orm: JSON inválido")
	}
	return string(j), nil
}

func (j JSONValue) MarshalJSON() ([]byte, error) {
	return json.RawMessage(j).MarshalJSON()
}

func (j *JSONValue) UnmarshalJSON(data []byte) error {
	return j.Scan(data)
}
