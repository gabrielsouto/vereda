package i18n

import (
	"time"

	"golang.org/x/text/currency"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
	"golang.org/x/text/number"
)

// Formatter exibe valores no idioma escolhido pela aplicação.
type Formatter struct {
	Locale     language.Tag
	DateLayout string
}

func (f Formatter) Integer(value int64) string {
	return message.NewPrinter(f.Locale).Sprintf("%v", number.Decimal(value))
}

func (f Formatter) Number(value float64, decimals int) string {
	return message.NewPrinter(f.Locale).Sprintf("%v", number.Decimal(value, number.Scale(decimals)))
}

// Currency formata um valor para exibição com o símbolo e a escala da moeda.
func (f Formatter) Currency(value float64, unit currency.Unit) string {
	return message.NewPrinter(f.Locale).Sprintf("%v", currency.Symbol(unit.Amount(value)))
}

// DateTime exibe o instante no fuso indicado e no layout Go da aplicação.
func (f Formatter) DateTime(value time.Time, location *time.Location) string {
	return value.In(location).Format(f.DateLayout)
}
