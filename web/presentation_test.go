package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAssetURLUsaBaseERestringeArquivoLocal(t *testing.T) {
	router := NewRouterAt(http.NewServeMux(), "/caf%C3%A9")
	got, err := router.AssetURL("assets/capa & café.css")
	if err != nil || got != "/caf%C3%A9/assets/capa%20&%20caf%C3%A9.css" {
		t.Fatalf("URL do CSS = %q, %v", got, err)
	}
	for _, file := range []string{"", ".", "/style.css", "../style.css", "assets/../style.css", "assets\\style.css"} {
		if got, err := router.AssetURL(file); err == nil {
			t.Errorf("arquivo %q aceito como %q", file, got)
		}
	}
}

func TestXMLNaoEntregaDocumentoVazioOuErroInterno(t *testing.T) {
	for _, value := range []any{nil, map[string]string{"private": "secret"}, (*struct{ Title string })(nil)} {
		w := httptest.NewRecorder()
		Presentation{Format: XMLFormat}.Reply(w, httptest.NewRequest(http.MethodGet, "/", nil), value, nil)
		if w.Code != http.StatusInternalServerError || w.Header().Get("Cache-Control") != "private, no-store" ||
			w.Body.String() != "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<error><message>Erro interno</message></error>" {
			t.Fatalf("resposta XML para %T: HTTP %d, %s", value, w.Code, w.Body)
		}
	}
}
