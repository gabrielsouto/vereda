package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSessionTipada(t *testing.T) {
	type Preferences struct{ Theme string }
	session := Session[Preferences]{Name: "preferencias", Key: []byte("chave de teste"), Secure: true}
	res := httptest.NewRecorder()
	want := Preferences{Theme: "escuro | tema"}
	if err := session.Write(res, want); err != nil {
		t.Fatal(err)
	}
	cookie := res.Result().Cookies()[0]
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("atributos do cookie: %v", cookie)
	}
	req := httptest.NewRequest("GET", "https://example.org", nil)
	req.AddCookie(cookie)
	if got, ok := session.Read(req); !ok || got != want {
		t.Fatalf("sessão: %+v, %v", got, ok)
	}
	renamed := session
	renamed.Name = "outras_preferencias"
	cookie.Name = renamed.Name
	req = httptest.NewRequest("GET", "https://example.org", nil)
	req.AddCookie(cookie)
	if _, ok := renamed.Read(req); ok {
		t.Fatal("cookie de outra sessão foi aceito")
	}
}
