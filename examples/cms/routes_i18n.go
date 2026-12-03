package main

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"time"
	_ "time/tzdata"

	"github.com/gabrielsouto/vereda/calendar"
	"github.com/gabrielsouto/vereda/examples/cms/controller"
	"github.com/gabrielsouto/vereda/i18n"
	"github.com/gabrielsouto/vereda/orm"
	"github.com/gabrielsouto/vereda/web"
	"golang.org/x/text/currency"
	"golang.org/x/text/feature/plural"
	"golang.org/x/text/language"
)

var enUS = language.AmericanEnglish
var ptBR = language.BrazilianPortuguese
var editorialCatalog = i18n.Catalog{
	enUS: {
		"editorial": {
			"title":      {Text: "Editorial summary"},
			"calendar":   {Text: "Editorial calendar"},
			"%d article": {Plurals: map[plural.Form]string{plural.One: "%d article", plural.Other: "%d articles"}},
		},
	},
	language.Portuguese: {
		"editorial": {
			"title":      {Text: "Resumo editorial"},
			"%d article": {Plurals: map[plural.Form]string{plural.One: "%d artigo", plural.Other: "%d artigos"}},
		},
	},
}

type editorialLocale struct {
	tag    language.Tag
	zone   *time.Location
	first  time.Weekday
	layout string
}

type editorialSummary struct {
	Locale     string `json:"locale"`
	Title      string `json:"title"`
	Articles   string `json:"articles"`
	Calendar   string `json:"calendar"`
	Views      string `json:"estimated_views"`
	Number     string `json:"number"`
	Budget     string `json:"budget"`
	Now        string `json:"date"`
	WeekStart  string `json:"week_start"`
	NextReview string `json:"next_review"`
}

var editorialArticleID = regexp.MustCompile(`^[1-9][0-9]{0,17}$`)

func registerEditorialSummary(mux *http.ServeMux, articles controller.ArticlesController) {
	locales := map[string]editorialLocale{
		"en-US": {enUS, editorialZone("America/New_York"), time.Sunday, "01/02/2006 15:04"},
		"pt-BR": {ptBR, editorialZone("America/Sao_Paulo"), time.Monday, "02/01/2006 15:04"},
	}
	// O resumo de demonstração usa sempre o mesmo instante nos dois ambientes.
	clock := func() time.Time { return time.Date(2025, 3, 1, 2, 30, 0, 0, time.UTC) }
	mux.HandleFunc("GET /editorial-summary", web.JSON(func(r *http.Request) (editorialSummary, error) {
		params := r.URL.Query()
		locale, ok := locales[params.Get("locale")]
		if !ok {
			locale = locales["en-US"]
		}
		count, err := countEditorialArticles(r.Context(), articles, params.Get("article"))
		if err != nil {
			return editorialSummary{}, err
		}
		t := i18n.Translator{Catalog: editorialCatalog, Locale: locale.tag, Fallback: enUS}
		f := i18n.Formatter{Locale: locale.tag, DateLayout: locale.layout}
		cal := calendar.Calendar{Location: locale.zone, Now: clock}
		now := cal.LocalNow()
		review, err := cal.NextMonthly(now, calendar.Monthly{Day: 31, Hour: 9})
		if err != nil {
			return editorialSummary{}, err
		}
		return editorialSummary{
			Locale: locale.tag.String(), Title: t.Text("editorial", "title"), Articles: t.Plural("editorial", "%d article", "%d articles", count),
			Calendar: t.Text("editorial", "calendar"), Views: f.Integer(12345), Number: f.Number(1234.56, 2),
			Budget: f.Currency(1234.56, currency.MustParseISO("BRL")), Now: f.DateTime(now, locale.zone),
			WeekStart: cal.WeekStart(now, locale.first).Format(time.DateOnly), NextReview: review.Format(time.RFC3339),
		}, nil
	}))
}

func editorialZone(name string) *time.Location {
	zone, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return zone
}

func countEditorialArticles(ctx context.Context, articles controller.ArticlesController, filter string) (int, error) {
	id := orm.Col("articles.id")
	query := orm.Select(articles.Articles.DB, "articles", func(count *int) []any { return []any{count} }, orm.Count(id))
	if filter != "" {
		if !editorialArticleID.MatchString(filter) {
			return 0, web.HTTPError{Status: http.StatusUnprocessableEntity, Message: "ID de artigo inválido"}
		}
		value, err := strconv.ParseInt(filter, 10, 64)
		if err != nil {
			return 0, err
		}
		query = query.Where(orm.Eq(id, orm.Value(value)))
	}
	for count, err := range query.Iter(ctx) {
		return count, err
	}
	return 0, fmt.Errorf("CMS: contagem de artigos não retornou resultado")
}
