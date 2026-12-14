package testsuite

import (
	"context"
	"github.com/gabrielsouto/vereda/httpclient"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// Browser envia requisições ao handler em um servidor de teste e mantém
// cookies próprios. Redirecionamentos são devolvidos para asserção.
type Browser struct {
	client *http.Client
	origin string
}

func NewBrowser(t testing.TB, handler http.Handler) *Browser {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := server.Client()
	client.Jar = jar
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Browser{client: client, origin: server.URL}
}

type Response struct {
	Status int
	Header http.Header
	Body   []byte
}

// Do aceita um caminho local com query opcional. O contexto controla o prazo
// da requisição e da leitura do corpo.
func (b *Browser) Do(ctx context.Context, method, path string, headers http.Header, body io.Reader) (Response, error) {
	target, err := b.target(path)
	if err != nil {
		return Response{}, err
	}
	req, err := http.NewRequestWithContext(ctx, method, target.String(), body)
	if err != nil {
		return Response{}, err
	}
	if headers != nil {
		req.Header = headers.Clone()
	}
	res, err := b.client.Do(req)
	if err != nil {
		return Response{}, err
	}
	defer res.Body.Close()
	payload, err := io.ReadAll(res.Body)
	if err != nil {
		return Response{}, err
	}
	return Response{Status: res.StatusCode, Header: res.Header, Body: payload}, nil
}

// Cookie devolve um cookie que o navegador enviaria ao caminho informado.
func (b *Browser) Cookie(path, name string) (string, bool) {
	target, err := b.target(path)
	if err != nil {
		return "", false
	}
	for _, cookie := range b.client.Jar.Cookies(target) {
		if cookie.Name == name {
			return cookie.Value, true
		}
	}
	return "", false
}

func (b *Browser) target(path string) (*url.URL, error) {
	if !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") {
		return nil, fmt.Errorf("testsuite: esperava caminho local, recebeu %q", path)
	}
	return url.Parse(b.origin + path)
}

func (r Response) AssertStatus(t testing.TB, want int) {
	t.Helper()
	if r.Status != want {
		t.Fatalf("HTTP %d, esperava %d; corpo %q", r.Status, want, r.Body)
	}
}

func (r Response) AssertContentType(t testing.TB, want string) {
	t.Helper()
	raw := r.Header.Get("Content-Type")
	if actual, _, err := mime.ParseMediaType(raw); err != nil || actual != want {
		t.Fatalf("Content-Type %q, esperava %q", raw, want)
	}
}

func (r Response) DecodeJSON(t testing.TB, target any) {
	t.Helper()
	r.AssertContentType(t, "application/json")
	if err := json.Unmarshal(r.Body, target); err != nil {
		t.Fatalf("JSON inválido %q: %v", r.Body, err)
	}
}

 // JSON and Form build requests against the same isolated test server and cookie jar.
func (b *Browser) JSON(ctx context.Context,method,path string,value any)(Response,error){
	target,err:=b.target(path)
	if err!=nil{return Response{},err}
	req,err:=httpclient.JSONRequest(ctx,method,target.String(),value)
	if err!=nil{return Response{},err}
	return b.Do(ctx,method,path,req.Header,req.Body)
}
func (b *Browser) Form(ctx context.Context,method,path string,values url.Values)(Response,error){
	target,err:=b.target(path)
	if err!=nil{return Response{},err}
	req,err:=httpclient.FormRequest(ctx,method,target.String(),values)
	if err!=nil{return Response{},err}
	return b.Do(ctx,method,path,req.Header,req.Body)
}
func (b *Browser) Multipart(ctx context.Context,method,path string,values url.Values,files []httpclient.FilePart,maxBytes int64)(Response,error){
	target,err:=b.target(path)
	if err!=nil{return Response{},err}
	req,err:=httpclient.MultipartRequest(ctx,method,target.String(),values,files,maxBytes)
	if err!=nil{return Response{},err}
	return b.Do(ctx,method,path,req.Header,req.Body)
}
func (r Response) AssertHeader(t testing.TB,name,want string){
	t.Helper()
	if got:=r.Header.Get(name);got!=want{t.Fatalf("header %s = %q, esperava %q",name,got,want)}
}
func (r Response) AssertRedirect(t testing.TB,status int,location string){
	t.Helper()
	r.AssertStatus(t,status)
	r.AssertHeader(t,"Location",location)
}
