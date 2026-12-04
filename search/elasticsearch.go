// Package search integra modelos tipados com a API HTTP do Elasticsearch.
package search

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/gabrielsouto/vereda/httpclient"
)

type Client struct {
	base string
	http *httpclient.Client
}

// New monta um cliente. Autenticação e TLS podem ser configurados em transport.
func New(endpoint string, transport *httpclient.Client) (*Client, error) {
	u, err := url.Parse(endpoint)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		(u.Scheme != "http" && u.Scheme != "https") {
		return nil, errors.New("search: endpoint Elasticsearch inválido")
	}
	if transport == nil {
		transport = httpclient.New(httpclient.Options{Timeout: 5 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }})
	}
	return &Client{base: strings.TrimRight(u.String(), "/"), http: transport}, nil
}

type HTTPError struct{ Status int }

func (e HTTPError) Error() string {
	return fmt.Sprintf("search: Elasticsearch respondeu HTTP %d", e.Status)
}

func (c *Client) request(ctx context.Context, method, path string, body, result any) error {
	var input io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		input = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, input)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Response.Body.Close()
	if res.Response.StatusCode < 200 || res.Response.StatusCode >= 300 {
		return HTTPError{res.Response.StatusCode}
	}
	if result == nil {
		_, err := io.Copy(io.Discard, res.Response.Body)
		return err
	}
	return json.NewDecoder(io.LimitReader(res.Response.Body, 32<<20)).Decode(result)
}

var indexName = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{0,126}$`)
var documentID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// Index é um índice físico ou um alias, com documentos de tipo T.
type Index[T any] struct {
	client *Client
	name   string
}

func OpenIndex[T any](client *Client, name string) (Index[T], error) {
	if client == nil || !indexName.MatchString(name) {
		return Index[T]{}, fmt.Errorf("search: índice inválido %q", name)
	}
	return Index[T]{client, name}, nil
}

type Field struct {
	Type string `json:"type"`
}

// Mapping descreve os campos e se o Elasticsearch os cria dinamicamente.
type Mapping struct {
	Dynamic    string           `json:"dynamic,omitempty"`
	Properties map[string]Field `json:"properties"`
}

func (i Index[T]) Create(ctx context.Context, mapping Mapping) error {
	var response struct{ Acknowledged bool }
	if err := i.client.request(ctx, http.MethodPut, "/"+i.name, map[string]Mapping{"mappings": mapping}, &response); err != nil {
		return err
	}
	if !response.Acknowledged {
		return errors.New("search: criação do índice sem confirmação")
	}
	return nil
}

// Put cria ou substitui o documento e aguarda sua visibilidade na busca.
// A escrita por alias exige que o destino ainda seja um alias.
func (i Index[T]) Put(ctx context.Context, id string, document T) error {
	return i.put(ctx, id, document, "?refresh=wait_for&require_alias=true")
}

func (i Index[T]) put(ctx context.Context, id string, document T, options string) error {
	if !documentID.MatchString(id) {
		return fmt.Errorf("search: ID de documento inválido %q", id)
	}
	return i.client.request(ctx, http.MethodPut, "/"+i.name+"/_doc/"+id+options, document, nil)
}

// Delete remove um documento e aguarda a atualização da busca.
func (i Index[T]) Delete(ctx context.Context, id string) error {
	if !documentID.MatchString(id) {
		return fmt.Errorf("search: ID de documento inválido %q", id)
	}
	return i.client.request(ctx, http.MethodDelete, "/"+i.name+"/_doc/"+id+"?refresh=wait_for", nil, nil)
}

type Request struct {
	Query any
	Sort  []map[string]string
	From  int
	Size  int
}

type Result[T any] struct {
	Total     int64 `json:"total"`
	Documents []T   `json:"documents"`
}

// Search devolve um total exato e descarta resultados parciais do backend.
func (i Index[T]) Search(ctx context.Context, query Request) (Result[T], error) {
	result := Result[T]{Documents: []T{}}
	if query.From < 0 || query.Size < 1 || query.Size > 10000 || query.From > 10000-query.Size {
		return result, errors.New("search: janela de pesquisa inválida")
	}
	var response struct {
		TimedOut bool                 `json:"timed_out"`
		Shards   struct{ Failed int } `json:"_shards"`
		Hits     struct {
			Total struct {
				Value    int64
				Relation string
			}
			Hits []struct {
				Document T `json:"_source"`
			}
		}
	}
	body := map[string]any{"from": query.From, "size": query.Size, "track_total_hits": true}
	if query.Query != nil {
		body["query"] = query.Query
	}
	if len(query.Sort) > 0 {
		body["sort"] = query.Sort
	}
	if err := i.client.request(ctx, http.MethodPost, "/"+i.name+"/_search?allow_partial_search_results=false", body, &response); err != nil {
		return result, err
	}
	if response.TimedOut || response.Shards.Failed > 0 || response.Hits.Total.Relation != "eq" {
		return result, errors.New("search: resultado incompleto do Elasticsearch")
	}
	result.Total = response.Hits.Total.Value
	for _, hit := range response.Hits.Hits {
		result.Documents = append(result.Documents, hit.Document)
	}
	return result, nil
}

type Record[T any] struct {
	ID       string
	Document T
}

// Rebuild preenche um índice físico novo, atualiza a visibilidade e troca
// o alias em uma chamada atômica. O índice anterior permanece disponível.
func (i Index[T]) Rebuild(ctx context.Context, physical string, mapping Mapping, records []Record[T]) error {
	next, err := OpenIndex[T](i.client, physical)
	if err != nil {
		return err
	}
	if next.name == i.name {
		return errors.New("search: nome físico deve diferir do alias")
	}
	seen := make(map[string]struct{}, len(records))
	for _, record := range records {
		if !documentID.MatchString(record.ID) {
			return fmt.Errorf("search: ID de documento inválido %q", record.ID)
		}
		if _, exists := seen[record.ID]; exists {
			return fmt.Errorf("search: ID de documento duplicado %q", record.ID)
		}
		seen[record.ID] = struct{}{}
	}
	if err := next.Create(ctx, mapping); err != nil {
		return err
	}
	for _, record := range records {
		if err := next.put(ctx, record.ID, record.Document, ""); err != nil {
			return err
		}
	}
	if err := i.client.request(ctx, http.MethodPost, "/"+next.name+"/_refresh", nil, nil); err != nil {
		return err
	}
	var response struct {
		Acknowledged bool
		Errors       bool
		Actions      []struct {
			Action struct{ Type string }
			Status int
			Error  struct{ Type string }
		} `json:"action_results"`
	}
	if err := i.client.request(ctx, http.MethodPost, "/_aliases", map[string]any{"actions": []any{
		map[string]any{"remove": map[string]any{"index": "*", "alias": i.name, "must_exist": false}},
		map[string]any{"add": map[string]any{"index": next.name, "alias": i.name, "is_write_index": true}},
	}}, &response); err != nil {
		return err
	}
	if response.Acknowledged && !response.Errors {
		return nil
	}
	// Na primeira publicação, a remoção opcional pode retornar 404 ao lado
	// de uma adição bem-sucedida.
	if response.Acknowledged && len(response.Actions) == 2 {
		remove, add := response.Actions[0], response.Actions[1]
		if remove.Action.Type == "remove" && remove.Status == 404 && remove.Error.Type == "aliases_not_found_exception" &&
			add.Action.Type == "add" && add.Status == http.StatusOK {
			return nil
		}
	}
	return errors.New("search: troca do alias sem confirmação")
}
