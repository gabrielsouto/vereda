package web

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/gabrielsouto/vereda/view"
)

func TestFormProtectionConfereCamposEAcao(t *testing.T) {
	key := []byte("chave de teste do formulário")
	pages, err := view.New(fstest.MapFS{
		"layout/default.html": {Data: []byte(`{{template "content" .}}`)},
		"edit.html":           {Data: []byte(`{{define "content"}}<form>{{csrfField}}{{formToken}}</form>{{end}}`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	protection := FormProtection{Key: key, Required: []string{"title"}, Optional: []string{"summary"}, Locked: map[string]string{"id": "8"}, Unlocked: []string{"editor.labels"}}
	h := (CSRF{Key: key}).Middleware(protection.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if err := pages.Render(w, r, "edit", nil); err != nil {
			t.Error(err)
		}
	})))
	get := httptest.NewRecorder()
	h.ServeHTTP(get, httptest.NewRequest(http.MethodGet, "/edit/8", nil))
	cookies := get.Result().Cookies()
	fields := regexp.MustCompile(`name="(_csrfToken|_formToken)" value="([^"]+)"`).FindAllStringSubmatch(get.Body.String(), -1)
	if len(cookies) != 1 || len(fields) != 2 {
		t.Fatalf("esperava o cookie e dois campos de proteção: %s", get.Body)
	}
	for _, tc := range []struct {
		name, path string
		input      url.Values
		want       int
	}{
		{"válido", "/edit/8", url.Values{"title": {"Novo título"}, "id": {"8"}}, 204},
		{"opcional", "/edit/8", url.Values{"title": {"Novo título"}, "id": {"8"}, "summary": {"Resumo"}}, 204},
		{"desbloqueado", "/edit/8", url.Values{"title": {"Novo título"}, "id": {"8"}, "editor[labels][]": {"parte"}}, 204},
		{"vizinho ao desbloqueado", "/edit/8", url.Values{"title": {"Novo título"}, "id": {"8"}, "editor[labels_extra]": {"parte"}}, 400},
		{"campo extra", "/edit/8", url.Values{"title": {"Novo título"}, "id": {"8"}, "owner": {"2"}}, 400},
		{"campo omitido", "/edit/8", url.Values{"id": {"8"}}, 400},
		{"valor travado", "/edit/8", url.Values{"title": {"Novo título"}, "id": {"9"}}, 400},
		{"ação alterada", "/edit/9", url.Values{"title": {"Novo título"}, "id": {"8"}}, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, field := range fields {
				tc.input.Set(field[1], field[2])
			}
			req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.input.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.AddCookie(cookies[0])
			recorder := httptest.NewRecorder()
			h.ServeHTTP(recorder, req)
			if recorder.Code != tc.want {
				t.Fatalf("HTTP %d, esperava %d", recorder.Code, tc.want)
			}
		})
	}
	for _, tc := range []struct {
		name, upload string
		want         int
	}{
		{"arquivo desbloqueado", "editor[labels][]", http.StatusNoContent},
		{"arquivo desconhecido", "editor[owner]", http.StatusBadRequest},
		{"arquivo com nome do campo travado", "id", http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var body bytes.Buffer
			form := multipart.NewWriter(&body)
			for name, value := range map[string]string{"id": "8", "title": "Novo título", "_formToken": fields[1][2]} {
				if err := form.WriteField(name, value); err != nil {
					t.Fatal(err)
				}
			}
			part, err := form.CreateFormFile(tc.upload, "exemplo.txt")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := part.Write([]byte("Dado fictício")); err != nil {
				t.Fatal(err)
			}
			if err := form.Close(); err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodPost, "/edit/8", &body)
			req.Header.Set("Content-Type", form.FormDataContentType())
			req.Header.Set("X-CSRF-Token", fields[0][2])
			req.AddCookie(cookies[0])
			response := httptest.NewRecorder()
			h.ServeHTTP(response, req)
			if response.Code != tc.want {
				t.Fatalf("HTTP %d, esperava %d", response.Code, tc.want)
			}
		})
	}
}
