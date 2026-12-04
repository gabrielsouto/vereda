package logging

import (
	"fmt"
	"log/slog"
	"strings"
)

// Níveis PSR-3 que não têm constantes próprias em slog.
const (
	LevelNotice    slog.Level = 2
	LevelCritical  slog.Level = 12
	LevelAlert     slog.Level = 16
	LevelEmergency slog.Level = 20
)

// ParseLevel lê os nomes de nível usados nas configurações de log do CakePHP.
func ParseLevel(name string) (slog.Level, error) {
	switch strings.ToLower(name) {
	case "notice":
		return LevelNotice, nil
	case "warning", "warn":
		return slog.LevelWarn, nil
	case "critical":
		return LevelCritical, nil
	case "alert":
		return LevelAlert, nil
	case "emergency":
		return LevelEmergency, nil
	case "debug", "info", "error":
		var level slog.Level
		err := level.UnmarshalText([]byte(name))
		return level, err
	default:
		return 0, fmt.Errorf("logging: nível desconhecido %q", name)
	}
}
