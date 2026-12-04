package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
)

// Named mescla os campos dos perfis nomeados entre camadas. Um perfil com
// valor null é removido, e null no conjunto remove todos os perfis.
type Named[T any] map[string]T

func (profiles *Named[T]) UnmarshalJSON(data []byte) error {
	var input map[string]json.RawMessage
	if err := json.Unmarshal(data, &input); err != nil {
		return err
	}
	if input == nil {
		*profiles = nil
		return nil
	}
	result := maps.Clone(*profiles)
	if result == nil {
		result = make(Named[T], len(input))
	}
	for _, name := range slices.Sorted(maps.Keys(input)) {
		if bytes.Equal(input[name], []byte("null")) {
			delete(result, name)
			continue
		}
		profile := result[name]
		decoder := json.NewDecoder(bytes.NewReader(input[name]))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&profile); err != nil {
			return fmt.Errorf("perfil %q: %w", name, err)
		}
		result[name] = profile
	}
	*profiles = result
	return nil
}
