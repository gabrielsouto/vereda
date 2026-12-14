package schema

import (
	"fmt"

	"github.com/gabrielsouto/vereda/migrate"
)

func defaultTemporalDigits(d migrate.Dialect,kind Type) int {
	if d==migrate.PostgreSQL{return 6}
	if d==migrate.SQLServer && kind==DateTimeTZ{return 7}
	return 0
}

func temporalDigits(d migrate.Dialect,c Column) int {
	switch c.TimePrecision {
	case DefaultTemporalPrecision:return defaultTemporalDigits(d,c.Type)
	case WholeSeconds:return 0
	default:return int(c.TimePrecision)
	}
}

// Catalogs report effective precision, not whether the DDL used an explicit
// default. Canonical snapshots omit a precision equal to the dialect default.
func catalogTemporalPrecision(d migrate.Dialect,kind Type,digits int) TemporalPrecision {
	if digits==defaultTemporalDigits(d,kind){return DefaultTemporalPrecision}
	if digits==0{return WholeSeconds}
	return TemporalPrecision(digits)
}

func timestampType(d migrate.Dialect,c Column) string {
	digits:=temporalDigits(d,c)
	if digits==defaultTemporalDigits(d,c.Type){return "TIMESTAMP"}
	return fmt.Sprintf("TIMESTAMP(%d)",digits)
}

func validateTemporalPrecision(d migrate.Dialect,c Column) error {
	if c.TimePrecision==DefaultTemporalPrecision{return nil}
	if d==migrate.SQLite{return fmt.Errorf("schema: SQLite não impõe precisão temporal na coluna %s",c.Name)}
	maxDigits:=6
	if d==migrate.SQLServer{maxDigits=7}
	if digits:=temporalDigits(d,c);digits<0||digits>maxDigits{
		return fmt.Errorf("schema: %s: precisão temporal deve ser 0..%d em %s",c.Name,maxDigits,d)
	}
	return nil
}
