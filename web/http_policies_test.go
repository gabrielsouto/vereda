package web

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestUploadRemoveTemporariosDepoisDeLerOuRejeitar(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMP", dir)
	t.Setenv("TEMP", dir)
	t.Setenv("TMPDIR", dir)
	limits := UploadLimits{BodyBytes: 4096, FileBytes: 256, MemoryBytes: 16, MaxFiles: 1}
	var called int
	handler := limits.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called++
		file, _, err := r.FormFile("attachment")
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		content, err := io.ReadAll(file)
		if err != nil || len(content) != 128 {
			t.Fatalf("upload lido = %d, %v", len(content), err)
		}
		files, err := os.ReadDir(dir)
		if err != nil || len(files) == 0 {
			t.Fatalf("esperava um temporário durante o handler: %v, %v", files, err)
		}
		w.WriteHeader(204)
	}))
	for _, tc := range []struct {
		files    int
		size     int
		epilogue string
		status   int
	}{
		{1, 128, "", 204},
		{1, 300, "", 413},
		{2, 128, "", 413},
		{1, 128, strings.Repeat("x", 5000), 413},
	} {
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		for range tc.files {
			dst, err := writer.CreateFormFile("attachment", "pauta.txt")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := io.WriteString(dst, strings.Repeat("x", tc.size)); err != nil {
				t.Fatal(err)
			}
		}
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		body.WriteString(tc.epilogue)
		r := httptest.NewRequest(http.MethodPost, "/upload", &body)
		r.ContentLength = -1
		r.Header.Set("Content-Type", writer.FormDataContentType())
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		files, err := os.ReadDir(dir)
		if w.Code != tc.status || err != nil || len(files) != 0 {
			t.Fatalf("upload: HTTP %d, esperava %d; temporários após resposta = %v, %v", w.Code, tc.status, files, err)
		}
	}
	if called != 1 {
		t.Fatalf("handler executou %d vezes", called)
	}
}

func TestSessaoNoServidorRevogaRotacionaEExpira(t *testing.T) {
	store := &MemorySessionStore[int64]{}
	session := ServerSession[int64]{Name: "test-session", Store: store}
	first := httptest.NewRecorder()
	if err := session.Write(first, httptest.NewRequest(http.MethodPost, "/login", nil), 7); err != nil {
		t.Fatal(err)
	}
	old := first.Result().Cookies()[0]
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.AddCookie(old)
	if value, found, err := session.Read(r); err != nil || !found || value != 7 {
		t.Fatalf("sessão corrente = %d, %t, %v", value, found, err)
	}
	second := httptest.NewRecorder()
	if err := session.Write(second, r, 9); err != nil {
		t.Fatal(err)
	}
	if _, found, err := session.Read(r); err != nil || found {
		t.Fatalf("sessão antiga após rotação = %t, %v", found, err)
	}
	active := second.Result().Cookies()[0]
	r = httptest.NewRequest(http.MethodGet, "/", nil)
	r.AddCookie(active)
	if err := session.Clear(httptest.NewRecorder(), r); err != nil {
		t.Fatal(err)
	}
	if _, found, err := session.Read(r); err != nil || found {
		t.Fatalf("sessão reapresentada após logout = %t, %v", found, err)
	}
	if err := store.Put(t.Context(), active.Value, 9, time.Now().Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, found, err := session.Read(r); err != nil || found {
		t.Fatalf("sessão vencida = %t, %v", found, err)
	}
}

func TestRateLimiterReiniciaJanelaESeparaChaves(t *testing.T) {
	limiter := NewRateLimiter(1, 10*time.Second, nil)
	current := time.Unix(10000, 0)
	limiter.now = func() time.Time { return current }
	handler := limiter.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) }))
	for _, tc := range []struct {
		addr    string
		advance time.Duration
		status  int
		retry   string
	}{
		{"192.0.2.1:1111", 0, 204, ""},
		{"192.0.2.1:2222", 100 * time.Millisecond, 429, "10"},
		{"192.0.2.2:1111", 0, 204, ""},
		{"192.0.2.1:3333", 10 * time.Second, 204, ""},
	} {
		current = current.Add(tc.advance)
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.RemoteAddr = tc.addr
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != tc.status || w.Header().Get("Retry-After") != tc.retry {
			t.Fatalf("%s HTTP %d, %v, esperava %d com Retry-After %q", tc.addr, w.Code, w.Header(), tc.status, tc.retry)
		}
	}
}
