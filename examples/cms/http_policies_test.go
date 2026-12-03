package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gabrielsouto/vereda/orm"
)

func TestPoliticasHTTPDoCMS(t *testing.T) {
	db, err := demoDB(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	handler := routes(db, orm.SQLite)
	cookies := loginCookies(t, handler)
	signedIn := authed(handler, cookies)
	get := func(handler http.Handler, target string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, target, nil))
		return w
	}
	page := get(signedIn, "/articles/add")
	token := ""
	for _, match := range hiddenToken.FindAllStringSubmatch(page.Body.String(), -1) {
		if match[1] == "_csrfToken" {
			token = match[2]
			break
		}
	}
	if token == "" {
		t.Fatalf("não encontrou token: HTTP %d", page.Code)
	}
	content := strings.Repeat("pauta fictícia\n", 1024)
	var payload bytes.Buffer
	writer := multipart.NewWriter(&payload)
	file, err := writer.CreateFormFile("attachment", "pauta.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(file, content); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodPost, "/service/intake/upload", &payload)
	r.Header.Set("Content-Type", writer.FormDataContentType())
	r.Header.Set("X-CSRF-Token", token)
	w := httptest.NewRecorder()
	signedIn.ServeHTTP(w, r)
	var receipt uploadedReceipt
	want := uploadedReceipt{Filename: "pauta.txt", Bytes: int64(len(content)), SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(content)))}
	if err := json.Unmarshal(w.Body.Bytes(), &receipt); w.Code != 200 || err != nil || receipt != want {
		t.Fatalf("upload: HTTP %d %s, %v", w.Code, w.Body, err)
	}

	if w := get(signedIn, "/users/logout"); w.Code != 302 {
		t.Fatalf("logout: HTTP %d", w.Code)
	}
	if w := get(signedIn, "/admin/articles"); w.Code != 302 || !strings.HasPrefix(w.Header().Get("Location"), "/users/login") {
		t.Fatalf("sessão revogada permitiu acesso: HTTP %d, %v", w.Code, w.Header())
	}

	path := "/service/intake/status"
	for _, tc := range []struct {
		method, origin string
		code           int
	}{
		{"OPTIONS", "https://redacao.example.org", 204},
		{"OPTIONS", "https://outra.example.org", 403},
		{"GET", "https://redacao.example.org", 200},
		{"GET", "https://redacao.example.org", 200},
		{"GET", "https://redacao.example.org", 429},
	} {
		r := httptest.NewRequest(tc.method, path, nil)
		r.Header.Set("Origin", tc.origin)
		if tc.method == "OPTIONS" {
			r.Header.Set("Access-Control-Request-Method", "GET")
			r.Header.Set("Access-Control-Request-Headers", "X-Request-ID")
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		cors := w.Header().Get("Access-Control-Allow-Origin") == tc.origin
		if w.Code != tc.code || cors != (tc.code != 403) {
			t.Fatalf("%s %s: HTTP %d %v", tc.method, tc.origin, w.Code, w.Header())
		}
	}
	if w := get(handler, "/service/catalog/status"); w.Code != 200 || w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("catálogo após esgotar intake: HTTP %d, %v", w.Code, w.Header())
	}
}
