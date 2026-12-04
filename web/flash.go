package web

import (
	"encoding/base64"
	"encoding/json"
	"net/http"

	"github.com/gabrielsouto/vereda/view"
)

// O Cake guarda o Flash na sessão. A biblioteca padrão do Go não tem sessão,
// então a mensagem viaja num cookie que vive até a próxima página HTML.
// O cookie carrega só textos escritos pela aplicação, que o template escapa
// ao exibir; quem o altera muda apenas a mensagem que ele mesmo vê.
const flashCookie = "flash"

// SetFlash guarda mensagens para a próxima resposta HTML renderizada pelo Vereda.
func SetFlash(w http.ResponseWriter, flashes ...view.Flash) {
	value, _ := json.Marshal(flashes)
	http.SetCookie(w, &http.Cookie{
		Name: flashCookie, Value: base64.RawURLEncoding.EncodeToString(value),
		Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode,
	})
}

// takeFlash lê as mensagens da requisição e apaga o cookie na resposta,
// como o FlashHelper consome as mensagens da sessão ao renderizar.
func takeFlash(w http.ResponseWriter, r *http.Request) []view.Flash {
	c, err := r.Cookie(flashCookie)
	if err != nil {
		return nil
	}
	http.SetCookie(w, &http.Cookie{Name: flashCookie, Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	raw, err := base64.RawURLEncoding.DecodeString(c.Value)
	if err != nil {
		return nil
	}
	var flashes []view.Flash
	if json.Unmarshal(raw, &flashes) != nil {
		return nil
	}
	valid := flashes[:0]
	for _, f := range flashes {
		if _, ok := view.FlashKind(f.Kind); ok {
			valid = append(valid, f)
		}
	}
	return valid
}
