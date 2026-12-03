package main

import (
	"crypto/hmac"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"

	"github.com/gabrielsouto/vereda/examples/cms/model/table"
	"github.com/gabrielsouto/vereda/nested"
	"github.com/gabrielsouto/vereda/text"
	"github.com/gabrielsouto/vereda/web"
	"golang.org/x/text/unicode/norm"
)

type utilityArticle struct {
	XMLName xml.Name `xml:"article" json:"-"`
	ID      int64    `xml:"id" json:"id"`
	Title   string   `xml:"title" json:"title"`
}

type utilityFile struct {
	Catalog struct {
		Entries []utilityArticle `json:"entries"`
	} `json:"catalog"`
}

type utilityResult struct {
	Original any                        `json:"original"`
	Updated  []any                      `json:"updated"`
	Tree     []nested.Node[int, string] `json:"tree"`
	Names    map[string]string          `json:"names"`
	Unicode  map[string]string          `json:"unicode"`
	File     string                     `json:"file"`
	JSON     utilityArticle             `json:"json"`
	XML      utilityArticle             `json:"xml"`
	Security struct {
		Bytes   int  `json:"bytes"`
		Equal   bool `json:"equal"`
		Changed bool `json:"changed"`
	} `json:"security"`
}

func registerUtilityCatalog(mux *http.ServeMux, articles table.ArticlesTable) {
	mux.Handle("GET /utility-catalog", web.JSON(func(r *http.Request) (utilityResult, error) {
		article, err := articles.Find().OneBy(r.Context(), "id", 10)
		if errors.Is(err, sql.ErrNoRows) {
			return utilityResult{}, web.ErrNotFound
		}
		if err != nil {
			return utilityResult{}, err
		}
		return inspectUtilityCatalog("", utilityArticle{ID: article.ID, Title: article.Title})
	}))
}

func inspectUtilityCatalog(tempRoot string, article utilityArticle) (utilityResult, error) {
	const accent = "Ac\u0327a\u0303o & Cafe\u0301"
	const path = "catalog.entries.0.title"
	const jsonFile = "catalog.json"
	var result utilityResult
	var fixture utilityFile
	fixture.Catalog.Entries = []utilityArticle{article, {ID: 99, Title: "Revisão de café"}}
	contents, err := json.Marshal(fixture)
	if err != nil {
		return result, err
	}
	dir, err := os.MkdirTemp(tempRoot, "vereda-catalog-")
	if err != nil {
		return result, err
	}
	defer os.Remove(dir)
	filename := filepath.Join(dir, jsonFile)
	defer os.Remove(filename)
	if err := os.WriteFile(filename, contents, 0o600); err != nil {
		return result, err
	}
	contents, err = fs.ReadFile(os.DirFS(dir), jsonFile)
	if err != nil {
		return result, err
	}
	result.File = jsonFile
	var document map[string]any
	if err := json.Unmarshal(contents, &document); err != nil {
		return result, err
	}
	original, found := nested.Get(document, path)
	if !found {
		return result, fmt.Errorf("CMS: caminho %q ausente no catálogo", path)
	}
	result.Original = original
	updated, err := nested.Set(document, path, norm.NFC.String(accent))
	if err != nil {
		return result, err
	}
	result.Updated, err = nested.Extract(updated, "catalog.entries.{n}.title")
	if err != nil {
		return result, err
	}
	root, child := 1, 2
	result.Tree, err = nested.Nest([]nested.Record[int, string]{
		{ID: 2, Parent: &root, Value: "Crônicas"},
		{ID: 1, Value: "Redação"},
		{ID: 3, Parent: &child, Value: "Café"},
		{ID: 4, Value: "Arquivo"},
	})
	if err != nil {
		return result, err
	}
	result.Names = map[string]string{
		"plural": text.Pluralize("blog_category"), "singular": text.Singularize("people"),
		"invariant": text.Pluralize("news"), "camel": text.Camelize("ação_editorial"),
	}
	result.Unicode = map[string]string{"nfc": norm.NFC.String(accent), "slug": text.Slug(accent)}
	var decoded utilityFile
	if err := json.Unmarshal(contents, &decoded); err != nil {
		return result, err
	}
	result.JSON = decoded.Catalog.Entries[0]
	encodedXML, err := xml.Marshal(result.JSON)
	if err != nil {
		return result, err
	}
	if err := xml.Unmarshal(encodedXML, &result.XML); err != nil {
		return result, err
	}
	var token [32]byte
	rand.Read(token[:])
	changed := token
	changed[0] ^= 1
	result.Security.Bytes = len(token)
	result.Security.Equal = hmac.Equal(token[:], token[:])
	result.Security.Changed = hmac.Equal(token[:], changed[:])
	return result, nil
}
